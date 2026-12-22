package middleware_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	shieldon "github.com/terrylinooo/shieldon.go"
	"github.com/terrylinooo/shieldon.go/actions"
	"github.com/terrylinooo/shieldon.go/alerts"
	"github.com/terrylinooo/shieldon.go/captcha"
	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/dispatch"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/events"
	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/inspection/filters"
	"github.com/terrylinooo/shieldon.go/internal/fakes"
	"github.com/terrylinooo/shieldon.go/internal/fakes/fakecaptcha"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/storage"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// site is an app behind the middleware, wired as docs/guide/middleware.md shows
// it: the rule list, a frequency filter of two requests a minute,
// temporary bans of an hour, the CAPTCHA, and alerts sent after the
// response.
type site struct {
	clock    *clock.Frozen
	rules    *storage.InMemoryRuleRepository
	pipeline *inspection.InspectionPipeline
	firewall *shieldon.Firewall
	captcha  *fakecaptcha.Captcha
	http     *fakes.HTTPClient
	deferred *alerts.DeferredAlerts
	served   int
	handler  http.Handler
	logs     strings.Builder
}

func newSite(t *testing.T, change func(*middleware.Options)) *site {
	t.Helper()
	return newSiteSending(t, fakes.NewHTTPClient(), change)
}

// newSiteSending is newSite with the alert channels posting through client.
func newSiteSending(t *testing.T, client *fakes.HTTPClient, change func(*middleware.Options)) *site {
	t.Helper()
	s := &site{clock: clock.NewFrozenAt(1_700_000_000), captcha: &fakecaptcha.Captcha{}, http: client}
	s.rules = storage.NewInMemoryRuleRepository(s.clock)
	counters := storage.NewInMemoryCounterStore(s.clock)

	composer := must(alerts.NewComposer(alerts.ComposerConfig{Site: "example.com", TimeZone: "UTC"}))
	channels := alerts.FromSettings(alerts.NewHTTPWebhookPoster(s.http), map[string]string{"telegram_bot_token": "123456:ABC-DEF", "telegram_chat_id": "-100"}, nil, nil)
	send := must(alerts.Unthrottled(channels, alerts.BanAlertsConfig{Writer: composer, Kinds: []enums.AlertKind{enums.AlertKindTemporaryBan}}))
	deferred := alerts.NewDeferredAlerts(send)
	s.deferred = deferred

	perMinute := 2
	config := filters.DefaultFrequencyConfig()
	config.PerMinute = &perMinute
	s.pipeline = inspection.NewInspectionPipeline(
		checks.NewRuleListRule(s.rules, s.clock, nil),
		must(filters.NewFrequencyFilter(counters, s.clock, config)),
	)
	s.firewall = shieldon.NewFirewall(s.pipeline,
		shieldon.WithEvents(dispatch.New(deferred.Listeners()...)),
		shieldon.WithTemporaryBans(must(rules.NewTemporaryBans(s.rules, s.clock, 3600))),
		shieldon.WithClock(s.clock),
	)
	opts := middleware.Options{
		Captcha:    s.captcha,
		Challenges: actions.NewResolveChallenge(s.rules, s.pipeline, nil, nil),
		Alerts:     deferred,
		Logger:     slog.New(slog.NewTextHandler(&s.logs, nil)),
	}
	if change != nil {
		change(&opts)
	}
	shield := must(middleware.New(s.firewall, opts))
	s.handler = shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.served++
		// The alerts go out after the handler: none was sent yet.
		w.Header().Set("X-Alerts-Before", string(rune('0'+len(s.http.Bodies))))
		_, _ = io.WriteString(w, "app")
	}))
	return s
}

func (s *site) do(t *testing.T, method, target, ip string, form url.Values) *http.Response {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	request := httptest.NewRequest(method, target, body)
	request.RemoteAddr = ip + ":40000"
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	return recorder.Result()
}

func read(t *testing.T, response *http.Response) string {
	t.Helper()
	return string(must(io.ReadAll(response.Body)))
}

func TestLetsAnAllowedRequestThroughToTheHandler(t *testing.T) {
	s := newSite(t, nil)
	response := s.do(t, "GET", "/shop?page=2", "192.0.2.1", nil)
	if response.StatusCode != http.StatusOK || read(t, response) != "app" || s.served != 1 {
		t.Errorf("status %d, served %d", response.StatusCode, s.served)
	}
}

func TestShowsTheBlockPageToABannedVisitor(t *testing.T) {
	s := newSite(t, nil)
	if _, err := actions.NewBanIP(s.rules, s.clock, nil).Ban(t.Context(), "198.51.100.7"); err != nil {
		t.Fatal(err)
	}
	response := s.do(t, "GET", "/", "198.51.100.7", nil)
	body := read(t, response)
	if response.StatusCode != http.StatusForbidden || s.served != 0 || !strings.Contains(body, "<h1>Access denied</h1>") || strings.Contains(body, "<form") {
		t.Errorf("status %d, served %d, body %q", response.StatusCode, s.served, body)
	}
	for header, want := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store", "Retry-After": "", "X-Content-Type-Options": "nosniff"} {
		if got := response.Header.Get(header); got != want {
			t.Errorf("%s = %q", header, got)
		}
	}
	// A banned visitor posting an answer is refused all the same.
	response = s.do(t, "POST", "/", "198.51.100.7", url.Values{middleware.ChallengeField: {"1"}, "answer": {"human"}})
	if response.StatusCode != http.StatusForbidden || s.captcha.Verified() != 0 {
		t.Errorf("post: status %d, verified %d", response.StatusCode, s.captcha.Verified())
	}
}

func TestChallengesAVisitorOverTheLimitAndLetsThemBackInOnceSolved(t *testing.T) {
	s := newSite(t, nil)
	for range 2 {
		if response := s.do(t, "GET", "/shop?page=2", "192.0.2.10", nil); response.StatusCode != http.StatusOK {
			t.Fatalf("under the limit: %d", response.StatusCode)
		}
	}
	// The limit trips: a temporary ban, the challenge page, and the alert
	// sent once the request is over.
	response := s.do(t, "GET", "/shop?page=2", "192.0.2.10", nil)
	body := read(t, response)
	if response.StatusCode != http.StatusForbidden || s.served != 2 || !strings.Contains(body, `<input type="hidden" name="shieldon_challenge" value="1">`) ||
		!strings.Contains(body, `<input name="answer" aria-label="Answer">`) || strings.Contains(body, "did not work") {
		t.Fatalf("challenge: %d %q", response.StatusCode, body)
	}
	if len(s.http.Bodies) != 1 || !strings.Contains(string(s.http.Bodies[0]), "192.0.2.10 is banned for a while") {
		t.Errorf("alerts = %q", s.http.Bodies)
	}

	// A wrong answer: the form again, saying so.
	response = s.do(t, "POST", "/shop?page=2", "192.0.2.10", url.Values{middleware.ChallengeField: {"1"}, "answer": {"bot"}})
	if body := read(t, response); response.StatusCode != http.StatusForbidden || !strings.Contains(body, "That answer did not work") {
		t.Errorf("wrong answer: %d %q", response.StatusCode, body)
	}

	// The right one: back to the same URL, the ban lifted.
	response = s.do(t, "POST", "/shop?page=2", "192.0.2.10", url.Values{middleware.ChallengeField: {"1"}, "answer": {"human"}})
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/shop?page=2" {
		t.Fatalf("right answer: %d %q", response.StatusCode, response.Header.Get("Location"))
	}
	if rule, _ := s.rules.Find(t.Context(), "192.0.2.10"); rule != nil {
		t.Errorf("the ban stayed: %+v", rule)
	}
	if response := s.do(t, "GET", "/shop?page=2", "192.0.2.10", nil); response.StatusCode != http.StatusOK || read(t, response) != "app" {
		t.Errorf("after: %d", response.StatusCode)
	}
	if response.Header.Get("X-Alerts-Before") != "" {
		t.Error("the redirect reached the handler")
	}
}

func TestRunsTheCaptchaFlowOverARealServer(t *testing.T) {
	s := newSite(t, nil)
	server := httptest.NewServer(s.handler)
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	// Each body is read to its end before the next request: the end of a
	// flushed response arrives only once ServeHTTP has returned, after the
	// alerts went out, and the connection is then reused.
	for range 2 {
		drain(must(client.Get(server.URL + "/")))
	}
	challenged := must(client.Get(server.URL + "/"))
	drain(challenged)
	solved := must(client.PostForm(server.URL+"/", url.Values{middleware.ChallengeField: {"1"}, "answer": {"human"}}))
	drain(solved)
	back := must(client.Get(server.URL + "/"))
	defer back.Body.Close()
	if challenged.StatusCode != http.StatusForbidden || solved.StatusCode != http.StatusSeeOther || back.StatusCode != http.StatusOK {
		t.Errorf("statuses %d, %d, %d", challenged.StatusCode, solved.StatusCode, back.StatusCode)
	}
	if got := back.Header.Get("X-Alerts-Before"); got != "1" {
		t.Errorf("alerts before the last request: %s", got)
	}
}

// drain reads a response's body to its end and closes it.
func drain(response *http.Response) {
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
}

func TestBlocksAChallengedVisitorWhenThereIsNoCaptcha(t *testing.T) {
	s := newSite(t, func(o *middleware.Options) { o.Captcha, o.Challenges = nil, nil })
	for range 2 {
		s.do(t, "GET", "/", "192.0.2.10", nil)
	}
	response := s.do(t, "GET", "/", "192.0.2.10", nil)
	if body := read(t, response); response.StatusCode != http.StatusForbidden || strings.Contains(body, "<form") {
		t.Errorf("%d %q", response.StatusCode, body)
	}
}

// stage answers every request with its verdict.
type stage struct {
	verdict *inspection.Verdict
	err     error
}

func (s stage) Inspect(context.Context, *inspection.Visitor) (*inspection.Verdict, error) {
	return s.verdict, s.err
}

func behind(t *testing.T, s stage, opts middleware.Options) http.Handler {
	t.Helper()
	shield := must(middleware.New(shieldon.NewFirewall(inspection.NewInspectionPipeline(s)), opts))
	return shield(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "app") }))
}

func serve(handler http.Handler, method string, form url.Values) *http.Response {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	request := httptest.NewRequest(method, "/", body)
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Result()
}

func TestQueuesWith503AndDeniesWithRetryAfter(t *testing.T) {
	// The online limit's own context (filters.SessionLimitFilter): the
	// position and the limit, no retry_after, so no Retry-After.
	queue := serve(behind(t, stage{verdict: inspection.Queue(enums.ReasonOnlineLimitReached, map[string]any{inspection.ContextPosition: 4, inspection.ContextLimit: 100})}, middleware.Options{}), "GET", nil)
	if body := read(t, queue); queue.StatusCode != http.StatusServiceUnavailable || queue.Header.Get("Retry-After") != "" || !strings.Contains(body, "The site is busy") {
		t.Errorf("queue: %d %q %q", queue.StatusCode, queue.Header.Get("Retry-After"), body)
	}
	// A stage of your own may give one.
	queue = serve(behind(t, stage{verdict: inspection.Queue(enums.ReasonOnlineLimitReached, map[string]any{inspection.ContextRetryAfter: 30, inspection.ContextPosition: 4})}, middleware.Options{}), "GET", nil)
	if body := read(t, queue); queue.StatusCode != http.StatusServiceUnavailable || queue.Header.Get("Retry-After") != "30" || !strings.Contains(body, "30 seconds") {
		t.Errorf("queue with retry_after: %d %q %q", queue.StatusCode, queue.Header.Get("Retry-After"), body)
	}
	deny := serve(behind(t, stage{verdict: inspection.Deny(enums.ReasonIPDenied, "", map[string]any{inspection.ContextRetryAfter: 60}, nil)}, middleware.Options{}), "GET", nil)
	if deny.StatusCode != http.StatusForbidden || deny.Header.Get("Retry-After") != "60" {
		t.Errorf("deny: %d %q", deny.StatusCode, deny.Header.Get("Retry-After"))
	}
}

type seconds uint16

func TestReadsRetryAfterOfAnyIntegerType(t *testing.T) {
	for _, c := range []struct {
		value any
		want  string
	}{
		{int64(60), "60"},
		{int32(61), "61"},
		{uint(62), "62"},
		{uint64(63), "63"},
		{seconds(64), "64"},
		{uint64(1 << 63), "2147483647"},
		{int64(1 << 40), "2147483647"},
		{-5, ""},
		{"60", ""},
		{60.0, ""},
	} {
		deny := serve(behind(t, stage{verdict: inspection.Deny(enums.ReasonIPDenied, "", map[string]any{inspection.ContextRetryAfter: c.value}, nil)}, middleware.Options{}), "GET", nil)
		if got := deny.Header.Get("Retry-After"); deny.StatusCode != http.StatusForbidden || got != c.want {
			t.Errorf("%T(%v): %d %q, want %q", c.value, c.value, deny.StatusCode, got, c.want)
		}
	}
}

func TestFailsClosedOrOpenWhenTheRequestCannotBeInspected(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	broken := stage{err: errors.New("store down")}
	if response := serve(behind(t, broken, middleware.Options{Logger: logger}), "GET", nil); response.StatusCode != http.StatusServiceUnavailable || response.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("closed: %d", response.StatusCode)
	}
	if response := serve(behind(t, broken, middleware.Options{Logger: logger, FailOpen: true}), "GET", nil); response.StatusCode != http.StatusOK {
		t.Errorf("open: %d", response.StatusCode)
	}
	if !strings.Contains(logs.String(), "store down") {
		t.Errorf("logs = %q", logs.String())
	}
	// A request whose client address cannot be read.
	handler := behind(t, stage{}, middleware.Options{Logger: logger})
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "@"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Errorf("bad address: %d", recorder.Code)
	}
}

func TestSkipsTheRequestsItIsToldTo(t *testing.T) {
	handler := behind(t, stage{verdict: inspection.Deny(enums.ReasonIPDenied, "", nil, nil)}, middleware.Options{Skip: func(r *http.Request) bool { return r.URL.Path == "/" }})
	if response := serve(handler, "GET", nil); response.StatusCode != http.StatusOK {
		t.Errorf("status %d", response.StatusCode)
	}
}

// styledCaptcha is a CAPTCHA with styles whose form or check can fail.
type styledCaptcha struct {
	fakecaptcha.Captcha
	formErr error
}

func (c *styledCaptcha) Form(ctx context.Context, v *inspection.Visitor, o captcha.FormOptions) (string, error) {
	if c.formErr != nil {
		return "", c.formErr
	}
	return c.Captcha.Form(ctx, v, o)
}

func (*styledCaptcha) Styles() string { return ".slider{width:10px}" }

type failingFind struct{ rules.RuleRepository }

func (failingFind) Find(context.Context, string) (*rules.Rule, error) {
	return nil, errors.New("find failed")
}

func TestRendersTheCaptchasStylesNonceAndLanguage(t *testing.T) {
	challenge := stage{verdict: inspection.Challenge(enums.ReasonMinutelyLimit, "", nil)}
	repo := storage.NewInMemoryRuleRepository(clock.NewFrozenAt(1_700_000_000))
	opts := middleware.Options{
		Captcha:     &styledCaptcha{},
		Challenges:  actions.NewResolveChallenge(repo, inspection.NewInspectionPipeline(), nil, nil),
		FormOptions: func(*http.Request) captcha.FormOptions { return captcha.FormOptions{Locale: "zh_TW", Nonce: "n0nce"} },
		Visitors:    must(httpx.NewVisitorFactory(nil)),
		SessionID:   func(*http.Request) string { return "s1" },
	}
	body := read(t, serve(behind(t, challenge, opts), "GET", nil))
	for _, want := range []string{`<html lang="zh-TW">`, `<style nonce="n0nce">.slider{width:10px}</style>`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in %q", want, body)
		}
	}
	blocked := read(t, serve(behind(t, stage{verdict: inspection.Deny(enums.ReasonIPDenied, "", nil, nil)}, opts), "GET", nil))
	if !strings.Contains(blocked, `<html lang="zh-TW">`) {
		t.Errorf("block page: %q", blocked)
	}
	// A POST without the challenge field only shows the form.
	if response := serve(behind(t, challenge, opts), "POST", url.Values{"q": {"1"}}); response.StatusCode != http.StatusForbidden || !strings.Contains(read(t, response), "<form") {
		t.Errorf("plain post: %d", response.StatusCode)
	}
}

func TestAnswersUnavailableWhenTheCaptchaOrTheRuleStoreFails(t *testing.T) {
	challenge := stage{verdict: inspection.Challenge(enums.ReasonMinutelyLimit, "", nil)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	broken := middleware.Options{
		Captcha:    &styledCaptcha{formErr: errors.New("font missing")},
		Challenges: actions.NewResolveChallenge(failingFind{}, inspection.NewInspectionPipeline(), nil, nil),
		Logger:     logger,
	}
	if response := serve(behind(t, challenge, broken), "GET", nil); response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("form: %d", response.StatusCode)
	}
	if response := serve(behind(t, challenge, broken), "POST", url.Values{middleware.ChallengeField: {"1"}}); response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("resolve: %d", response.StatusCode)
	}
}

func TestFallsBackToPlainTextWhenThePageCannotBeRendered(t *testing.T) {
	opts := middleware.Options{
		Render: func(io.Writer, middleware.Page) error { return errors.New("template broken") },
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	response := serve(behind(t, stage{verdict: inspection.Deny(enums.ReasonIPDenied, "", nil, nil)}, opts), "GET", nil)
	if body := read(t, response); response.StatusCode != http.StatusForbidden || body != "Forbidden" || response.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("%d %q", response.StatusCode, body)
	}
}

func TestNewRefusesAMissingFirewallOrResolver(t *testing.T) {
	if _, err := middleware.New(nil, middleware.Options{}); !errors.Is(err, middleware.ErrInvalidOptions) {
		t.Errorf("no firewall: %v", err)
	}
	firewall := shieldon.NewFirewall(inspection.NewInspectionPipeline())
	if _, err := middleware.New(firewall, middleware.Options{Captcha: &fakecaptcha.Captcha{}}); !errors.Is(err, middleware.ErrInvalidOptions) {
		t.Errorf("no resolver: %v", err)
	}
	// The defaults: no logger given.
	if _, err := middleware.New(firewall, middleware.Options{}); err != nil {
		t.Error(err)
	}
}

func TestSendsASolvedVisitorBackOnThisSiteOnly(t *testing.T) {
	challenge := stage{verdict: inspection.Challenge(enums.ReasonMinutelyLimit, "", nil)}
	repo := storage.NewInMemoryRuleRepository(clock.NewFrozenAt(1_700_000_000))
	handler := behind(t, challenge, middleware.Options{
		Captcha:    &fakecaptcha.Captcha{},
		Challenges: actions.NewResolveChallenge(repo, inspection.NewInspectionPipeline(), nil, nil),
	})
	answer := url.Values{middleware.ChallengeField: {"1"}, "answer": {"human"}}.Encode()
	for target, want := range map[string]string{
		"/shop?page=2":      "/shop?page=2",
		"//evil.example/x":  "/",
		"/\\evil.example/x": "/%5Cevil.example/x",
		"opaque:not-a-path": "/",
	} {
		request := httptest.NewRequest("POST", "/", strings.NewReader(answer))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if strings.HasPrefix(target, "opaque:") {
			request.URL = &url.URL{Opaque: strings.TrimPrefix(target, "opaque:")}
		} else {
			request.URL = &url.URL{Path: target[:strings.IndexAny(target+"?", "?")]}
			if i := strings.Index(target, "?"); i >= 0 {
				request.URL.RawQuery = target[i+1:]
			}
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != want {
			t.Errorf("%s: %d %q", target, recorder.Code, recorder.Header().Get("Location"))
		}
	}
}

// gatedClient is an alert channel that does not answer until the test
// opens its gate.
func gatedClient(gate <-chan struct{}, entered chan<- struct{}) *fakes.HTTPClient {
	return fakes.NewHTTPClientWith(func() (*http.Response, error) {
		entered <- struct{}{}
		<-gate
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
}

// The request that causes a ban gets its page before the alert channels
// are called: the response is flushed, then the alerts go out.
func TestSendsTheResponseBeforeTheDeferredAlerts(t *testing.T) {
	gate, entered := make(chan struct{}), make(chan struct{}, 1)
	s := newSiteSending(t, gatedClient(gate, entered), nil)
	server := httptest.NewServer(s.handler)
	defer server.Close()
	defer close(gate)
	client := server.Client()

	for range 2 {
		_ = must(client.Get(server.URL + "/")).Body.Close()
	}
	got := make(chan *http.Response, 1)
	go func() {
		response, err := client.Get(server.URL + "/")
		if err != nil {
			got <- nil
			return
		}
		got <- response
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the alert was never sent")
	}
	// The channel is still waiting at the gate: the client has the page.
	select {
	case response := <-got:
		if response == nil || response.StatusCode != http.StatusForbidden {
			t.Fatalf("response: %v", response)
		}
		_ = response.Body.Close()
	case <-time.After(5 * time.Second):
		t.Fatal("the client waited for the alert channels")
	}
}

// countingResolver is a resolver of the application's own, in front of
// actions.ResolveChallenge.
type countingResolver struct {
	middleware.ChallengeResolver
	calls int
}

func (c *countingResolver) Resolve(ctx context.Context, v *inspection.Visitor, cp captcha.Captcha, answer url.Values) (enums.ChallengeOutcome, error) {
	c.calls++
	return c.ChallengeResolver.Resolve(ctx, v, cp, answer)
}

func TestTakesAResolverOfTheApplicationsOwn(t *testing.T) {
	var resolver *countingResolver
	s := newSite(t, func(o *middleware.Options) {
		resolver = &countingResolver{ChallengeResolver: o.Challenges}
		o.Challenges = resolver
	})
	for range 3 {
		s.do(t, "GET", "/", "192.0.2.10", nil)
	}
	response := s.do(t, "POST", "/", "192.0.2.10", url.Values{middleware.ChallengeField: {"1"}, "answer": {"human"}})
	if response.StatusCode != http.StatusSeeOther || resolver.calls != 1 {
		t.Errorf("status %d, calls %d", response.StatusCode, resolver.calls)
	}
}

// Every request through the middleware has a bucket of its own (Begin):
// it sends its own alerts only, never those held without Begin by code
// outside it (a job, a command), which wait for their own Send.
func TestScopesTheDeferredAlertsOfEachRequest(t *testing.T) {
	s := newSite(t, nil)
	outside := context.Background()
	ban := must(rules.TemporaryDeny("198.51.100.9", enums.ReasonSecondlyLimit, s.clock.Now(), s.clock.Now().Add(time.Hour)))
	s.deferred.Hold(outside, &events.IPBanned{Rule: ban})

	for range 3 { // the third request is banned and sends its alert
		_ = s.do(t, "GET", "/", "192.0.2.1", nil)
	}
	if len(s.http.Bodies) != 1 || !strings.Contains(string(s.http.Bodies[0]), "192.0.2.1") {
		t.Fatalf("alerts sent by the requests: %q", s.http.Bodies)
	}
	if s.deferred.Pending(outside) != 1 {
		t.Fatal("a request sent an alert held outside it")
	}
	s.deferred.Send(outside)
	if len(s.http.Bodies) != 2 || !strings.Contains(string(s.http.Bodies[1]), "198.51.100.9") {
		t.Errorf("alerts: %q", s.http.Bodies)
	}
}
