package httpapi

import (
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func withEmail(cfg *config.Config) { cfg.MailMode = "smtp" }

var claimLink = regexp.MustCompile(`/contractor/claim#([A-Za-z0-9_-]{43})`)

// outbox returns queued emails, as the delivery worker would receive them.
func (j *journey) outbox() []domain.EmailNotification {
	j.t.Helper()
	now := time.Now().UTC().Add(time.Second)
	messages, err := j.store.ClaimEmailNotifications(j.t.Context(), now, now.Add(time.Minute), 20)
	if err != nil {
		j.t.Fatal(err)
	}
	return messages
}

func (j *journey) claimToken() string {
	j.t.Helper()
	messages := j.outbox()
	if len(messages) != 1 || messages[0].RecipientEmail != "guest@example.test" {
		j.t.Fatalf("confirmation must go only to the estimate email: %+v", messages)
	}
	match := claimLink.FindStringSubmatch(messages[0].TextBody)
	if match == nil || !strings.Contains(messages[0].HTMLBody, match[0]) {
		j.t.Fatalf("confirmation link missing: %s", messages[0].TextBody)
	}
	return match[1]
}

func TestClaimNeedsTheEstimateEmail(t *testing.T) {
	j := newJourney(t, withEmail, nil)
	token, projectID := j.guestAward()
	stranger := j.register("stranger", "contractor")
	confirm := map[string]any{"token": ""}

	// Someone holding a forwarded link can ask, but gains nothing.
	strangerPath := "/api/v1/contractors/" + stranger.id
	asked := j.must(&stranger, "POST", strangerPath+"/invites/"+token+"/claim", nil)
	if asked.code != http.StatusAccepted || asked.text("sent_to") != "g***@example.test" || strings.Contains(asked.body, "guest@") {
		t.Fatalf("claim request: %d %s", asked.code, asked.body)
	}
	if dashboard := j.must(&stranger, "GET", strangerPath+"/dashboard", nil); strings.Contains(dashboard.body, projectID) {
		t.Fatal("asking for a claim gave access")
	}
	strangerToken := j.claimToken()

	j.must(&j.pro, "POST", j.proPath("/invites/"+token+"/claim"), nil)
	confirm["token"] = j.claimToken()
	j.refused(http.StatusGone, &stranger, "POST", strangerPath+"/claims/confirm", confirm)
	j.refused(http.StatusForbidden, &stranger, "POST", j.proPath("/claims/confirm"), confirm)
	claimed := j.must(&j.pro, "POST", j.proPath("/claims/confirm"), confirm)
	if !strings.Contains(claimed.body, projectID) {
		t.Fatalf("claim result: %s", claimed.body)
	}
	if dashboard := j.must(&j.pro, "GET", j.proPath("/dashboard"), nil); !strings.Contains(dashboard.body, projectID) {
		t.Fatal("claimed project missing from the account")
	}
	// Opening the email twice is harmless; the old link and older confirmations are finished.
	j.must(&j.pro, "POST", j.proPath("/claims/confirm"), confirm)
	j.refused(http.StatusGone, nil, "GET", "/api/v1/invites/"+token, nil)
	j.refused(http.StatusGone, nil, "POST", "/api/v1/invites/"+token+"/project/start", nil)
	if late := j.do(&stranger, "POST", strangerPath+"/claims/confirm", map[string]any{"token": strangerToken}); late.code < 400 {
		t.Fatalf("second account claimed the project: %s", late.body)
	}
}

func TestClaimLimits(t *testing.T) {
	j := newJourney(t, withEmail, nil)
	pending := j.invite()
	j.guestQuote(pending, 5000)
	j.refused(http.StatusConflict, &j.pro, "POST", j.proPath("/invites/"+pending+"/claim"), nil)

	estimateID := j.must(&j.home, "GET", j.requestPath("/guest-estimates"), nil).json["estimates"].([]any)[0].(map[string]any)["id"].(string)
	j.must(&j.home, "POST", j.requestPath("/guest-estimates/"+estimateID+"/approve"), nil)
	for range 3 {
		j.must(&j.pro, "POST", j.proPath("/invites/"+pending+"/claim"), nil)
	}
	j.refused(http.StatusTooManyRequests, &j.pro, "POST", j.proPath("/invites/"+pending+"/claim"), nil)
	j.refused(http.StatusGone, &j.pro, "POST", j.proPath("/claims/confirm"), map[string]any{"token": base64.RawURLEncoding.EncodeToString(make([]byte, 32))})
	j.refused(http.StatusGone, &j.pro, "POST", j.proPath("/claims/confirm"), map[string]any{"token": "short"})
}

func TestClaimIsRefusedWithoutEmailOrAfterRevocation(t *testing.T) {
	j := newJourney(t, nil, nil)
	token, _ := j.guestAward()
	j.refused(http.StatusServiceUnavailable, &j.pro, "POST", j.proPath("/invites/"+token+"/claim"), nil)
	j.must(nil, "POST", "/api/v1/invites/"+token+"/project/start", nil) // The private link still works.

	j = newJourney(t, withEmail, nil)
	token, _ = j.guestAward()
	j.must(&j.pro, "POST", j.proPath("/invites/"+token+"/claim"), nil)
	confirmation := j.claimToken()
	inviteID := j.must(&j.home, "GET", j.requestPath("/invites"), nil).json["invites"].([]any)[0].(map[string]any)["id"].(string)
	j.must(&j.home, "POST", j.requestPath("/invites/"+inviteID+"/revoke"), nil)
	j.refused(http.StatusGone, &j.pro, "POST", j.proPath("/claims/confirm"), map[string]any{"token": confirmation})
}

func TestOnlyOneAccountWinsAClaim(t *testing.T) {
	j := newJourney(t, withEmail, nil)
	token, _ := j.guestAward()
	other := j.register("other", "contractor")
	accounts := []account{j.pro, other}
	tokens := make([]string, len(accounts))
	for index, actor := range accounts {
		j.must(&actor, "POST", "/api/v1/contractors/"+actor.id+"/invites/"+token+"/claim", nil)
		tokens[index] = j.claimToken()
	}
	results := make([]int, len(accounts))
	var wait sync.WaitGroup
	for index, actor := range accounts {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results[index] = j.do(&actor, "POST", "/api/v1/contractors/"+actor.id+"/claims/confirm", map[string]any{"token": tokens[index]}).code
		}()
	}
	wait.Wait()
	if (results[0] == http.StatusOK) == (results[1] == http.StatusOK) {
		t.Fatalf("expected exactly one winner: %v", results)
	}
}
