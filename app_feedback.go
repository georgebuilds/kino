package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	goruntime "runtime"
	"runtime/debug"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"kino/internal/models"
)

// feedbackEndpoint is injected at build time via
// -ldflags "-X main.feedbackEndpoint=https://...". Development builds leave it
// empty, which disables sending while Copy and Email fallbacks keep working.
var feedbackEndpoint = ""

// feedbackTransport lets tests route requests to an httptest TLS server. Nil
// means http.DefaultTransport.
var feedbackTransport http.RoundTripper

const (
	feedbackTimeout          = 10 * time.Second
	feedbackMaxMessage       = 2000
	feedbackMaxEmail         = 254
	feedbackMaxDiagnostics   = 1024
	feedbackMaxResponseBytes = 4 * 1024
	wailsModulePath          = "github.com/wailsapp/wails/v2"
)

// Friendly, path-free errors shown in the dialog. Each failure keeps the draft
// so the user can retry or fall back to Copy report or Open email draft.
var (
	errFeedbackUnconfigured = errors.New("Sending feedback is not available in this build. Use Copy report or Open email draft instead.")
	errFeedbackCategory     = errors.New("Choose a feedback category.")
	errFeedbackEmpty        = errors.New("Write a message before sending.")
	errFeedbackTooLong      = errors.New("Keep the message to 2,000 characters or fewer.")
	errFeedbackEmail        = errors.New("Enter a valid email address, or leave the email field blank.")
	errFeedbackBusy         = errors.New("The feedback service is busy right now. Try again in a little while, or use Copy report or Open email draft.")
	errFeedbackRejected     = errors.New("The feedback service could not accept this report. Check the message and email, or use Copy report or Open email draft.")
	errFeedbackDelivery     = errors.New("Kino could not confirm delivery of your feedback. Your draft is still here, so try again later or use Copy report or Open email draft.")
	errFeedbackDiagnostics  = errors.New("Diagnostics could not be attached. Turn off Include basic app diagnostics and try again.")
)

var (
	feedbackCategories = map[string]bool{"bug": true, "idea": true, "general": true, "praise": true}
	// Static route names from frontend/src/router/index.ts. Anything else,
	// including dynamic params, is reported as "unknown".
	feedbackRouteNames = map[string]bool{
		"setup": true, "overview": true, "transactions": true, "budgets": true,
		"net-worth": true, "cash-flow": true, "accounts": true, "settings": true,
	}
	feedbackBuildTypes = map[string]bool{"production": true, "development": true, "debug": true}
	feedbackEmailShape = regexp.MustCompile(`^[^@]+@[^@]+\.[^@]+$`)
	feedbackReference  = regexp.MustCompile(`^[a-zA-Z0-9-]{1,64}$`)
	feedbackVersionish = regexp.MustCompile(`^[0-9A-Za-z.+_-]{1,64}$`)
)

// IsFeedbackConfigured reports whether this build can send feedback.
func (a *App) IsFeedbackConfigured() bool {
	_, ok := parseFeedbackEndpoint()
	return ok
}

func parseFeedbackEndpoint() (string, bool) {
	raw := strings.TrimSpace(feedbackEndpoint)
	if !strings.HasPrefix(raw, "https://") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", false
	}
	return u.String(), true
}

// CollectFeedbackDiagnostics returns the exact allowlisted metadata that
// SubmitFeedback attaches when the user opts in.
func (a *App) CollectFeedbackDiagnostics(theme string, routeName string) models.FeedbackDiagnostics {
	a.mu.RLock()
	fileOpen := a.db != nil
	schema := 0
	if fileOpen {
		if v, err := a.db.SchemaVersion(); err == nil && v >= 0 {
			schema = v
		}
	}
	ctx := a.ctx
	a.mu.RUnlock()

	return models.FeedbackDiagnostics{
		AppVersion:    sanitizeVersionish(version),
		BuildType:     feedbackBuildType(ctx),
		OS:            sanitizeVersionish(goruntime.GOOS),
		Arch:          sanitizeVersionish(goruntime.GOARCH),
		GoVersion:     sanitizeVersionish(goruntime.Version()),
		WailsVersion:  wailsModuleVersion(),
		SchemaVersion: schema,
		FileOpen:      fileOpen,
		Theme:         sanitizeFeedbackTheme(theme),
		RouteName:     sanitizeFeedbackRoute(routeName),
	}
}

// SubmitFeedback validates the report and posts it to the feedback relay.
func (a *App) SubmitFeedback(req models.FeedbackSubmission) (*models.FeedbackReceipt, error) {
	endpoint, ok := parseFeedbackEndpoint()
	if !ok {
		return nil, errFeedbackUnconfigured
	}
	payload, err := a.buildFeedbackPayload(req)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, errFeedbackDelivery
	}
	return postFeedback(endpoint, body)
}

type feedbackPayload struct {
	Category    string `json:"category"`
	Message     string `json:"message"`
	Email       string `json:"email,omitempty"`
	Diagnostics string `json:"diagnostics,omitempty"`
}

func (a *App) buildFeedbackPayload(req models.FeedbackSubmission) (feedbackPayload, error) {
	category := strings.ToLower(strings.TrimSpace(req.Category))
	if !feedbackCategories[category] {
		return feedbackPayload{}, errFeedbackCategory
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return feedbackPayload{}, errFeedbackEmpty
	}
	// The relay measures JavaScript string length (UTF-16 units), which is
	// stricter than runes for emoji, so enforce both.
	if utf8.RuneCountInString(message) > feedbackMaxMessage || utf16Len(message) > feedbackMaxMessage {
		return feedbackPayload{}, errFeedbackTooLong
	}
	email, err := validateFeedbackEmail(req.Email)
	if err != nil {
		return feedbackPayload{}, err
	}
	p := feedbackPayload{Category: category, Message: message, Email: email}
	if req.IncludeDiagnostics {
		diag, err := marshalFeedbackDiagnostics(a.CollectFeedbackDiagnostics(req.Theme, req.RouteName))
		if err != nil {
			return feedbackPayload{}, errFeedbackDiagnostics
		}
		p.Diagnostics = diag
	}
	return p, nil
}

func validateFeedbackEmail(raw string) (string, error) {
	email := strings.TrimSpace(raw)
	if email == "" {
		return "", nil
	}
	if len(email) > feedbackMaxEmail || utf16Len(email) > feedbackMaxEmail || strings.ContainsAny(email, "\r\n") {
		return "", errFeedbackEmail
	}
	for _, r := range email {
		if unicode.IsSpace(r) || r == '\uFEFF' {
			return "", errFeedbackEmail
		}
	}
	if !feedbackEmailShape.MatchString(email) {
		return "", errFeedbackEmail
	}
	return email, nil
}

// marshalFeedbackDiagnostics renders diagnostics as two-space indented JSON
// without HTML escaping, byte-identical to JSON.stringify(d, null, 2) in the
// dialog preview.
func marshalFeedbackDiagnostics(d models.FeedbackDiagnostics) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return "", err
	}
	out := strings.TrimRight(buf.String(), "\n")
	if len(out) > feedbackMaxDiagnostics {
		return "", errFeedbackDiagnostics
	}
	return out, nil
}

func newFeedbackClient() *http.Client {
	return &http.Client{
		Timeout:   feedbackTimeout,
		Transport: feedbackTransport,
		Jar:       nil,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func postFeedback(endpoint string, body []byte) (*models.FeedbackReceipt, error) {
	ctx, cancel := context.WithTimeout(context.Background(), feedbackTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errFeedbackDelivery
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Kino/"+sanitizeVersionish(version))

	resp, err := newFeedbackClient().Do(req)
	if err != nil {
		return nil, errFeedbackDelivery
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, feedbackMaxResponseBytes))

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, errFeedbackBusy
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return nil, errFeedbackRejected
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, errFeedbackDelivery
	}

	var receipt struct {
		Reference string `json:"reference"`
	}
	if err := json.Unmarshal(data, &receipt); err != nil || !feedbackReference.MatchString(receipt.Reference) {
		return nil, errFeedbackDelivery
	}
	return &models.FeedbackReceipt{Reference: receipt.Reference}, nil
}

func sanitizeFeedbackTheme(theme string) string {
	switch strings.ToLower(strings.TrimSpace(theme)) {
	case "light":
		return "light"
	case "dark":
		return "dark"
	}
	return "unknown"
}

func sanitizeFeedbackRoute(name string) string {
	n := strings.TrimSpace(name)
	if feedbackRouteNames[n] {
		return n
	}
	return "unknown"
}

func sanitizeVersionish(s string) string {
	if feedbackVersionish.MatchString(s) {
		return s
	}
	return "unknown"
}

// feedbackBuildType reads the Wails build type. Without a Wails runtime
// context (tests, early startup) it reports "unknown".
func feedbackBuildType(ctx context.Context) (buildType string) {
	if ctx == nil || ctx.Value("frontend") == nil {
		return "unknown"
	}
	defer func() {
		if recover() != nil {
			buildType = "unknown"
		}
	}()
	bt := wailsruntime.Environment(ctx).BuildType
	if feedbackBuildTypes[bt] {
		return bt
	}
	return "unknown"
}

func wailsModuleVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range info.Deps {
		if dep.Path == wailsModulePath {
			if dep.Replace != nil && dep.Replace.Version != "" {
				return sanitizeVersionish(dep.Replace.Version)
			}
			return sanitizeVersionish(dep.Version)
		}
	}
	return "unknown"
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}
