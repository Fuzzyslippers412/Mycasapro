package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

func TestTenkiangReadOnlyTokenLifecycle(t *testing.T) {
	repository := store.NewMemoryStore()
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
	server := newSecuredTestServer(testConfig(), repository)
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
