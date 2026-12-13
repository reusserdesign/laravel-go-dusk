// Package webdriver is a small client for the W3C WebDriver protocol, as
// ChromeDriver speaks it. Dusk drives the browser through it, and a test can
// reach for it directly through [Session] when the fluent browser API has no
// method for what it needs, as Laravel Dusk's $browser->driver does.
//
//	session, err := webdriver.NewSession(ctx, "http://localhost:9515", webdriver.Capabilities{
//		"browserName": "chrome",
//	})
//	defer session.Quit(ctx)
//	err = session.Navigate(ctx, "https://laravel.com")
package webdriver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ElementKey is the key of a web element reference in the W3C protocol.
const ElementKey = "element-6066-11e4-a52e-4f735466cecf"

// Locator strategies for [Session.FindElement].
const (
	ByCSSSelector    = "css selector"
	ByXPath          = "xpath"
	ByLinkText       = "link text"
	ByPartialLinkTxt = "partial link text"
	ByTagName        = "tag name"
)

// Capabilities are the capabilities a new session asks for, such as
// browserName and goog:chromeOptions.
type Capabilities map[string]any

// Error is an error the remote end returned, with its W3C error code, such as
// "no such element".
type Error struct {
	// Code is the W3C error code, such as "no such element" or "timeout".
	Code string
	// Message is the remote end's description of the error.
	Message string
	// Status is the HTTP status of the response.
	Status int
}

func (e *Error) Error() string {
	if e.Message == "" {
		return e.Code
	}

	return e.Code + ": " + firstLine(e.Message)
}

// W3C error codes Dusk checks for.
const (
	CodeNoSuchElement           = "no such element"
	CodeNoSuchAlert             = "no such alert"
	CodeNoSuchCookie            = "no such cookie"
	CodeStaleElement            = "stale element reference"
	CodeElementClickIntercepted = "element click intercepted"
	CodeScriptTimeout           = "script timeout"
	CodeTimeout                 = "timeout"
	CodeSessionNotCreated       = "session not created"
	CodeUnexpectedAlertOpen     = "unexpected alert open"
	CodeJavascriptError         = "javascript error"
)

// IsCode reports whether err is an [*Error] with the given W3C code.
func IsCode(err error, code string) bool {
	var e *Error

	return errors.As(err, &e) && e.Code == code
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")

	return line
}

// Client sends commands to a WebDriver remote end, such as ChromeDriver.
type Client struct {
	// URL is the remote end's base URL, such as http://localhost:9515.
	URL string
	// HTTP sends the requests. Nil means a client whose requests time out
	// after five minutes.
	HTTP *http.Client
}

var defaultHTTP = &http.Client{Timeout: 5 * time.Minute}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}

	return defaultHTTP
}

// Do sends a command and decodes the response's value into out, unless out is
// nil. A body of nil sends no body for GET and DELETE, and {} otherwise, as
// ChromeDriver wants a JSON object on every POST.
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if method == http.MethodPost {
		if body == nil {
			body = struct{}{}
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+path, reader)
	if err != nil {
		return err
	}
	if reader != nil {
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	request.Header.Set("Accept", "application/json")

	response, err := c.http().Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	var envelope struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		if response.StatusCode >= 400 {
			return &Error{Code: "unknown error", Message: strings.TrimSpace(string(data)), Status: response.StatusCode}
		}

		return fmt.Errorf("webdriver: %s %s returned a response that isn't JSON: %w", method, path, err)
	}

	if response.StatusCode >= 400 {
		var failure struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.Unmarshal(envelope.Value, &failure) == nil && failure.Error != "" {
			return &Error{Code: failure.Error, Message: failure.Message, Status: response.StatusCode}
		}

		return &Error{Code: "unknown error", Message: strings.TrimSpace(string(data)), Status: response.StatusCode}
	}

	if out == nil || len(envelope.Value) == 0 {
		return nil
	}

	return json.Unmarshal(envelope.Value, out)
}

// Status reports whether the remote end is ready to create sessions.
func (c *Client) Status(ctx context.Context) (bool, error) {
	var status struct {
		Ready bool `json:"ready"`
	}
	if err := c.Do(ctx, http.MethodGet, "/status", nil, &status); err != nil {
		return false, err
	}

	return status.Ready, nil
}

// Session is a browser session on a remote end.
type Session struct {
	// ID is the session's ID.
	ID string
	// Capabilities are the capabilities the remote end matched.
	Capabilities map[string]any

	client *Client
}

// NewSession starts a browser session on the remote end at driverURL with
// capabilities as its alwaysMatch capabilities.
func NewSession(ctx context.Context, driverURL string, capabilities Capabilities) (*Session, error) {
	return (&Client{URL: driverURL}).NewSession(ctx, capabilities)
}

// NewSession starts a browser session with capabilities as its alwaysMatch
// capabilities.
func (c *Client) NewSession(ctx context.Context, capabilities Capabilities) (*Session, error) {
	if capabilities == nil {
		capabilities = Capabilities{}
	}
	var created struct {
		SessionID    string         `json:"sessionId"`
		Capabilities map[string]any `json:"capabilities"`
	}
	body := map[string]any{"capabilities": map[string]any{"alwaysMatch": capabilities}}
	if err := c.Do(ctx, http.MethodPost, "/session", body, &created); err != nil {
		return nil, err
	}
	if created.SessionID == "" {
		return nil, errors.New("webdriver: the remote end created a session without an ID")
	}

	return &Session{ID: created.SessionID, Capabilities: created.Capabilities, client: c}, nil
}

// Attach returns the session with id on the remote end at driverURL, such as
// one another process created.
func Attach(driverURL, id string) *Session {
	return &Session{ID: id, client: &Client{URL: driverURL}}
}

// Client returns the client the session sends its commands with.
func (s *Session) Client() *Client {
	return s.client
}

// Do sends a command to the session: path is relative to /session/{id}, such
// as /url.
func (s *Session) Do(ctx context.Context, method, path string, body, out any) error {
	return s.client.Do(ctx, method, "/session/"+url.PathEscape(s.ID)+path, body, out)
}

// BrowserName returns the browserName capability, such as chrome.
func (s *Session) BrowserName() string {
	name, _ := s.Capabilities["browserName"].(string)

	return name
}

// Quit ends the session and closes its browser.
func (s *Session) Quit(ctx context.Context) error {
	return s.client.Do(ctx, http.MethodDelete, "/session/"+url.PathEscape(s.ID), nil, nil)
}

// Navigate opens url in the current browsing context.
func (s *Session) Navigate(ctx context.Context, url string) error {
	return s.Do(ctx, http.MethodPost, "/url", map[string]string{"url": url}, nil)
}

// CurrentURL returns the URL of the current page.
func (s *Session) CurrentURL(ctx context.Context) (string, error) {
	var current string
	err := s.Do(ctx, http.MethodGet, "/url", nil, &current)

	return current, err
}

// Back goes back in the browser's history.
func (s *Session) Back(ctx context.Context) error {
	return s.Do(ctx, http.MethodPost, "/back", nil, nil)
}

// Forward goes forward in the browser's history.
func (s *Session) Forward(ctx context.Context) error {
	return s.Do(ctx, http.MethodPost, "/forward", nil, nil)
}

// Refresh reloads the current page.
func (s *Session) Refresh(ctx context.Context) error {
	return s.Do(ctx, http.MethodPost, "/refresh", nil, nil)
}

// Title returns the current page's title.
func (s *Session) Title(ctx context.Context) (string, error) {
	var title string
	err := s.Do(ctx, http.MethodGet, "/title", nil, &title)

	return title, err
}

// PageSource returns the current page's serialized DOM.
func (s *Session) PageSource(ctx context.Context) (string, error) {
	var source string
	err := s.Do(ctx, http.MethodGet, "/source", nil, &source)

	return source, err
}

// Rect is a window's or an element's position and size.
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// WindowRect returns the browser window's position and size.
func (s *Session) WindowRect(ctx context.Context) (Rect, error) {
	var rect Rect
	err := s.Do(ctx, http.MethodGet, "/window/rect", nil, &rect)

	return rect, err
}

// SetWindowSize resizes the browser window.
func (s *Session) SetWindowSize(ctx context.Context, width, height int) error {
	return s.Do(ctx, http.MethodPost, "/window/rect", map[string]int{"width": width, "height": height}, nil)
}

// SetWindowPosition moves the browser window.
func (s *Session) SetWindowPosition(ctx context.Context, x, y int) error {
	return s.Do(ctx, http.MethodPost, "/window/rect", map[string]int{"x": x, "y": y}, nil)
}

// Maximize maximizes the browser window.
func (s *Session) Maximize(ctx context.Context) error {
	return s.Do(ctx, http.MethodPost, "/window/maximize", nil, nil)
}

// FindElement returns the first element matching value with the locator
// strategy using, such as [ByCSSSelector].
func (s *Session) FindElement(ctx context.Context, using, value string) (*Element, error) {
	return s.findElement(ctx, "", using, value)
}

// FindElements returns every element matching value with the locator
// strategy using.
func (s *Session) FindElements(ctx context.Context, using, value string) ([]*Element, error) {
	return s.findElements(ctx, "", using, value)
}

func (s *Session) findElement(ctx context.Context, from, using, value string) (*Element, error) {
	var ref map[string]string
	if err := s.Do(ctx, http.MethodPost, from+"/element", locator(using, value), &ref); err != nil {
		return nil, err
	}

	return s.element(ref)
}

func (s *Session) findElements(ctx context.Context, from, using, value string) ([]*Element, error) {
	var refs []map[string]string
	if err := s.Do(ctx, http.MethodPost, from+"/elements", locator(using, value), &refs); err != nil {
		return nil, err
	}
	elements := make([]*Element, 0, len(refs))
	for _, ref := range refs {
		element, err := s.element(ref)
		if err != nil {
			return nil, err
		}
		elements = append(elements, element)
	}

	return elements, nil
}

func locator(using, value string) map[string]string {
	return map[string]string{"using": using, "value": value}
}

func (s *Session) element(ref map[string]string) (*Element, error) {
	id, ok := ref[ElementKey]
	if !ok {
		return nil, errors.New("webdriver: the remote end returned an element without a reference")
	}

	return &Element{ID: id, session: s}, nil
}

// ActiveElement returns the element that has focus.
func (s *Session) ActiveElement(ctx context.Context) (*Element, error) {
	var ref map[string]string
	if err := s.Do(ctx, http.MethodGet, "/element/active", nil, &ref); err != nil {
		return nil, err
	}

	return s.element(ref)
}

// ExecuteScript runs script synchronously in the page with args, which may
// include elements, and returns its result. Elements in the result come back
// as [*Element].
func (s *Session) ExecuteScript(ctx context.Context, script string, args ...any) (any, error) {
	return s.execute(ctx, "/execute/sync", script, args)
}

// ExecuteAsyncScript runs script asynchronously: it finishes when it calls
// the callback the remote end passes as its last argument.
func (s *Session) ExecuteAsyncScript(ctx context.Context, script string, args ...any) (any, error) {
	return s.execute(ctx, "/execute/async", script, args)
}

func (s *Session) execute(ctx context.Context, endpoint, script string, args []any) (any, error) {
	if args == nil {
		args = []any{}
	}
	var result any
	if err := s.Do(ctx, http.MethodPost, endpoint, map[string]any{"script": script, "args": args}, &result); err != nil {
		return nil, err
	}

	return s.revive(result), nil
}

// revive turns element references in a script's result into elements.
func (s *Session) revive(value any) any {
	switch v := value.(type) {
	case map[string]any:
		if id, ok := v[ElementKey].(string); ok && len(v) == 1 {
			return &Element{ID: id, session: s}
		}
		for key, item := range v {
			v[key] = s.revive(item)
		}
	case []any:
		for i, item := range v {
			v[i] = s.revive(item)
		}
	}

	return value
}

// Timeouts are a session's timeouts. A zero field leaves that timeout as it
// is.
type Timeouts struct {
	Script   time.Duration
	PageLoad time.Duration
	Implicit time.Duration
}

// SetTimeouts sets the session's timeouts.
func (s *Session) SetTimeouts(ctx context.Context, timeouts Timeouts) error {
	body := map[string]int64{}
	if timeouts.Script > 0 {
		body["script"] = timeouts.Script.Milliseconds()
	}
	if timeouts.PageLoad > 0 {
		body["pageLoad"] = timeouts.PageLoad.Milliseconds()
	}
	if timeouts.Implicit > 0 {
		body["implicit"] = timeouts.Implicit.Milliseconds()
	}

	return s.Do(ctx, http.MethodPost, "/timeouts", body, nil)
}

// SwitchToFrame makes frame the current browsing context, or the top-level
// page when frame is nil.
func (s *Session) SwitchToFrame(ctx context.Context, frame *Element) error {
	var id any
	if frame != nil {
		id = frame.Reference()
	}

	return s.Do(ctx, http.MethodPost, "/frame", map[string]any{"id": id}, nil)
}

// SwitchToParentFrame makes the current frame's parent the current browsing
// context.
func (s *Session) SwitchToParentFrame(ctx context.Context) error {
	return s.Do(ctx, http.MethodPost, "/frame/parent", nil, nil)
}

// AcceptAlert accepts the open JavaScript dialog.
func (s *Session) AcceptAlert(ctx context.Context) error {
	return s.Do(ctx, http.MethodPost, "/alert/accept", nil, nil)
}

// DismissAlert dismisses the open JavaScript dialog.
func (s *Session) DismissAlert(ctx context.Context) error {
	return s.Do(ctx, http.MethodPost, "/alert/dismiss", nil, nil)
}

// AlertText returns the open JavaScript dialog's message.
func (s *Session) AlertText(ctx context.Context) (string, error) {
	var text string
	err := s.Do(ctx, http.MethodGet, "/alert/text", nil, &text)

	return text, err
}

// SendAlertText types text into the open prompt dialog.
func (s *Session) SendAlertText(ctx context.Context, text string) error {
	return s.Do(ctx, http.MethodPost, "/alert/text", map[string]string{"text": text}, nil)
}

// Cookie is a browser cookie.
type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Path     string `json:"path,omitempty"`
	Domain   string `json:"domain,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
	// Expiry is the cookie's expiry in seconds since the Unix epoch, or 0
	// for a session cookie.
	Expiry   int64  `json:"expiry,omitempty"`
	SameSite string `json:"sameSite,omitempty"`
}

// Cookies returns the current page's cookies.
func (s *Session) Cookies(ctx context.Context) ([]Cookie, error) {
	var cookies []Cookie
	err := s.Do(ctx, http.MethodGet, "/cookie", nil, &cookies)

	return cookies, err
}

// Cookie returns the cookie called name. Its error matches
// [CodeNoSuchCookie] when there is none.
func (s *Session) Cookie(ctx context.Context, name string) (Cookie, error) {
	var cookie Cookie
	err := s.Do(ctx, http.MethodGet, "/cookie/"+url.PathEscape(name), nil, &cookie)

	return cookie, err
}

// AddCookie sets a cookie on the current page's domain.
func (s *Session) AddCookie(ctx context.Context, cookie Cookie) error {
	return s.Do(ctx, http.MethodPost, "/cookie", map[string]any{"cookie": cookie}, nil)
}

// DeleteCookie deletes the cookie called name.
func (s *Session) DeleteCookie(ctx context.Context, name string) error {
	return s.Do(ctx, http.MethodDelete, "/cookie/"+url.PathEscape(name), nil, nil)
}

// DeleteAllCookies deletes every cookie of the current page.
func (s *Session) DeleteAllCookies(ctx context.Context) error {
	return s.Do(ctx, http.MethodDelete, "/cookie", nil, nil)
}

// Screenshot returns a PNG of the viewport.
func (s *Session) Screenshot(ctx context.Context) ([]byte, error) {
	return screenshot(ctx, s, "/screenshot")
}

func screenshot(ctx context.Context, s *Session, path string) ([]byte, error) {
	var encoded string
	if err := s.Do(ctx, http.MethodGet, path, nil, &encoded); err != nil {
		return nil, err
	}

	return base64.StdEncoding.DecodeString(encoded)
}

// LogEntry is an entry of a browser log.
type LogEntry struct {
	Level     string `json:"level"`
	Message   string `json:"message"`
	Source    string `json:"source,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

// Log returns and clears the entries of the log of type kind, such as
// browser for the console. ChromeDriver keeps the console only when the
// session asked for it with goog:loggingPrefs.
func (s *Session) Log(ctx context.Context, kind string) ([]LogEntry, error) {
	var entries []LogEntry
	err := s.Do(ctx, http.MethodPost, "/se/log", map[string]string{"type": kind}, &entries)

	return entries, err
}
