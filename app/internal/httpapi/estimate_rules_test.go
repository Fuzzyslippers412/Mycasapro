package httpapi

import (
	"net/http"
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
)

func allowOpenRequests(cfg *config.Config) { cfg.OpenRequestsEnabled = true }

func (j *journey) invoice(projectID, estimateID string, cents int) reply {
	j.t.Helper()
	return j.do(&j.pro, "POST", j.proPath("/projects/"+projectID+"/invoices"), map[string]any{
		"summary": "Bill", "amount_cents": cents, "due_at": "2030-01-01T00:00:00Z",
		"allocations": []map[string]any{{"source_type": "estimate", "source_id": estimateID, "amount_cents": cents}},
	})
}

func TestApprovingASecondEstimateReplacesTheFirst(t *testing.T) {
	j := newJourney(t, allowOpenRequests, nil)
	_, projectID := j.openAward()
	first := j.estimate(projectID, 10000).text("id")
	second := j.estimate(projectID, 12000).text("id")
	third := j.estimate(projectID, 9000).text("id")
	estimates := j.homePath("/projects/" + projectID + "/estimates/")
	j.must(&j.home, "POST", estimates+first+"/approve", nil)
	// The other quotes closed when the first was approved.
	j.refused(http.StatusConflict, &j.home, "POST", estimates+second+"/approve", nil)
	j.refused(http.StatusConflict, &j.home, "POST", estimates+third+"/approve", nil)

	revised := j.estimate(projectID, 12000).text("id")
	j.must(&j.home, "POST", estimates+revised+"/approve", nil)
	if result := j.invoice(projectID, first, 10000); result.code < 400 {
		t.Fatalf("billed a replaced estimate: %s", result.body)
	}
	if result := j.invoice(projectID, revised, 12000); result.code != http.StatusCreated {
		t.Fatalf("bill approved estimate: %d %s", result.code, result.body)
	}
	if result := j.invoice(projectID, revised, 1); result.code < 400 {
		t.Fatalf("billed beyond the approved total: %s", result.body)
	}
}

func TestEstimatesCloseWhenWorkStarts(t *testing.T) {
	j := newJourney(t, allowOpenRequests, nil)
	_, projectID := j.openAward()
	approved := j.estimate(projectID, 10000).text("id")
	j.must(&j.home, "POST", j.homePath("/projects/"+projectID+"/estimates/"+approved+"/approve"), nil)
	j.must(&j.pro, "POST", j.proPath("/projects/"+projectID+"/start"), nil)
	if result := j.estimate(projectID, 5000); result.code != http.StatusConflict {
		t.Fatalf("new estimate after start: %d %s", result.code, result.body)
	}
}

func TestVisitDoesNotUnlockWorkWithoutAnApprovedEstimate(t *testing.T) {
	j := newJourney(t, allowOpenRequests, nil)
	_, projectID := j.openAward()
	start := j.proPath("/projects/" + projectID + "/start")
	visits := j.homePath("/projects/" + projectID + "/appointments/")

	first := j.visit(projectID)
	j.must(&j.home, "POST", visits+first+"/approve", nil)
	j.refused(http.StatusConflict, &j.pro, "POST", start, nil)
	j.must(&j.home, "POST", visits+first+"/cancel", map[string]any{"note": "Later"})
	if status := j.projectStatus(projectID); status != "draft" {
		t.Fatalf("project became %q without an approved estimate", status)
	}
	j.refused(http.StatusConflict, &j.pro, "POST", start, nil)

	second := j.visit(projectID)
	j.must(&j.home, "POST", visits+second+"/approve", nil)
	estimateID := j.estimate(projectID, 10000).text("id")
	j.must(&j.home, "POST", j.homePath("/projects/"+projectID+"/estimates/"+estimateID+"/approve"), nil)
	if status := j.projectStatus(projectID); status != "scheduled" {
		t.Fatalf("approved project with a confirmed visit is %q", status)
	}
	j.must(&j.pro, "POST", start, nil)
}
