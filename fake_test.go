package dusk_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// element is an element of the fake driver's page.
type element struct {
	id         string
	tag        string
	text       string
	attributes map[string]string
	hidden     bool
	disabled   bool
	selected   bool
	children   map[string][]*element
	// intercepted makes a click fail as if another element covered it.
	intercepted bool

	clicks int
	value  string
}

// driver is a fake ChromeDriver whose page is a set of elements, found by
// the exact selectors the test gives them.
type driver struct {
	t *testing.T

	mu         sync.Mutex
	elements   map[string][]*element
	byID       map[string]*element
	url        string
	title      string
	source     string
	cookies    map[string]webdriver.Cookie
	scripts    []string
	script     func(script string, args []any) any
	log        []webdriver.LogEntry
	actions    []any
	alert      string
	alertText  string
	quits      int
	navigation []string
	next       int
}

func newDriver(t *testing.T) (*driver, *httptest.Server) {
	d := &driver{t: t, elements: map[string][]*element{}, byID: map[string]*element{}, cookies: map[string]webdriver.Cookie{}}
	server := httptest.NewServer(http.HandlerFunc(d.serve))
	t.Cleanup(server.Close)

	return d, server
}

// add puts an element on the page, found by each of selectors.
func (d *driver) add(e *element, selectors ...string) *element {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.register(e)
	for _, selector := range selectors {
		d.elements[selector] = append(d.elements[selector], e)
	}

	return e
}

func (d *driver) register(e *element) {
	d.next++
	e.id = "e" + strconv.Itoa(d.next)
	if e.attributes == nil {
		e.attributes = map[string]string{}
	}
	d.byID[e.id] = e
	for _, children := range e.children {
		for _, child := range children {
			if child.id == "" {
				d.register(child)
			}
		}
	}
}

func ref(e *element) map[string]string {
	return map[string]string{webdriver.ElementKey: e.id}
}

func (d *driver) serve(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	data, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(data, &body)

	d.mu.Lock()
	status, value := d.handle(r.Method, strings.TrimPrefix(r.URL.Path, "/session"), body)
	d.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"value": value})
}

func failure(code string) (int, any) {
	return http.StatusNotFound, map[string]any{"error": code, "message": code}
}

func (d *driver) handle(method, path string, body map[string]any) (int, any) {
	if method == "POST" && path == "" {
		return 200, map[string]any{"sessionId": "s1", "capabilities": map[string]any{"browserName": "chrome"}}
	}
	path = strings.TrimPrefix(path, "/s1")
	route := method + " " + path

	switch {
	case route == "DELETE ":
		d.quits++
		return 200, nil
	case route == "POST /url":
		d.url = body["url"].(string)
		d.navigation = append(d.navigation, d.url)
		return 200, nil
	case route == "GET /url":
		return 200, d.url
	case route == "GET /title":
		return 200, d.title
	case route == "GET /source":
		return 200, d.source
	case route == "POST /refresh", route == "POST /back", route == "POST /forward":
		d.navigation = append(d.navigation, path)
		return 200, nil
	case route == "POST /window/rect", route == "POST /window/maximize", route == "POST /frame", route == "POST /timeouts":
		return 200, nil
	case route == "GET /screenshot":
		return 200, base64.StdEncoding.EncodeToString([]byte("png"))
	case route == "POST /se/log":
		log := d.log
		d.log = nil
		return 200, log
	case route == "POST /actions":
		d.actions = append(d.actions, body["actions"])
		return 200, nil
	case route == "POST /execute/sync" && strings.Contains(body["script"].(string), "var bools = "):
		args := body["args"].([]any)
		e := d.byID[args[0].(map[string]any)[webdriver.ElementKey].(string)]
		name := args[1].(string)
		if name == "value" && e.value != "" {
			return 200, e.value
		}
		if value, ok := e.attributes[name]; ok {
			return 200, value
		}
		return 200, nil
	case route == "POST /execute/sync", route == "POST /execute/async":
		script := body["script"].(string)
		d.scripts = append(d.scripts, script)
		if d.script != nil {
			return 200, d.script(script, body["args"].([]any))
		}
		return 200, nil
	case route == "GET /alert/text":
		if d.alert == "" {
			return failure(webdriver.CodeNoSuchAlert)
		}
		return 200, d.alert
	case route == "POST /alert/accept", route == "POST /alert/dismiss":
		d.alert = ""
		return 200, nil
	case route == "POST /alert/text":
		d.alertText = body["text"].(string)
		return 200, nil
	case route == "GET /cookie":
		var all []webdriver.Cookie
		for _, c := range d.cookies {
			all = append(all, c)
		}
		return 200, all
	case strings.HasPrefix(route, "GET /cookie/"):
		c, ok := d.cookies[strings.TrimPrefix(path, "/cookie/")]
		if !ok {
			return failure(webdriver.CodeNoSuchCookie)
		}
		return 200, c
	case route == "POST /cookie":
		encoded, _ := json.Marshal(body["cookie"])
		var c webdriver.Cookie
		_ = json.Unmarshal(encoded, &c)
		d.cookies[c.Name] = c
		return 200, nil
	case strings.HasPrefix(route, "DELETE /cookie/"):
		delete(d.cookies, strings.TrimPrefix(path, "/cookie/"))
		return 200, nil
	case route == "POST /element":
		found := d.elements[body["value"].(string)]
		if len(found) == 0 {
			return failure(webdriver.CodeNoSuchElement)
		}
		return 200, ref(found[0])
	case route == "POST /elements":
		refs := []any{}
		for _, e := range d.elements[body["value"].(string)] {
			refs = append(refs, ref(e))
		}
		return 200, refs
	case route == "GET /element/active":
		for _, e := range d.byID {
			if e.attributes["autofocus"] == "true" {
				return 200, ref(e)
			}
		}
		return failure(webdriver.CodeNoSuchElement)
	case strings.HasPrefix(path, "/element/"):
		rest := strings.TrimPrefix(path, "/element/")
		id, command, _ := strings.Cut(rest, "/")
		e, ok := d.byID[id]
		if !ok {
			return failure(webdriver.CodeStaleElement)
		}
		return d.elementCommand(method, command, e, body)
	}

	d.t.Errorf("the fake driver got an unexpected command: %s", route)

	return http.StatusNotFound, map[string]any{"error": "unknown command", "message": route}
}

func (d *driver) elementCommand(method, command string, e *element, body map[string]any) (int, any) {
	switch {
	case command == "elements":
		refs := []any{}
		for _, child := range e.children[body["value"].(string)] {
			refs = append(refs, ref(child))
		}
		return 200, refs
	case command == "text":
		return 200, e.text
	case command == "name":
		return 200, e.tag
	case command == "displayed":
		return 200, !e.hidden
	case command == "enabled":
		return 200, !e.disabled
	case command == "selected":
		return 200, e.selected
	case command == "rect":
		return 200, map[string]any{"x": 0, "y": 0, "width": 800, "height": 1200}
	case command == "screenshot":
		return 200, base64.StdEncoding.EncodeToString([]byte("element png"))
	case method == "POST" && command == "click":
		if e.intercepted {
			return http.StatusBadRequest, map[string]any{"error": webdriver.CodeElementClickIntercepted, "message": "element click intercepted"}
		}
		e.clicks++
		if e.attributes["type"] == "checkbox" || e.tag == "option" {
			e.selected = !e.selected
		}
		return 200, nil
	case method == "POST" && command == "clear":
		e.value = ""
		return 200, nil
	case method == "POST" && command == "value":
		e.value += body["text"].(string)
		return 200, nil
	}

	return failure("unknown command")
}
