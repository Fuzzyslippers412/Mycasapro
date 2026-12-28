package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/filestore"
	paymentprovider "github.com/Fuzzyslippers412/Mycasapro/app/internal/payment"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/testdb"
)

// journey drives the API with real registered accounts and session cookies.
// It runs on memory, or on Postgres with every foreign key in place.
type journey struct {
	t        *testing.T
	server   *http.Server
	store    store.Store
	files    filestore.Store
	property string
	request  string
	home     account
	pro      account
}

type account struct {
	id     string
	cookie *http.Cookie
}

type reply struct {
	code int
	body string
	json map[string]any
}

const (
	testHomeLabel = "42 Oak Lane"
	testStreet    = "42 Oak Lane Rear"
)

func newJourney(t *testing.T, configure func(*config.Config), payments paymentprovider.Provider) *journey {
	t.Helper()
	cfg := testConfig()
	cfg.OpenRequestsEnabled = false
	if configure != nil {
		configure(&cfg)
	}
	var repository store.Store = store.NewMemoryStore()
	if testdb.Enabled() {
		repository = store.NewPostgresStore(testdb.Open(t))
	}
	j := &journey{t: t, store: repository, files: filestore.NewMemoryStore()}
	j.server = NewServerWithPaymentProvider(cfg, repository, j.files, payments)
	j.home = j.register("home", "homeowner")
	j.pro = j.register("pro", "contractor")
	j.property = j.must(&j.home, "POST", j.homePath("/properties"), map[string]any{
		"label": testHomeLabel, "address_line_1": testStreet, "city": "Oakland", "region": "CA", "postal_code": "94607", "country_code": "US",
	}).text("id")
	j.request = j.must(&j.home, "POST", j.homePath("/work-requests"), map[string]any{
		"property_id": j.property, "title": "Leak", "category": "plumbing", "area": "Kitchen", "urgency": "soon", "description": "Drip under the sink",
	}).text("id")
	return j
}

func (r reply) text(key string) string {
	value, _ := r.json[key].(string)
	return value
}

func (j *journey) send(actor *account, request *http.Request) reply {
	j.t.Helper()
	if actor != nil {
		request.AddCookie(actor.cookie)
	}
	recorder := httptest.NewRecorder()
	j.server.Handler.ServeHTTP(recorder, request)
	result := reply{code: recorder.Code, body: recorder.Body.String()}
	_ = json.Unmarshal(recorder.Body.Bytes(), &result.json)
	return result
}

func (j *journey) do(actor *account, method, path string, body any) reply {
	j.t.Helper()
	payload := []byte{}
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			j.t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	return j.send(actor, request)
}

func (j *journey) must(actor *account, method, path string, body any) reply {
	j.t.Helper()
	result := j.do(actor, method, path, body)
	if result.code >= 300 {
		j.t.Fatalf("%s %s: %d %s", method, path, result.code, result.body)
	}
	return result
}

func (j *journey) refused(want int, actor *account, method, path string, body any) reply {
	j.t.Helper()
	result := j.do(actor, method, path, body)
	if result.code != want {
		j.t.Fatalf("%s %s: got %d, want %d: %s", method, path, result.code, want, result.body)
	}
	return result
}

func (j *journey) register(name, role string) account {
	j.t.Helper()
	payload, _ := json.Marshal(map[string]string{"email": name + "@example.test", "password": "a-long-password", "display_name": name + " person", "role": role})
	request := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Forwarded-For", name) // Keep test accounts out of one rate-limit bucket.
	recorder := httptest.NewRecorder()
	j.server.Handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		j.t.Fatalf("register %s: %d %s", name, recorder.Code, recorder.Body.String())
	}
	var created struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		j.t.Fatal(err)
	}
	return account{id: created.User.ID, cookie: recorder.Result().Cookies()[0]}
}

func (j *journey) homePath(suffix string) string { return "/api/v1/homeowners/" + j.home.id + suffix }
func (j *journey) proPath(suffix string) string  { return "/api/v1/contractors/" + j.pro.id + suffix }
func (j *journey) requestPath(suffix string) string {
	return j.homePath("/work-requests/" + j.request + suffix)
}

func (j *journey) invite() (token string) {
	j.t.Helper()
	shareURL := j.must(&j.home, "POST", j.requestPath("/invites"), nil).text("share_url")
	return shareURL[strings.LastIndex(shareURL, "/")+1:]
}

func (j *journey) guestQuote(token string, cents int) (estimateID string) {
	j.t.Helper()
	return j.must(nil, "POST", "/api/v1/invites/"+token+"/estimates", map[string]any{
		"contractor_name": "Guest Pro", "email": "guest@example.test", "summary": "Fix leak",
		"line_items": []map[string]any{{"label": "Labor", "amount_cents": cents}},
	}).text("id")
}

// guestAward returns the private link token and the awarded project.
func (j *journey) guestAward() (token, projectID string) {
	j.t.Helper()
	token = j.invite()
	estimateID := j.guestQuote(token, 5000)
	decision := j.must(&j.home, "POST", j.requestPath("/guest-estimates/"+estimateID+"/approve"), nil)
	return token, decision.json["project"].(map[string]any)["id"].(string)
}

// openAward awards the job to a registered contractor and returns its organization and project.
func (j *journey) openAward() (organizationID, projectID string) {
	j.t.Helper()
	organizationID = j.must(&j.pro, "POST", j.proPath("/organizations"), map[string]any{"name": "Pro Co"}).text("id")
	j.must(&j.home, "PATCH", j.requestPath("/visibility"), map[string]any{"visibility": "qualified_marketplace"})
	interestID := j.must(&j.pro, "POST", j.proPath("/organizations/"+organizationID+"/opportunities/"+j.request+"/interest"), map[string]any{}).text("id")
	projectID = j.must(&j.home, "POST", j.requestPath("/awards"), map[string]any{"interest_id": interestID}).text("id")
	return organizationID, projectID
}

func (j *journey) estimate(projectID string, cents int) reply {
	j.t.Helper()
	return j.do(&j.pro, "POST", j.proPath("/projects/"+projectID+"/estimates"), map[string]any{
		"summary": "Quote", "line_items": []map[string]any{{"label": "Labor", "amount_cents": cents}},
	})
}

func (j *journey) visit(projectID string) (appointmentID string) {
	j.t.Helper()
	return j.must(&j.pro, "POST", j.proPath("/projects/"+projectID+"/appointments"), map[string]any{
		"title": "Look", "starts_at": time.Now().Add(time.Hour), "ends_at": time.Now().Add(2 * time.Hour),
	}).text("id")
}

func (j *journey) projectStatus(projectID string) string {
	j.t.Helper()
	detail := j.must(&j.home, "GET", j.homePath("/projects/"+projectID), nil)
	return detail.json["item"].(map[string]any)["project"].(map[string]any)["status"].(string)
}

func (j *journey) upload(actor *account, path, name, contentType string, data []byte) reply {
	j.t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		j.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = writer.Close()
	request := httptest.NewRequest("POST", path, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return j.send(actor, request)
}

func testPicture() image.Image { return image.NewRGBA(image.Rect(0, 0, 16, 8)) }

func jpegBytes(t testing.TB) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, testPicture(), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func pngBytes(t testing.TB) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, testPicture()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
