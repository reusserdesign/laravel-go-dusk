package webdriver_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// request is a command the fake remote end received.
type request struct {
	Method string
	Path   string
	Body   map[string]any
}

// remote is a fake WebDriver remote end that answers each command with the
// value its handler returns, and records what it received.
type remote struct {
	t        *testing.T
	mu       sync.Mutex
	received []request
	handlers map[string]func(body map[string]any) (int, any)
}

func newRemote(t *testing.T) (*remote, *httptest.Server) {
	r := &remote{t: t, handlers: map[string]func(map[string]any) (int, any){}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		data, _ := io.ReadAll(req.Body)
		if len(data) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				t.Errorf("%s %s sent a body that isn't JSON: %s", req.Method, req.URL.Path, data)
			}
		}
		r.mu.Lock()
		r.received = append(r.received, request{req.Method, req.URL.Path, body})
		handler := r.handlers[req.Method+" "+req.URL.Path]
		r.mu.Unlock()

		status, value := http.StatusOK, any(nil)
		if handler != nil {
			status, value = handler(body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"value": value})
	}))
	t.Cleanup(server.Close)

	return r, server
}

func (r *remote) on(route string, handler func(body map[string]any) (int, any)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[route] = handler
}

func (r *remote) value(route string, value any) {
	r.on(route, func(map[string]any) (int, any) { return http.StatusOK, value })
}

func (r *remote) last() request {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.received[len(r.received)-1]
}

func ref(id string) map[string]string {
	return map[string]string{webdriver.ElementKey: id}
}

func session(t *testing.T) (*remote, *webdriver.Session) {
	r, server := newRemote(t)
	r.value("POST /session", map[string]any{"sessionId": "abc", "capabilities": map[string]any{"browserName": "chrome"}})
	s, err := webdriver.NewSession(context.Background(), server.URL, webdriver.Capabilities{"browserName": "chrome"})
	if err != nil {
		t.Fatal(err)
	}

	return r, s
}

func TestNewSessionSendsAlwaysMatchCapabilities(t *testing.T) {
	r, s := session(t)

	got := r.last()
	want := map[string]any{"capabilities": map[string]any{"alwaysMatch": map[string]any{"browserName": "chrome"}}}
	if got.Method != "POST" || got.Path != "/session" || !reflect.DeepEqual(got.Body, want) {
		t.Fatalf("got %+v", got)
	}
	if s.ID != "abc" || s.BrowserName() != "chrome" {
		t.Fatalf("session %+v", s)
	}
}

func TestErrorsCarryTheirW3CCode(t *testing.T) {
	r, s := session(t)
	r.on("POST /session/abc/element", func(map[string]any) (int, any) {
		return http.StatusNotFound, map[string]any{"error": "no such element", "message": "no such element: Unable to locate element\n  (Session info: chrome=120)", "stacktrace": ""}
	})

	_, err := s.FindElement(context.Background(), webdriver.ByCSSSelector, "#missing")
	if !webdriver.IsCode(err, webdriver.CodeNoSuchElement) {
		t.Fatalf("got %v", err)
	}
	if err.Error() != "no such element: no such element: Unable to locate element" {
		t.Fatalf("message %q", err.Error())
	}
	if body := r.last().Body; body["using"] != "css selector" || body["value"] != "#missing" {
		t.Fatalf("body %v", body)
	}
}

func TestErrorsWithoutAJSONBody(t *testing.T) {
	_, server := newRemote(t)
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "upstream down", http.StatusBadGateway)
	}))
	defer broken.Close()
	_ = server

	_, err := webdriver.NewSession(context.Background(), broken.URL, nil)
	var e *webdriver.Error
	if !strings.Contains(err.Error(), "upstream down") || !asError(err, &e) || e.Status != http.StatusBadGateway {
		t.Fatalf("got %v", err)
	}
}

func asError(err error, target **webdriver.Error) bool {
	e, ok := err.(*webdriver.Error)
	*target = e

	return ok
}

func TestElementsAndTheirCommands(t *testing.T) {
	r, s := session(t)
	ctx := context.Background()
	r.value("POST /session/abc/elements", []any{ref("e1"), ref("e2")})
	r.value("POST /session/abc/element/e1/element", ref("e3"))
	r.value("GET /session/abc/element/e3/text", "Hello")
	r.on("POST /session/abc/execute/sync", func(body map[string]any) (int, any) {
		args := body["args"].([]any)
		if args[0].(map[string]any)[webdriver.ElementKey] != "e3" {
			return 200, nil
		}
		if args[1] == "value" {
			return 200, "taylor"
		}
		return 200, nil
	})
	r.value("GET /session/abc/element/e3/attribute/value", "")
	r.value("GET /session/abc/element/e3/name", "input")
	r.value("GET /session/abc/element/e3/displayed", true)
	r.value("GET /session/abc/element/e3/enabled", false)
	r.value("GET /session/abc/element/e3/selected", true)
	r.value("GET /session/abc/element/e3/rect", map[string]any{"x": 1, "y": 2, "width": 30, "height": 40})
	r.value("GET /session/abc/element/e3/screenshot", base64.StdEncoding.EncodeToString([]byte("png")))

	elements, err := s.FindElements(ctx, webdriver.ByCSSSelector, "form")
	if err != nil || len(elements) != 2 || elements[1].ID != "e2" {
		t.Fatalf("elements %v %v", elements, err)
	}
	input, err := elements[0].FindElement(ctx, webdriver.ByCSSSelector, "input")
	if err != nil || input.ID != "e3" {
		t.Fatalf("input %v %v", input, err)
	}

	text, _ := input.Text(ctx)
	value, ok, _ := input.Attribute(ctx, "value")
	_, missing, _ := input.Attribute(ctx, "missing")
	served, servedOK, _ := input.DOMAttribute(ctx, "value")
	if served != "" || !servedOK {
		t.Fatalf("DOM attribute %q %v", served, servedOK)
	}
	tag, _ := input.TagName(ctx)
	displayed, _ := input.IsDisplayed(ctx)
	enabled, _ := input.IsEnabled(ctx)
	selected, _ := input.IsSelected(ctx)
	rect, _ := input.Rect(ctx)
	png, _ := input.Screenshot(ctx)
	if text != "Hello" || value != "taylor" || !ok || missing || tag != "input" || !displayed || enabled || !selected ||
		rect != (webdriver.Rect{X: 1, Y: 2, Width: 30, Height: 40}) || string(png) != "png" {
		t.Fatalf("got %q %q %v %v %q %v %v %v %v %q", text, value, ok, missing, tag, displayed, enabled, selected, rect, png)
	}

	if err := input.SendKeys(ctx, "secret"+webdriver.Enter); err != nil {
		t.Fatal(err)
	}
	if got := r.last(); got.Path != "/session/abc/element/e3/value" || got.Body["text"] != "secret\ue007" {
		t.Fatalf("send keys %+v", got)
	}
	if err := input.Clear(ctx); err != nil || r.last().Path != "/session/abc/element/e3/clear" {
		t.Fatalf("clear %v %+v", err, r.last())
	}
	if err := input.Click(ctx); err != nil || r.last().Path != "/session/abc/element/e3/click" {
		t.Fatalf("click %v %+v", err, r.last())
	}
}

func TestExecuteScriptPassesAndRevivesElements(t *testing.T) {
	r, s := session(t)
	r.value("POST /session/abc/execute/sync", map[string]any{"button": ref("e9"), "list": []any{ref("e8"), 3.0}})

	result, err := s.ExecuteScript(context.Background(), "return 1", webdriver.NewElement(s, "e1"), "two")
	if err != nil {
		t.Fatal(err)
	}
	body := r.last().Body
	if body["script"] != "return 1" || !reflect.DeepEqual(body["args"], []any{map[string]any{webdriver.ElementKey: "e1"}, "two"}) {
		t.Fatalf("body %v", body)
	}
	got := result.(map[string]any)
	if got["button"].(*webdriver.Element).ID != "e9" || got["list"].([]any)[0].(*webdriver.Element).ID != "e8" {
		t.Fatalf("result %v", got)
	}

	if _, err := s.ExecuteAsyncScript(context.Background(), "arguments[0]()"); err != nil {
		t.Fatal(err)
	}
	if got := r.last(); got.Path != "/session/abc/execute/async" || !reflect.DeepEqual(got.Body["args"], []any{}) {
		t.Fatalf("async %+v", got)
	}
}

func TestNavigationWindowFramesAndAlerts(t *testing.T) {
	r, s := session(t)
	ctx := context.Background()
	r.value("GET /session/abc/url", "http://example.test/home")
	r.value("GET /session/abc/title", "Home")
	r.value("GET /session/abc/source", "<html></html>")
	r.value("GET /session/abc/alert/text", "Sure?")
	r.value("GET /session/abc/window/rect", map[string]any{"width": 800, "height": 600})
	r.value("GET /session/abc/element/active", ref("focus"))

	steps := []struct {
		run    func() error
		method string
		path   string
		body   map[string]any
	}{
		{func() error { return s.Navigate(ctx, "http://example.test") }, "POST", "/session/abc/url", map[string]any{"url": "http://example.test"}},
		{func() error { return s.Back(ctx) }, "POST", "/session/abc/back", map[string]any{}},
		{func() error { return s.Forward(ctx) }, "POST", "/session/abc/forward", map[string]any{}},
		{func() error { return s.Refresh(ctx) }, "POST", "/session/abc/refresh", map[string]any{}},
		{func() error { return s.SetWindowSize(ctx, 640, 480) }, "POST", "/session/abc/window/rect", map[string]any{"width": 640.0, "height": 480.0}},
		{func() error { return s.SetWindowPosition(ctx, 5, 6) }, "POST", "/session/abc/window/rect", map[string]any{"x": 5.0, "y": 6.0}},
		{func() error { return s.Maximize(ctx) }, "POST", "/session/abc/window/maximize", map[string]any{}},
		{func() error { return s.SwitchToFrame(ctx, webdriver.NewElement(s, "f1")) }, "POST", "/session/abc/frame", map[string]any{"id": map[string]any{webdriver.ElementKey: "f1"}}},
		{func() error { return s.SwitchToFrame(ctx, nil) }, "POST", "/session/abc/frame", map[string]any{"id": nil}},
		{func() error { return s.SwitchToParentFrame(ctx) }, "POST", "/session/abc/frame/parent", map[string]any{}},
		{func() error { return s.AcceptAlert(ctx) }, "POST", "/session/abc/alert/accept", map[string]any{}},
		{func() error { return s.DismissAlert(ctx) }, "POST", "/session/abc/alert/dismiss", map[string]any{}},
		{func() error { return s.SendAlertText(ctx, "Taylor") }, "POST", "/session/abc/alert/text", map[string]any{"text": "Taylor"}},
		{func() error {
			return s.SetTimeouts(ctx, webdriver.Timeouts{Script: 3 * time.Second})
		}, "POST", "/session/abc/timeouts", map[string]any{"script": 3000.0}},
		{func() error { return s.ReleaseActions(ctx) }, "DELETE", "/session/abc/actions", nil},
		{func() error { return s.Quit(ctx) }, "DELETE", "/session/abc", nil},
	}
	for _, step := range steps {
		if err := step.run(); err != nil {
			t.Fatalf("%s %s: %v", step.method, step.path, err)
		}
		got := r.last()
		if got.Method != step.method || got.Path != step.path || !reflect.DeepEqual(got.Body, step.body) {
			t.Errorf("got %+v, want %s %s %v", got, step.method, step.path, step.body)
		}
	}

	current, _ := s.CurrentURL(ctx)
	title, _ := s.Title(ctx)
	source, _ := s.PageSource(ctx)
	alert, _ := s.AlertText(ctx)
	rect, _ := s.WindowRect(ctx)
	active, _ := s.ActiveElement(ctx)
	if current != "http://example.test/home" || title != "Home" || source != "<html></html>" || alert != "Sure?" ||
		rect.Width != 800 || active.ID != "focus" {
		t.Fatalf("got %q %q %q %q %v %v", current, title, source, alert, rect, active)
	}
}

func TestCookiesAndLogs(t *testing.T) {
	r, s := session(t)
	ctx := context.Background()
	r.value("GET /session/abc/cookie", []any{map[string]any{"name": "a", "value": "1"}})
	r.value("GET /session/abc/cookie/a", map[string]any{"name": "a", "value": "1", "httpOnly": true})
	r.on("GET /session/abc/cookie/b", func(map[string]any) (int, any) {
		return http.StatusNotFound, map[string]any{"error": "no such cookie", "message": "no such cookie"}
	})
	r.value("POST /session/abc/se/log", []any{map[string]any{"level": "SEVERE", "message": "boom", "timestamp": 1}})

	cookies, _ := s.Cookies(ctx)
	cookie, _ := s.Cookie(ctx, "a")
	_, err := s.Cookie(ctx, "b")
	if len(cookies) != 1 || !cookie.HTTPOnly || !webdriver.IsCode(err, webdriver.CodeNoSuchCookie) {
		t.Fatalf("got %v %v %v", cookies, cookie, err)
	}

	if err := s.AddCookie(ctx, webdriver.Cookie{Name: "c", Value: "3", Expiry: 10}); err != nil {
		t.Fatal(err)
	}
	if body := r.last().Body; !reflect.DeepEqual(body, map[string]any{"cookie": map[string]any{"name": "c", "value": "3", "expiry": 10.0}}) {
		t.Fatalf("add %v", body)
	}
	_ = s.DeleteCookie(ctx, "c")
	if got := r.last(); got.Method != "DELETE" || got.Path != "/session/abc/cookie/c" {
		t.Fatalf("delete %+v", got)
	}

	entries, err := s.Log(ctx, "browser")
	if err != nil || len(entries) != 1 || entries[0].Message != "boom" || r.last().Body["type"] != "browser" {
		t.Fatalf("log %v %v", entries, err)
	}
}

func TestActionsRunTickByTick(t *testing.T) {
	r, s := session(t)

	err := webdriver.NewActions(s).
		MoveTo(webdriver.NewElement(s, "e1"), 0, 0).
		PointerDown(webdriver.LeftButton).
		MoveBy(10, -5).
		PointerUp(webdriver.LeftButton).
		SendKeys(webdriver.Shift + "ab" + webdriver.Null + "c").
		Perform(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	body := r.last().Body
	sources := body["actions"].([]any)
	pointer := sources[0].(map[string]any)["actions"].([]any)
	keyboard := sources[1].(map[string]any)["actions"].([]any)
	if len(pointer) != len(keyboard) {
		t.Fatalf("sources have %d and %d ticks", len(pointer), len(keyboard))
	}
	if move := pointer[0].(map[string]any); move["type"] != "pointerMove" || !reflect.DeepEqual(move["origin"], map[string]any{webdriver.ElementKey: "e1"}) {
		t.Fatalf("move %v", move)
	}
	if by := pointer[2].(map[string]any); by["origin"] != "pointer" || by["x"] != 10.0 || by["y"] != -5.0 {
		t.Fatalf("move by %v", by)
	}

	var keys []string
	for _, action := range keyboard {
		action := action.(map[string]any)
		if action["type"] != "pause" {
			keys = append(keys, action["type"].(string)+":"+action["value"].(string))
		}
	}
	want := []string{"keyDown:" + webdriver.Shift, "keyDown:a", "keyUp:a", "keyDown:b", "keyUp:b", "keyUp:" + webdriver.Shift, "keyDown:c", "keyUp:c"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys %q, want %q", keys, want)
	}
}

func TestKeyNames(t *testing.T) {
	for name, want := range map[string]string{"{enter}": webdriver.Enter, "ENTER": webdriver.Enter, "{shift}": webdriver.Shift, "{command}": webdriver.Meta, "{arrow_left}": "\ue012", "{f12}": "\ue03c"} {
		if got, ok := webdriver.Key(name); !ok || got != want {
			t.Errorf("Key(%q) = %q, %v", name, got, ok)
		}
	}
	if _, ok := webdriver.Key("{nope}"); ok {
		t.Error("Key found a key that doesn't exist")
	}
}

func TestStatus(t *testing.T) {
	r, server := newRemote(t)
	r.value("GET /status", map[string]any{"ready": true, "message": "ChromeDriver ready"})

	ready, err := (&webdriver.Client{URL: server.URL}).Status(context.Background())
	if err != nil || !ready {
		t.Fatalf("got %v %v", ready, err)
	}
}
