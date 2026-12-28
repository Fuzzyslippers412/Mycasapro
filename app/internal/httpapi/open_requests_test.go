package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

func publishInput(j *journey) store.UpdateWorkRequestVisibilityInput {
	return store.UpdateWorkRequestVisibilityInput{
		HomeownerUserID: j.home.id, WorkRequestID: j.request, Visibility: domain.WorkRequestVisibilityQualifiedMarketplace,
	}
}

func TestOpenRequestsAreOffByDefault(t *testing.T) {
	if config.Load().OpenRequestsEnabled {
		t.Fatal("open requests must be off")
	}
	j := newJourney(t, nil, nil)
	organizationID := j.must(&j.pro, "POST", j.proPath("/organizations"), map[string]any{"name": "Pro Co"}).text("id")
	j.refused(http.StatusConflict, &j.home, "PATCH", j.requestPath("/visibility"), map[string]any{"visibility": "qualified_marketplace"})
	j.refused(http.StatusConflict, &j.pro, "POST", j.proPath("/organizations/"+organizationID+"/opportunities/"+j.request+"/interest"), map[string]any{})

	// Even a request already marked as published must not be listed.
	if _, err := j.store.UpdateWorkRequestVisibility(t.Context(), publishInput(j)); err != nil {
		t.Fatal(err)
	}
	dashboard := j.must(&j.pro, "GET", j.proPath("/dashboard"), nil)
	if strings.Contains(dashboard.body, j.request) || !strings.Contains(dashboard.body, `"available_request_count":0`) {
		t.Fatalf("contractor saw an open request: %s", dashboard.body)
	}
	j.must(&j.home, "PATCH", j.requestPath("/visibility"), map[string]any{"visibility": "private"})
}

func TestOpportunityHidesHomeIdentity(t *testing.T) {
	j := newJourney(t, func(cfg *config.Config) { cfg.OpenRequestsEnabled = true }, nil)
	j.must(&j.home, "PATCH", j.requestPath("/visibility"), map[string]any{"visibility": "qualified_marketplace"})
	dashboard := j.must(&j.pro, "GET", j.proPath("/dashboard"), nil)
	if !strings.Contains(dashboard.body, j.request) {
		t.Fatalf("opportunity missing: %s", dashboard.body)
	}
	for _, secret := range []string{"Oak Lane", "94607", j.property, j.home.id} {
		if strings.Contains(dashboard.body, secret) {
			t.Errorf("contractor saw %q before award: %s", secret, dashboard.body)
		}
	}
}
