package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

func TestFamilyAIDisabledByDefault(t *testing.T) {
	t.Setenv("APP_ENABLE_FAMILY_AI", "")
	if config.Load().EnableFamilyAI {
		t.Fatal("APP_ENABLE_FAMILY_AI must default to false")
	}

	t.Setenv("APP_ENABLE_FAMILY_AI", "true")
	if !config.Load().EnableFamilyAI {
		t.Fatal("APP_ENABLE_FAMILY_AI=true should enable EnableFamilyAI")
	}
	t.Setenv("APP_ENABLE_FAMILY_AI", "")

	repository := newTestStore(t)
	homeowner, err := repository.CreateUser(context.Background(), store.CreateUserInput{
		Email:        "family-default@example.com",
		DisplayName:  "Tenkiang Family",
		PasswordHash: "test-password-hash",
		Role:         domain.RoleHomeowner,
	})
	if err != nil {
		t.Fatalf("create homeowner: %v", err)
	}

	disabledCfg := testConfig()
	disabledCfg.EnableFamilyAI = false
	disabledServer := newSecuredTestServer(disabledCfg, repository)

	metaReq := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	metaResp := httptest.NewRecorder()
	disabledServer.Handler.ServeHTTP(metaResp, metaReq)
	if metaResp.Code != http.StatusOK {
		t.Fatalf("meta status: got=%d body=%s", metaResp.Code, metaResp.Body.String())
	}
	var metaPayload struct {
		FamilyAIEnabled bool `json:"family_ai_enabled"`
	}
	if err := json.Unmarshal(metaResp.Body.Bytes(), &metaPayload); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	if metaPayload.FamilyAIEnabled {
		t.Fatal("family_ai_enabled must be false when EnableFamilyAI is false")
	}

	for _, check := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/homeowners/" + homeowner.ID + "/integrations/tenkiang"},
		{http.MethodPost, "/api/v1/homeowners/" + homeowner.ID + "/integrations/tenkiang"},
		{http.MethodDelete, "/api/v1/homeowners/" + homeowner.ID + "/integrations/tenkiang"},
		{http.MethodGet, "/api/v1/homeowners/" + homeowner.ID + "/integrations/galidima"},
		{http.MethodPost, "/api/v1/homeowners/" + homeowner.ID + "/integrations/galidima"},
		{http.MethodDelete, "/api/v1/homeowners/" + homeowner.ID + "/integrations/galidima"},
		{http.MethodGet, "/api/v1/integrations/tenkiang/snapshot"},
		{http.MethodGet, "/api/v1/integrations/galidima/snapshot"},
	} {
		req := httptest.NewRequest(check.method, check.path, nil)
		resp := httptest.NewRecorder()
		disabledServer.Handler.ServeHTTP(resp, req)
		if resp.Code != http.StatusNotFound {
			t.Fatalf("%s %s while disabled: got=%d want=%d body=%s", check.method, check.path, resp.Code, http.StatusNotFound, resp.Body.String())
		}
	}

	enabledCfg := testConfig()
	enabledCfg.EnableFamilyAI = true
	enabledServer := newSecuredTestServer(enabledCfg, repository)

	enabledMetaReq := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	enabledMetaResp := httptest.NewRecorder()
	enabledServer.Handler.ServeHTTP(enabledMetaResp, enabledMetaReq)
	if err := json.Unmarshal(enabledMetaResp.Body.Bytes(), &metaPayload); err != nil {
		t.Fatalf("decode enabled meta: %v", err)
	}
	if !metaPayload.FamilyAIEnabled {
		t.Fatal("family_ai_enabled must be true when EnableFamilyAI is true")
	}
}

func TestTenkiangReadOnlyTokenLifecycle(t *testing.T) {
	repository := newTestStore(t)
	homeowner, err := repository.CreateUser(context.Background(), store.CreateUserInput{
		Email:        "family@example.com",
		DisplayName:  "Tenkiang Family",
		PasswordHash: "test-password-hash",
		Role:         domain.RoleHomeowner,
	})
	if err != nil {
		t.Fatalf("create homeowner: %v", err)
	}
	property, err := repository.CreateProperty(context.Background(), store.CreatePropertyInput{
		HomeownerUserID: homeowner.ID, Label: "Tenkiang Home", AddressLine1: "1 Private Road", City: "Issaquah", Region: "WA", PostalCode: "98027",
	})
	if err != nil {
		t.Fatalf("create property: %v", err)
	}
	workRequest, err := repository.CreateWorkRequest(context.Background(), store.CreateWorkRequestInput{
		HomeownerUserID: homeowner.ID, PropertyID: property.ID, Title: "Roof repair", Category: "roofing", Area: "roof", Urgency: "high", Description: "Inspect the leak.",
	})
	if err != nil {
		t.Fatalf("create work request: %v", err)
	}
	provider, err := repository.CreateOrganization(context.Background(), store.CreateOrganizationInput{ContractorUserID: "contractor-1", Name: "Cedar Roof Co."})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	if _, err := repository.UpdateWorkRequestVisibility(context.Background(), store.UpdateWorkRequestVisibilityInput{HomeownerUserID: homeowner.ID, WorkRequestID: workRequest.ID, Visibility: domain.WorkRequestVisibilityQualifiedMarketplace}); err != nil {
		t.Fatalf("publish work request: %v", err)
	}
	interest, err := repository.CreateOpportunityInterest(context.Background(), store.CreateOpportunityInterestInput{ContractorUserID: "contractor-1", OrganizationID: provider.ID, WorkRequestID: workRequest.ID})
	if err != nil {
		t.Fatalf("create interest: %v", err)
	}
	if _, err := repository.AwardOpportunityInterest(context.Background(), store.AwardOpportunityInterestInput{HomeownerUserID: homeowner.ID, WorkRequestID: workRequest.ID, InterestID: interest.ID}); err != nil {
		t.Fatalf("award project: %v", err)
	}
	cfg := testConfig()
	cfg.EnableFamilyAI = true
	server := newSecuredTestServer(cfg, repository)
	connectionPath := "/api/v1/homeowners/" + homeowner.ID + "/integrations/tenkiang"

	createReq := httptest.NewRequest(http.MethodPost, connectionPath, nil)
	createResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(createResp, createReq)
	if createResp.Code != http.StatusCreated {
		t.Fatalf("create connection status: got=%d body=%s", createResp.Code, createResp.Body.String())
	}
	var created struct {
		Token    string `json:"token"`
		ReadOnly bool   `json:"read_only"`
	}
	if err := json.Unmarshal(createResp.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode connection: %v", err)
	}
	if !created.ReadOnly || !strings.HasPrefix(created.Token, "mcp_tenkiang_") {
		t.Fatalf("unexpected connection payload: %+v", created)
	}

	snapshotReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/tenkiang/snapshot", nil)
	snapshotReq.Header.Set("Authorization", "Bearer "+created.Token)
	snapshotResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(snapshotResp, snapshotReq)
	if snapshotResp.Code != http.StatusOK {
		t.Fatalf("snapshot status: got=%d body=%s", snapshotResp.Code, snapshotResp.Body.String())
	}
	var snapshot map[string]any
	if err := json.Unmarshal(snapshotResp.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if snapshot["schema_version"] != "mycasapro.galidima.v2" || snapshot["consumer"] != "galidima" || snapshot["read_only"] != true {
		t.Fatalf("unexpected snapshot contract: %+v", snapshot)
	}
	if vendors, ok := snapshot["vendors"].([]any); !ok || len(vendors) != 1 {
		t.Fatalf("snapshot should include the homeowner's project vendor: %+v", snapshot["vendors"])
	}

	galidimaReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/galidima/snapshot", nil)
	galidimaReq.Header.Set("Authorization", "Bearer "+created.Token)
	galidimaResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(galidimaResp, galidimaReq)
	if galidimaResp.Code != http.StatusOK {
		t.Fatalf("Galidima snapshot alias status: got=%d body=%s", galidimaResp.Code, galidimaResp.Body.String())
	}

	revokeReq := httptest.NewRequest(http.MethodDelete, connectionPath, nil)
	revokeResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(revokeResp, revokeReq)
	if revokeResp.Code != http.StatusOK {
		t.Fatalf("revoke status: got=%d body=%s", revokeResp.Code, revokeResp.Body.String())
	}

	revokedReq := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/tenkiang/snapshot", nil)
	revokedReq.Header.Set("Authorization", "Bearer "+created.Token)
	revokedResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(revokedResp, revokedReq)
	if revokedResp.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token should fail: got=%d body=%s", revokedResp.Code, revokedResp.Body.String())
	}
}
