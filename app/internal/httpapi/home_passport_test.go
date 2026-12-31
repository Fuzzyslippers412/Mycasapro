package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/filestore"
)

type sessionActor struct {
	id      string
	cookies []*http.Cookie
}

func registerSessionActor(t *testing.T, server *http.Server, email, name, role string) sessionActor {
	t.Helper()
	payload, _ := json.Marshal(map[string]string{
		"email":        email,
		"display_name": name,
		"password":     "correct-horse-battery",
		"role":         role,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "10.99.0."+name)
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("register %s: got=%d body=%s", email, resp.Code, resp.Body.String())
	}
	var parsed struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	return sessionActor{id: parsed.User.ID, cookies: resp.Result().Cookies()}
}

func doPassportJSON(t *testing.T, server *http.Server, actor *sessionActor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if actor != nil {
		for _, cookie := range actor.cookies {
			req.AddCookie(cookie)
		}
	}
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	return resp
}

func uploadPassportPDF(t *testing.T, server *http.Server, actor *sessionActor, path, title, docType, assetID, fileName string, pdfBytes []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("title", title)
	_ = writer.WriteField("doc_type", docType)
	if assetID != "" {
		_ = writer.WriteField("asset_id", assetID)
	}
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(pdfBytes); err != nil {
		t.Fatalf("write pdf bytes: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if actor != nil {
		for _, cookie := range actor.cookies {
			req.AddCookie(cookie)
		}
	}
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	return resp
}

func TestHomePassportHTTPCRUDAuthorizationAndTwoHomeIsolation(t *testing.T) {
	files := filestore.NewMemoryStore()
	server := NewServerWithFileStore(testConfig(), newTestStore(t), files)

	ownerA := registerSessionActor(t, server, "owner-a@example.test", "OwnerA", "homeowner")
	ownerB := registerSessionActor(t, server, "owner-b@example.test", "OwnerB", "homeowner")
	pro := registerSessionActor(t, server, "pro-a@example.test", "ProA", "contractor")

	// Create two distinct properties under Owner A
	createHomeA := doPassportJSON(t, server, &ownerA, http.MethodPost, "/api/v1/homeowners/"+ownerA.id+"/properties", map[string]string{
		"label": "Oak Residence", "address_line_1": "42 Oak Lane", "city": "Tacoma", "region": "WA", "postal_code": "98401",
	})
	if createHomeA.Code != http.StatusCreated {
		t.Fatalf("create homeA: %d %s", createHomeA.Code, createHomeA.Body.String())
	}
	var homeA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(createHomeA.Body.Bytes(), &homeA)

	createHomeB := doPassportJSON(t, server, &ownerA, http.MethodPost, "/api/v1/homeowners/"+ownerA.id+"/properties", map[string]string{
		"label": "Cedar Cottage", "address_line_1": "88 Cedar Way", "city": "Olympia", "region": "WA", "postal_code": "98501",
	})
	if createHomeB.Code != http.StatusCreated {
		t.Fatalf("create homeB: %d %s", createHomeB.Code, createHomeB.Body.String())
	}
	var homeB struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(createHomeB.Body.Bytes(), &homeB)

	// Award a real project on homeA to pro AND issue a guest invite so we can verify neither pro nor guest can read Home Passport!
	orgResp := doPassportJSON(t, server, &pro, http.MethodPost, "/api/v1/contractors/"+pro.id+"/organizations", map[string]string{"name": "Sound Electrical"})
	var org struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(orgResp.Body.Bytes(), &org)

	reqResp := doPassportJSON(t, server, &ownerA, http.MethodPost, "/api/v1/homeowners/"+ownerA.id+"/work-requests", map[string]string{
		"property_id": homeA.ID, "title": "Panel upgrade", "category": "electrical", "area": "Garage", "urgency": "medium", "description": "Upgrade to 200A.", "visibility": "qualified_marketplace",
	})
	var workReq struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(reqResp.Body.Bytes(), &workReq)

	inviteResp := doPassportJSON(t, server, &ownerA, http.MethodPost, "/api/v1/homeowners/"+ownerA.id+"/work-requests/"+workReq.ID+"/invites", nil)
	var invitePayload struct {
		ShareURL string `json:"share_url"`
	}
	_ = json.Unmarshal(inviteResp.Body.Bytes(), &invitePayload)
	guestToken := invitePayload.ShareURL[strings.LastIndex(invitePayload.ShareURL, "/")+1:]

	interestResp := doPassportJSON(t, server, &pro, http.MethodPost, "/api/v1/contractors/"+pro.id+"/organizations/"+org.ID+"/opportunities/"+workReq.ID+"/interest", map[string]string{"message": "Ready"})
	var interest struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(interestResp.Body.Bytes(), &interest)

	awardResp := doPassportJSON(t, server, &ownerA, http.MethodPost, "/api/v1/homeowners/"+ownerA.id+"/work-requests/"+workReq.ID+"/awards", map[string]string{"interest_id": interest.ID})
	var awardedProject struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(awardResp.Body.Bytes(), &awardedProject)

	baseA := "/api/v1/homeowners/" + ownerA.id + "/properties/" + homeA.ID
	baseB := "/api/v1/homeowners/" + ownerA.id + "/properties/" + homeB.ID

	// 1. Create Space, Asset, Document, and Home Team Member on Home A
	spaceResp := doPassportJSON(t, server, &ownerA, http.MethodPost, baseA+"/spaces", map[string]string{
		"name": "Garage", "floor_or_zone": "Ground level", "notes": "200A main panel on north wall",
	})
	if spaceResp.Code != http.StatusCreated {
		t.Fatalf("create space: %d %s", spaceResp.Code, spaceResp.Body.String())
	}
	var spaceA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(spaceResp.Body.Bytes(), &spaceA)

	assetResp := doPassportJSON(t, server, &ownerA, http.MethodPost, baseA+"/assets", map[string]string{
		"space_id": spaceA.ID, "name": "Main Breaker Panel", "category": "electrical",
		"manufacturer": "Square D", "model_number": "QO142M200P", "serial_number": "SQD-2026-01",
		"installed_on": "2025-03-15", "warranty_expires_on": "2035-03-15", "notes": "Whole-home surge protector installed",
	})
	if assetResp.Code != http.StatusCreated {
		t.Fatalf("create asset: %d %s", assetResp.Code, assetResp.Body.String())
	}
	var assetA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(assetResp.Body.Bytes(), &assetA)

	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")
	docResp := uploadPassportPDF(t, server, &ownerA, baseA+"/documents", "Square D Load Center Manual", "manual", assetA.ID, "square-d-manual.pdf", pdfBytes)
	if docResp.Code != http.StatusCreated {
		t.Fatalf("upload doc: %d %s", docResp.Code, docResp.Body.String())
	}
	var docA struct {
		ID          string `json:"id"`
		ContentPath string `json:"content_path"`
	}
	_ = json.Unmarshal(docResp.Body.Bytes(), &docA)
	if docA.ContentPath == "" {
		t.Fatalf("expected content_path on uploaded document: %s", docResp.Body.String())
	}

	teamResp := doPassportJSON(t, server, &ownerA, http.MethodPost, baseA+"/team", map[string]string{
		"contractor_org_id": org.ID,
		"last_project_id":   awardedProject.ID,
		"display_name":      "Sound Electrical",
		"trade":             "electrical",
		"phone":             "253-555-0192",
		"email":             "pro-a@example.test",
		"notes":             "Upgraded main panel",
	})
	if teamResp.Code != http.StatusCreated {
		t.Fatalf("create team member: %d %s", teamResp.Code, teamResp.Body.String())
	}
	var teamA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(teamResp.Body.Bytes(), &teamA)

	// Owner A can download private document and gets private no-store headers + exact bytes
	downloadOwner := doPassportJSON(t, server, &ownerA, http.MethodGet, docA.ContentPath, nil)
	if downloadOwner.Code != http.StatusOK || !bytes.Equal(downloadOwner.Body.Bytes(), pdfBytes) {
		t.Fatalf("owner download failed: code=%d len=%d", downloadOwner.Code, downloadOwner.Body.Len())
	}
	if !strings.Contains(downloadOwner.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("expected private no-store cache header, got %q", downloadOwner.Header().Get("Cache-Control"))
	}

	// 2. Cross-account ownership checks (guest, guest with invite token, another homeowner, awarded contractor)
	protectedChecks := []struct {
		method string
		suffix string
		body   any
	}{
		{http.MethodGet, "/passport", nil},
		{http.MethodGet, "/spaces", nil},
		{http.MethodPost, "/spaces", map[string]string{"name": "Intruder Room"}},
		{http.MethodPatch, "/spaces/" + spaceA.ID, map[string]string{"name": "Edited"}},
		{http.MethodDelete, "/spaces/" + spaceA.ID, nil},
		{http.MethodGet, "/assets", nil},
		{http.MethodPost, "/assets", map[string]string{"name": "Boiler", "category": "plumbing"}},
		{http.MethodPatch, "/assets/" + assetA.ID, map[string]string{"name": "Edited", "category": "electrical"}},
		{http.MethodDelete, "/assets/" + assetA.ID, nil},
		{http.MethodGet, "/documents", nil},
		{http.MethodGet, "/documents/" + docA.ID + "/file", nil},
		{http.MethodDelete, "/documents/" + docA.ID, nil},
		{http.MethodGet, "/team", nil},
		{http.MethodPost, "/team", map[string]string{"display_name": "Rogue Pro"}},
		{http.MethodPatch, "/team/" + teamA.ID, map[string]string{"display_name": "Edited"}},
		{http.MethodDelete, "/team/" + teamA.ID, nil},
	}

	for _, check := range protectedChecks {
		// Guest without session (even passing invite token in Authorization header) -> 401
		guestReq := httptest.NewRequest(check.method, baseA+check.suffix, nil)
		guestReq.Header.Set("Authorization", "Bearer "+guestToken)
		guestResp := httptest.NewRecorder()
		server.Handler.ServeHTTP(guestResp, guestReq)
		if guestResp.Code != http.StatusUnauthorized {
			t.Fatalf("guest %s %s: got=%d want=401", check.method, check.suffix, guestResp.Code)
		}

		// Other homeowner on Owner A's actor path -> 403
		otherDirect := doPassportJSON(t, server, &ownerB, check.method, baseA+check.suffix, check.body)
		if otherDirect.Code != http.StatusForbidden {
			t.Fatalf("ownerB on ownerA path %s %s: got=%d want=403", check.method, check.suffix, otherDirect.Code)
		}

		// Other homeowner substituting their own homeownerID with Owner A's propertyID -> 404
		otherSubstituted := doPassportJSON(t, server, &ownerB, check.method, "/api/v1/homeowners/"+ownerB.id+"/properties/"+homeA.ID+check.suffix, check.body)
		if otherSubstituted.Code != http.StatusNotFound {
			t.Fatalf("ownerB on own path with homeA %s %s: got=%d want=404 body=%s", check.method, check.suffix, otherSubstituted.Code, otherSubstituted.Body.String())
		}

		// Awarded contractor on Owner A's path OR own ID under /homeowners/ -> 403
		proDirect := doPassportJSON(t, server, &pro, check.method, baseA+check.suffix, check.body)
		if proDirect.Code != http.StatusForbidden {
			t.Fatalf("contractor on ownerA path %s %s: got=%d want=403", check.method, check.suffix, proDirect.Code)
		}
		proSubstituted := doPassportJSON(t, server, &pro, check.method, "/api/v1/homeowners/"+pro.id+"/properties/"+homeA.ID+check.suffix, check.body)
		if proSubstituted.Code != http.StatusForbidden {
			t.Fatalf("contractor on /homeowners/{proID} %s %s: got=%d want=403", check.method, check.suffix, proSubstituted.Code)
		}
	}

	// Also verify multipart document upload is blocked for guest, other homeowner, and contractor
	if resp := uploadPassportPDF(t, server, nil, baseA+"/documents", "Intruder", "manual", "", "x.pdf", pdfBytes); resp.Code != http.StatusUnauthorized {
		t.Fatalf("guest upload status: got=%d want=401", resp.Code)
	}
	if resp := uploadPassportPDF(t, server, &ownerB, "/api/v1/homeowners/"+ownerB.id+"/properties/"+homeA.ID+"/documents", "Intruder", "manual", "", "x.pdf", pdfBytes); resp.Code != http.StatusNotFound {
		t.Fatalf("ownerB upload to homeA status: got=%d want=404", resp.Code)
	}
	if resp := uploadPassportPDF(t, server, &pro, baseA+"/documents", "Intruder", "manual", "", "x.pdf", pdfBytes); resp.Code != http.StatusForbidden {
		t.Fatalf("contractor upload status: got=%d want=403", resp.Code)
	}

	// 3. Strict two-home isolation (Home B under Owner A must see 0 records from Home A and cannot mutate/download Home A IDs)
	passportBResp := doPassportJSON(t, server, &ownerA, http.MethodGet, baseB+"/passport", nil)
	if passportBResp.Code != http.StatusOK {
		t.Fatalf("get passport B: %d %s", passportBResp.Code, passportBResp.Body.String())
	}
	var passportB struct {
		Spaces      []any `json:"spaces"`
		Assets      []any `json:"assets"`
		Documents   []any `json:"documents"`
		TeamMembers []any `json:"team_members"`
	}
	_ = json.Unmarshal(passportBResp.Body.Bytes(), &passportB)
	if len(passportB.Spaces) != 0 || len(passportB.Assets) != 0 || len(passportB.Documents) != 0 || len(passportB.TeamMembers) != 0 {
		t.Fatalf("Home A records bled into Home B passport: %+v", passportB)
	}

	if resp := doPassportJSON(t, server, &ownerA, http.MethodGet, baseB+"/documents/"+docA.ID+"/file", nil); resp.Code != http.StatusNotFound {
		t.Fatalf("cross-home document download via homeB must return 404, got %d", resp.Code)
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodDelete, baseB+"/spaces/"+spaceA.ID, nil); resp.Code != http.StatusNotFound {
		t.Fatalf("cross-home space delete via homeB must return 404, got %d", resp.Code)
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodPost, baseB+"/assets", map[string]string{
		"space_id": spaceA.ID, "name": "Cross Leak", "category": "plumbing",
	}); resp.Code != http.StatusNotFound {
		t.Fatalf("cross-home space_id reference on homeB asset must return 404, got %d", resp.Code)
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodPost, baseB+"/team", map[string]string{
		"last_project_id": awardedProject.ID, "display_name": "Wrong Home Project",
	}); resp.Code != http.StatusNotFound {
		t.Fatalf("cross-home project reference on homeB team must return 404, got %d", resp.Code)
	}

	// 4. Update and delete lifecycle on Home A
	if resp := doPassportJSON(t, server, &ownerA, http.MethodPatch, baseA+"/spaces/"+spaceA.ID, map[string]string{
		"name": "Main Garage", "floor_or_zone": "Ground", "notes": "Updated",
	}); resp.Code != http.StatusOK {
		t.Fatalf("update space: %d %s", resp.Code, resp.Body.String())
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodPatch, baseA+"/assets/"+assetA.ID, map[string]string{
		"space_id": spaceA.ID, "name": "200A Breaker Panel", "category": "electrical",
		"manufacturer": "Square D", "model_number": "QO142M200P", "serial_number": "SQD-2026-01",
	}); resp.Code != http.StatusOK {
		t.Fatalf("update asset: %d %s", resp.Code, resp.Body.String())
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodPatch, baseA+"/team/"+teamA.ID, map[string]string{
		"display_name": "Sound Electrical LLC", "trade": "electrical", "phone": "253-555-0100", "email": "pro-a@example.test",
	}); resp.Code != http.StatusOK {
		t.Fatalf("update team: %d %s", resp.Code, resp.Body.String())
	}

	if resp := doPassportJSON(t, server, &ownerA, http.MethodDelete, baseA+"/documents/"+docA.ID, nil); resp.Code != http.StatusNoContent {
		t.Fatalf("delete document: %d %s", resp.Code, resp.Body.String())
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodGet, docA.ContentPath, nil); resp.Code != http.StatusNotFound {
		t.Fatalf("deleted document must return 404, got %d", resp.Code)
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodDelete, baseA+"/assets/"+assetA.ID, nil); resp.Code != http.StatusNoContent {
		t.Fatalf("delete asset: %d", resp.Code)
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodDelete, baseA+"/spaces/"+spaceA.ID, nil); resp.Code != http.StatusNoContent {
		t.Fatalf("delete space: %d", resp.Code)
	}
	if resp := doPassportJSON(t, server, &ownerA, http.MethodDelete, baseA+"/team/"+teamA.ID, nil); resp.Code != http.StatusNoContent {
		t.Fatalf("delete team: %d", resp.Code)
	}
}
