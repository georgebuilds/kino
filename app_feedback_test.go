package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"kino/internal/models"
)

// useFeedbackServer points the feedback client at a TLS test server for the
// duration of the test and restores the package globals afterwards.
func useFeedbackServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	prevEndpoint, prevTransport := feedbackEndpoint, feedbackTransport
	feedbackEndpoint = srv.URL + "/feedback"
	feedbackTransport = srv.Client().Transport
	t.Cleanup(func() {
		srv.Close()
		feedbackEndpoint, feedbackTransport = prevEndpoint, prevTransport
	})
	return srv
}

func setFeedbackEndpoint(t *testing.T, endpoint string) {
	t.Helper()
	prev := feedbackEndpoint
	feedbackEndpoint = endpoint
	t.Cleanup(func() { feedbackEndpoint = prev })
}

func validSubmission() models.FeedbackSubmission {
	return models.FeedbackSubmission{Category: "bug", Message: "The budget page froze."}
}

// ── IsFeedbackConfigured ──────────────────────────────────────────────────────

func TestIsFeedbackConfigured(t *testing.T) {
	cases := map[string]bool{
		"":                                    false,
		"   ":                                 false,
		"http://example.com/feedback":         false,
		"ftp://example.com/feedback":          false,
		"https://":                            false,
		"https://user:pass@example.com/x":     false,
		"https://example.com/x#frag":          false,
		"https://exa mple.com/x":              false,
		"HTTPS://example.com/x":               false,
		"https://example.com/feedback":        true,
		"  https://example.com/api/feedback ": true,
	}
	a := &App{}
	for endpoint, want := range cases {
		setFeedbackEndpoint(t, endpoint)
		if got := a.IsFeedbackConfigured(); got != want {
			t.Errorf("IsFeedbackConfigured(%q) = %v, want %v", endpoint, got, want)
		}
	}
}

func TestSubmitFeedback_UnconfiguredEndpointIsRejected(t *testing.T) {
	for _, endpoint := range []string{"", "http://example.com/feedback"} {
		setFeedbackEndpoint(t, endpoint)
		receipt, err := (&App{}).SubmitFeedback(validSubmission())
		if receipt != nil || !errors.Is(err, errFeedbackUnconfigured) {
			t.Errorf("endpoint %q: got (%v, %v), want errFeedbackUnconfigured", endpoint, receipt, err)
		}
	}
}

// ── Validation ────────────────────────────────────────────────────────────────

func TestSubmitFeedback_ValidationNeverContactsRelay(t *testing.T) {
	var hits atomic.Int32
	useFeedbackServer(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusAccepted)
	})

	cases := []struct {
		name string
		mut  func(*models.FeedbackSubmission)
		want error
	}{
		{"empty category", func(s *models.FeedbackSubmission) { s.Category = "" }, errFeedbackCategory},
		{"unknown category", func(s *models.FeedbackSubmission) { s.Category = "complaint" }, errFeedbackCategory},
		{"empty message", func(s *models.FeedbackSubmission) { s.Message = "" }, errFeedbackEmpty},
		{"blank message", func(s *models.FeedbackSubmission) { s.Message = " \n\t " }, errFeedbackEmpty},
		{"too many runes", func(s *models.FeedbackSubmission) { s.Message = strings.Repeat("é", 2001) }, errFeedbackTooLong},
		{"too many utf16 units", func(s *models.FeedbackSubmission) { s.Message = strings.Repeat("😀", 1001) }, errFeedbackTooLong},
		{"bad email", func(s *models.FeedbackSubmission) { s.Email = "not-an-email" }, errFeedbackEmail},
		{"email without dot", func(s *models.FeedbackSubmission) { s.Email = "a@b" }, errFeedbackEmail},
		{"email with space", func(s *models.FeedbackSubmission) { s.Email = "a b@c.de" }, errFeedbackEmail},
		{"email header injection", func(s *models.FeedbackSubmission) { s.Email = "a@b.co\r\nBcc: x@y.z" }, errFeedbackEmail},
		{"email too long", func(s *models.FeedbackSubmission) { s.Email = strings.Repeat("a", 250) + "@b.co" }, errFeedbackEmail},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validSubmission()
			tc.mut(&req)
			receipt, err := (&App{}).SubmitFeedback(req)
			if receipt != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got (%v, %v), want %v", receipt, err, tc.want)
			}
		})
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("relay contacted %d times for invalid reports", n)
	}
}

// ── Successful delivery and request shape ────────────────────────────────────

func TestSubmitFeedback_PostsNormalizedReportAndParsesReceipt(t *testing.T) {
	var got struct {
		method, path, contentType, userAgent, cookie, auth string
		body                                               map[string]any
	}
	useFeedbackServer(t, func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path = r.Method, r.URL.Path
		got.contentType = r.Header.Get("Content-Type")
		got.userAgent = r.Header.Get("User-Agent")
		got.cookie, got.auth = r.Header.Get("Cookie"), r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &got.body); err != nil {
			t.Errorf("relay body is not JSON: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"reference":"00000000-1234-4000-8000-000000000001"}`))
	})

	receipt, err := (&App{}).SubmitFeedback(models.FeedbackSubmission{
		Category: "  IDEA ",
		Message:  "  Add envelopes.  ",
		Email:    " user@example.com ",
	})
	if err != nil {
		t.Fatalf("SubmitFeedback: %v", err)
	}
	if receipt.Reference != "00000000-1234-4000-8000-000000000001" {
		t.Errorf("reference = %q", receipt.Reference)
	}
	if got.method != http.MethodPost || got.path != "/feedback" {
		t.Errorf("request = %s %s", got.method, got.path)
	}
	if got.contentType != "application/json" {
		t.Errorf("Content-Type = %q", got.contentType)
	}
	if got.userAgent != "Kino/"+version {
		t.Errorf("User-Agent = %q", got.userAgent)
	}
	if got.cookie != "" || got.auth != "" {
		t.Errorf("credentials sent: cookie=%q auth=%q", got.cookie, got.auth)
	}
	want := map[string]any{"category": "idea", "message": "Add envelopes.", "email": "user@example.com"}
	if !reflect.DeepEqual(got.body, want) {
		t.Errorf("body = %v, want %v", got.body, want)
	}
}

func TestSubmitFeedback_OmitsEmailAndDiagnosticsWhenNotProvided(t *testing.T) {
	var keys []string
	useFeedbackServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		for k := range body {
			keys = append(keys, k)
		}
		_, _ = w.Write([]byte(`{"reference":"abc-123"}`))
	})
	req := validSubmission()
	req.Theme, req.RouteName = "dark", "settings" // ignored without opt-in
	if _, err := (&App{}).SubmitFeedback(req); err != nil {
		t.Fatalf("SubmitFeedback: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("payload keys = %v, want only category and message", keys)
	}
}

func TestSubmitFeedback_IncludesExactPreviewDiagnosticsWhenOptedIn(t *testing.T) {
	var diagnostics string
	useFeedbackServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		diagnostics, _ = body["diagnostics"].(string)
		_, _ = w.Write([]byte(`{"reference":"abc-123"}`))
	})
	a := newTestApp(t)
	req := validSubmission()
	req.IncludeDiagnostics, req.Theme, req.RouteName = true, "dark", "budgets"
	if _, err := a.SubmitFeedback(req); err != nil {
		t.Fatalf("SubmitFeedback: %v", err)
	}
	want, err := marshalFeedbackDiagnostics(a.CollectFeedbackDiagnostics("dark", "budgets"))
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics != want {
		t.Fatalf("diagnostics = %q, want preview %q", diagnostics, want)
	}
	if len(diagnostics) > feedbackMaxDiagnostics {
		t.Fatalf("diagnostics is %d bytes", len(diagnostics))
	}
}

// ── Failure handling ──────────────────────────────────────────────────────────

func TestSubmitFeedback_MapsRelayFailuresToFriendlyErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"busy", http.StatusTooManyRequests, `{"error":"busy"}`, errFeedbackBusy},
		{"bad request", http.StatusBadRequest, `{"error":"invalid_report"}`, errFeedbackRejected},
		{"unsupported type", http.StatusUnsupportedMediaType, `{"error":"expected_json"}`, errFeedbackRejected},
		{"delivery unconfirmed", http.StatusBadGateway, `{"error":"delivery_unconfirmed"}`, errFeedbackDelivery},
		{"unavailable", http.StatusServiceUnavailable, `{"error":"unavailable"}`, errFeedbackDelivery},
		{"internal error", http.StatusInternalServerError, `/home/user/secret.kino`, errFeedbackDelivery},
		{"missing reference", http.StatusAccepted, `{}`, errFeedbackDelivery},
		{"malformed reference", http.StatusAccepted, `{"reference":"../../etc/passwd"}`, errFeedbackDelivery},
		{"oversized reference", http.StatusAccepted, `{"reference":"` + strings.Repeat("a", 65) + `"}`, errFeedbackDelivery},
		{"non-JSON body", http.StatusOK, `ok`, errFeedbackDelivery},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useFeedbackServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			receipt, err := (&App{}).SubmitFeedback(validSubmission())
			if receipt != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got (%v, %v), want %v", receipt, err, tc.want)
			}
			if strings.Contains(err.Error(), "/home/") || strings.Contains(err.Error(), "127.0.0.1") {
				t.Fatalf("error leaks details: %q", err)
			}
		})
	}
}

func TestSubmitFeedback_DoesNotFollowRedirects(t *testing.T) {
	var redirectedHits atomic.Int32
	useFeedbackServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			redirectedHits.Add(1)
			_, _ = w.Write([]byte(`{"reference":"abc-123"}`))
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	})
	receipt, err := (&App{}).SubmitFeedback(validSubmission())
	if receipt != nil || !errors.Is(err, errFeedbackDelivery) {
		t.Fatalf("got (%v, %v), want errFeedbackDelivery", receipt, err)
	}
	if n := redirectedHits.Load(); n != 0 {
		t.Fatalf("redirect target was contacted %d times", n)
	}
}

func TestSubmitFeedback_NetworkFailureIsFriendly(t *testing.T) {
	srv := useFeedbackServer(t, func(http.ResponseWriter, *http.Request) {})
	srv.Close()
	receipt, err := (&App{}).SubmitFeedback(validSubmission())
	if receipt != nil || !errors.Is(err, errFeedbackDelivery) {
		t.Fatalf("got (%v, %v), want errFeedbackDelivery", receipt, err)
	}
	if strings.Contains(err.Error(), srv.Listener.Addr().String()) {
		t.Fatalf("error leaks the endpoint address: %q", err)
	}
}

func TestSubmitFeedback_RejectsUntrustedCertificate(t *testing.T) {
	// A TLS server whose certificate the client does not trust must fail.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"reference":"abc-123"}`))
	}))
	defer srv.Close()
	setFeedbackEndpoint(t, srv.URL)
	prev := feedbackTransport
	feedbackTransport = nil
	t.Cleanup(func() { feedbackTransport = prev })
	if _, err := (&App{}).SubmitFeedback(validSubmission()); !errors.Is(err, errFeedbackDelivery) {
		t.Fatalf("untrusted certificate accepted: %v", err)
	}
}

// ── Diagnostics allowlist ─────────────────────────────────────────────────────

func TestFeedbackDiagnostics_StructIsStrictAllowlist(t *testing.T) {
	want := []string{
		"appVersion", "buildType", "os", "arch", "goVersion", "wailsVersion",
		"schemaVersion", "fileOpen", "theme", "routeName",
	}
	typ := reflect.TypeOf(models.FeedbackDiagnostics{})
	if typ.NumField() != len(want) {
		t.Fatalf("FeedbackDiagnostics has %d fields, want %d; review the allowlist before adding fields", typ.NumField(), len(want))
	}
	for i, name := range want {
		if tag := typ.Field(i).Tag.Get("json"); tag != name {
			t.Errorf("field %d json tag = %q, want %q", i, tag, name)
		}
	}
}

func TestCollectFeedbackDiagnostics_ExcludesPathsAndFinancialData(t *testing.T) {
	a := newTestApp(t)
	acc := insertTestAccount(t, a, "Secret Checking 4111111111111111")
	insertTestTx(t, a, acc, mustDate(2026, 12, 1), -123456, nil)
	if err := a.db.SetSetting("payee_hint", "Acme Payroll"); err != nil {
		t.Fatal(err)
	}

	d := a.CollectFeedbackDiagnostics("dark", "transactions")
	if !d.FileOpen || d.SchemaVersion < 2 {
		t.Errorf("fileOpen=%v schemaVersion=%d", d.FileOpen, d.SchemaVersion)
	}
	if d.Theme != "dark" || d.RouteName != "transactions" {
		t.Errorf("theme=%q route=%q", d.Theme, d.RouteName)
	}
	if d.AppVersion != version || d.OS == "" || d.Arch == "" || !strings.HasPrefix(d.GoVersion, "go") {
		t.Errorf("runtime metadata = %+v", d)
	}
	if d.BuildType != "unknown" {
		t.Errorf("buildType without Wails context = %q, want unknown", d.BuildType)
	}

	rendered, err := marshalFeedbackDiagnostics(d)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := []string{
		a.db.Path, ".kino", "test.kino", t.TempDir(), "/home/", "/Users/", `\\Users\\`,
		"Secret Checking", "4111", "1234", "Acme", "payee", "test",
		"balance", "amount", "account", "category", "budget", "ofx", "csv", "@",
	}
	lower := strings.ToLower(rendered)
	for _, needle := range forbidden {
		if needle != "" && strings.Contains(lower, strings.ToLower(needle)) {
			t.Errorf("diagnostics contain forbidden %q:\n%s", needle, rendered)
		}
	}
}

func TestCollectFeedbackDiagnostics_NoFileOpen(t *testing.T) {
	d := (&App{}).CollectFeedbackDiagnostics("light", "setup")
	if d.FileOpen || d.SchemaVersion != 0 {
		t.Errorf("fileOpen=%v schemaVersion=%d, want false/0", d.FileOpen, d.SchemaVersion)
	}
}

func TestCollectFeedbackDiagnostics_SanitizesThemeAndRoute(t *testing.T) {
	cases := []struct{ theme, route, wantTheme, wantRoute string }{
		{"light", "overview", "light", "overview"},
		{" DARK ", "net-worth", "dark", "net-worth"},
		{"system", "cash-flow", "unknown", "cash-flow"},
		{"<script>", "/accounts/42", "unknown", "unknown"},
		{"", "", "unknown", "unknown"},
		{"dark", "Acme Payroll", "dark", "unknown"},
		{"dark", "/home/george/money.kino", "dark", "unknown"},
	}
	for _, tc := range cases {
		d := (&App{}).CollectFeedbackDiagnostics(tc.theme, tc.route)
		if d.Theme != tc.wantTheme || d.RouteName != tc.wantRoute {
			t.Errorf("(%q,%q) -> (%q,%q), want (%q,%q)", tc.theme, tc.route, d.Theme, d.RouteName, tc.wantTheme, tc.wantRoute)
		}
	}
}

func TestCollectFeedbackDiagnostics_SanitizesInjectedVersion(t *testing.T) {
	prev := version
	version = "1.0.0 /home/george/secret.kino"
	t.Cleanup(func() { version = prev })
	if got := (&App{}).CollectFeedbackDiagnostics("", "").AppVersion; got != "unknown" {
		t.Errorf("AppVersion = %q, want unknown", got)
	}
}

func TestMarshalFeedbackDiagnostics_IsDeterministicIndentedJSON(t *testing.T) {
	d := models.FeedbackDiagnostics{
		AppVersion: "1.2.3", BuildType: "production", OS: "darwin", Arch: "arm64",
		GoVersion: "go1.26.0", WailsVersion: "v2.17.1", SchemaVersion: 2, FileOpen: true,
		Theme: "dark", RouteName: "settings",
	}
	got, err := marshalFeedbackDiagnostics(d)
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "appVersion": "1.2.3",
  "buildType": "production",
  "os": "darwin",
  "arch": "arm64",
  "goVersion": "go1.26.0",
  "wailsVersion": "v2.17.1",
  "schemaVersion": 2,
  "fileOpen": true,
  "theme": "dark",
  "routeName": "settings"
}`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
