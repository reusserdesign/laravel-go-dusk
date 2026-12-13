package dusk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// Browser is one browser of a test, with Laravel Dusk's fluent API. Each
// method returns the browser for chaining, and a failed step or assertion
// saves a screenshot of every browser of the test and stops the test.
type Browser struct {
	// Driver is the browser's WebDriver session, for what the API has no
	// method for.
	Driver *webdriver.Session
	// Resolver finds the elements selectors name, scoped to the browser's
	// prefix.
	Resolver *ElementResolver
	// Page is the page the browser last arrived at with [Browser.On].
	Page Page
	// CurrentComponent is the component the browser is scoped to.
	CurrentComponent Component

	d     *Dusk
	t     testing.TB
	ctx   context.Context
	state *state
}

// state is what a browser and the scoped browsers made from it share.
type state struct {
	session             *webdriver.Session
	index               int
	fitOnFailure        bool
	madeSourceAssertion bool
}

func newBrowser(d *Dusk, session *webdriver.Session, index int) *Browser {
	return &Browser{
		Driver:   session,
		Resolver: NewElementResolver(session, "body", d.SelectorAttribute),
		d:        d,
		t:        d.t,
		ctx:      d.ctx,
		state:    &state{session: session, index: index, fitOnFailure: true},
	}
}

// scoped returns a browser on the same session whose selectors are scoped to
// prefix.
func (b *Browser) scoped(prefix string) *Browser {
	return &Browser{
		Driver:   b.Driver,
		Resolver: NewElementResolver(b.Driver, prefix, b.d.SelectorAttribute),
		d:        b.d,
		t:        b.t,
		ctx:      b.ctx,
		state:    b.state,
	}
}

// T returns the test the browser belongs to.
func (b *Browser) T() testing.TB {
	return b.t
}

// Context returns the context the browser's commands run with.
func (b *Browser) Context() context.Context {
	return b.ctx
}

// fail saves the failure screenshots and stops the test with message.
func (b *Browser) fail(format string, args ...any) {
	b.t.Helper()
	b.d.captureFailures()
	message := fmt.Sprintf(format, args...)
	if problems := b.d.server.problems(); len(problems) > 0 {
		message += "\n\nThe application failed:\n  " + strings.Join(problems, "\n  ")
	}
	b.t.Fatal(message)
}

// check fails the test when err isn't nil.
func (b *Browser) check(err error) {
	b.t.Helper()
	if err != nil {
		b.fail("dusk: %v", err)
	}
}

// find returns the element selector matches, failing the test if there is
// none.
func (b *Browser) find(selector string) *webdriver.Element {
	b.t.Helper()
	element, err := b.Resolver.FindOrFail(b.ctx, selector)
	if err != nil {
		b.fail("dusk: %v [%s]", err, b.Resolver.Format(selector))
	}

	return element
}

// resolved fails the test when a resolver couldn't find an element.
func (b *Browser) resolved(element *webdriver.Element, err error) *webdriver.Element {
	b.t.Helper()
	b.check(err)

	return element
}

func isURL(link string) bool {
	return strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://")
}

// Visit opens url, a path on the application or a full URL. A link to the
// application's APP_URL, such as one from Route, opens on the application
// the test serves.
func (b *Browser) Visit(url string) *Browser {
	b.t.Helper()
	b.check(b.Driver.Navigate(b.ctx, b.address(url)))

	return b
}

// address returns the URL the browser opens for link.
func (b *Browser) address(link string) string {
	if b.d.server != nil {
		link = b.d.server.local(link)
	}
	if isURL(link) {
		return link
	}

	return b.d.baseURL + "/" + strings.TrimLeft(link, "/")
}

// VisitPage opens page's URL and arrives at it with [Browser.On].
func (b *Browser) VisitPage(page Page) *Browser {
	b.t.Helper()

	return b.Visit(page.URL()).On(page)
}

// VisitRoute opens the URL of the named route with params, as the
// application the test serves generates it.
func (b *Browser) VisitRoute(name string, params ...any) *Browser {
	b.t.Helper()

	return b.Visit(b.route(name, params...))
}

func (b *Browser) route(name string, params ...any) string {
	b.t.Helper()
	if b.d.client == nil {
		b.fail("dusk: routes need the application the test serves: use dusk.Serve or dusk.App")
	}

	return b.d.client.Route(name, params...)
}

// Blank opens a blank page.
func (b *Browser) Blank() *Browser {
	b.t.Helper()
	b.check(b.Driver.Navigate(b.ctx, "about:blank"))

	return b
}

// On sets page as the browser's current page, so its element shortcuts
// work, and runs its Assert method.
func (b *Browser) On(page Page) *Browser {
	b.t.Helper()
	b.OnWithoutAssert(page)
	if assertion, ok := page.(PageAssertion); ok {
		assertion.Assert(b)
	}

	return b
}

// OnWithoutAssert sets page as the browser's current page without running
// its Assert method.
func (b *Browser) OnWithoutAssert(page Page) *Browser {
	b.Page = page
	elements := map[string]string{}
	if site, ok := page.(SiteElements); ok {
		maps.Copy(elements, site.SiteElements())
	}
	maps.Copy(elements, elementsOf(page))
	b.Resolver.Elements = elements

	return b
}

// Refresh reloads the page.
func (b *Browser) Refresh() *Browser {
	b.t.Helper()
	b.check(b.Driver.Refresh(b.ctx))

	return b
}

// Back goes back in the browser's history.
func (b *Browser) Back() *Browser {
	b.t.Helper()
	b.check(b.Driver.Back(b.ctx))

	return b
}

// Forward goes forward in the browser's history.
func (b *Browser) Forward() *Browser {
	b.t.Helper()
	b.check(b.Driver.Forward(b.ctx))

	return b
}

// Maximize maximizes the browser window.
func (b *Browser) Maximize() *Browser {
	b.t.Helper()
	b.check(b.Driver.Maximize(b.ctx))

	return b
}

// Resize resizes the browser window.
func (b *Browser) Resize(width, height int) *Browser {
	b.t.Helper()
	b.check(b.Driver.SetWindowSize(b.ctx, width, height))

	return b
}

// FitContent resizes the window to the size of the page's content.
func (b *Browser) FitContent() *Browser {
	b.t.Helper()
	b.check(b.fitContent())

	return b
}

func (b *Browser) fitContent() error {
	if err := b.Driver.SwitchToFrame(b.ctx, nil); err != nil {
		return err
	}
	html, err := b.Driver.FindElement(b.ctx, webdriver.ByTagName, "html")
	if err != nil {
		return err
	}
	rect, err := html.Rect(b.ctx)
	if err != nil {
		return err
	}
	if rect.Width > 0 && rect.Height > 0 {
		return b.Driver.SetWindowSize(b.ctx, int(rect.Width), int(rect.Height))
	}

	return nil
}

// DisableFitOnFailure keeps the window's size for the failure screenshots,
// instead of fitting it to the content first.
func (b *Browser) DisableFitOnFailure() *Browser {
	b.state.fitOnFailure = false

	return b
}

// EnableFitOnFailure fits the window to the content before the failure
// screenshots, as browsers do by default.
func (b *Browser) EnableFitOnFailure() *Browser {
	b.state.fitOnFailure = true

	return b
}

// Move moves the browser window.
func (b *Browser) Move(x, y int) *Browser {
	b.t.Helper()
	b.check(b.Driver.SetWindowPosition(b.ctx, x, y))

	return b
}

// ScrollIntoView scrolls the element into view.
func (b *Browser) ScrollIntoView(selector string) *Browser {
	b.t.Helper()
	_, err := b.Driver.ExecuteScript(b.ctx, "document.querySelector(arguments[0]).scrollIntoView();", b.Resolver.Format(selector))
	b.check(err)

	return b
}

// ScrollTo scrolls the page so the element is at its top.
func (b *Browser) ScrollTo(selector string) *Browser {
	b.t.Helper()
	_, err := b.Driver.ExecuteScript(b.ctx,
		"var el = document.querySelector(arguments[0]); window.scrollTo(0, el.getBoundingClientRect().top + window.pageYOffset);",
		b.Resolver.Format(selector))
	b.check(err)

	return b
}

// Screenshot saves a screenshot of the viewport as name.png in
// [Dusk.ScreenshotsDir]. name may contain directories.
func (b *Browser) Screenshot(name string) *Browser {
	b.t.Helper()
	b.check(b.screenshot(name))

	return b
}

func (b *Browser) screenshot(name string) error {
	png, err := b.Driver.Screenshot(b.ctx)
	if err != nil {
		return err
	}

	return write(filepath.Join(b.d.ScreenshotsDir, name+".png"), png)
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o644)
}

// ResponsiveScreenshots saves a screenshot at each of
// [Dusk.ResponsiveSizes], named name-xs and so on, or name/xs when name ends
// in a slash.
func (b *Browser) ResponsiveScreenshots(name string) *Browser {
	b.t.Helper()
	if !strings.HasSuffix(name, "/") {
		name += "-"
	}
	for _, device := range sortedSizes(b.d.ResponsiveSizes) {
		size := b.d.ResponsiveSizes[device]
		b.Resize(size.Width, size.Height).Screenshot(name + device)
	}

	return b
}

// sortedSizes returns the sizes' names from narrowest to widest.
func sortedSizes(sizes map[string]Size) []string {
	names := make([]string, 0, len(sizes))
	for name := range sizes {
		names = append(names, name)
	}
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && less(sizes, names[j], names[j-1]); j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}

	return names
}

func less(sizes map[string]Size, a, b string) bool {
	if sizes[a].Width != sizes[b].Width {
		return sizes[a].Width < sizes[b].Width
	}

	return a < b
}

// ScreenshotElement saves a screenshot of the element as name.png.
func (b *Browser) ScreenshotElement(selector, name string) *Browser {
	b.t.Helper()
	b.ScrollIntoView(selector)
	element, err := b.Driver.FindElement(b.ctx, webdriver.ByCSSSelector, b.Resolver.Format(selector))
	b.check(err)
	png, err := element.Screenshot(b.ctx)
	b.check(err)
	b.check(write(filepath.Join(b.d.ScreenshotsDir, name+".png"), png))

	return b
}

var errNoConsole = errors.New("dusk: the browser doesn't keep its console")

// StoreConsoleLog saves the browser's console as JSON in name.log in
// [Dusk.ConsoleDir], when it logged anything that isn't ignored.
func (b *Browser) StoreConsoleLog(name string) *Browser {
	b.t.Helper()
	if err := b.storeConsoleLog(name); err != nil && !errors.Is(err, errNoConsole) {
		b.check(err)
	}

	return b
}

func (b *Browser) storeConsoleLog(name string) error {
	if browser := b.Driver.BrowserName(); browser != "chrome" && browser != "" {
		return errNoConsole
	}
	entries, err := b.Driver.Log(b.ctx, "browser")
	if err != nil {
		return err
	}
	kept := make([]webdriver.LogEntry, 0, len(entries))
	for _, entry := range entries {
		if !containsAny(entry.Message, b.d.IgnoreConsoleMessages) {
			kept = append(kept, entry)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	data, err := json.MarshalIndent(kept, "", "    ")
	if err != nil {
		return err
	}

	return write(filepath.Join(b.d.ConsoleDir, name+".log"), data)
}

func containsAny(s string, needles []string) bool {
	for _, needle := range needles {
		if needle != "" && strings.Contains(s, needle) {
			return true
		}
	}

	return false
}

// StoreSource saves the page's source as name.txt in [Dusk.SourceDir].
func (b *Browser) StoreSource(name string) *Browser {
	b.t.Helper()
	b.check(b.storeSource(name))

	return b
}

func (b *Browser) storeSource(name string) error {
	source, err := b.Driver.PageSource(b.ctx)
	if err != nil || source == "" {
		return err
	}

	return write(filepath.Join(b.d.SourceDir, name+".txt"), []byte(source))
}

// WithinFrame runs callback inside the iframe selector finds, then returns
// to the page.
func (b *Browser) WithinFrame(selector string, callback func(b *Browser)) *Browser {
	b.t.Helper()
	b.check(b.Driver.SwitchToFrame(b.ctx, b.find(selector)))
	callback(b)
	b.check(b.Driver.SwitchToFrame(b.ctx, nil))

	return b
}

// Within runs callback with a browser whose selectors are scoped to
// selector.
func (b *Browser) Within(selector string, callback func(b *Browser)) *Browser {
	b.t.Helper()

	return b.With(selector, callback)
}

// With runs callback with a browser whose selectors are scoped to selector.
func (b *Browser) With(selector string, callback func(b *Browser)) *Browser {
	b.t.Helper()
	scoped := b.scoped(b.Resolver.Format(selector))
	if b.Page != nil {
		scoped.OnWithoutAssert(b.Page)
	}
	callback(scoped)

	return b
}

// WithinComponent runs callback with a browser scoped to component, after
// running its Assert method.
func (b *Browser) WithinComponent(component Component, callback func(b *Browser)) *Browser {
	b.t.Helper()
	callback(b.Component(component))

	return b
}

// Elsewhere runs callback with a browser scoped to selector from the top of
// the page, outside the current scope.
func (b *Browser) Elsewhere(selector string, callback func(b *Browser)) *Browser {
	b.t.Helper()
	scoped := b.scoped("body " + selector)
	if b.Page != nil {
		scoped.OnWithoutAssert(b.Page)
	}
	callback(scoped)

	return b
}

// ElsewhereWhenAvailable waits for selector outside the current scope, then
// runs callback scoped to it.
func (b *Browser) ElsewhereWhenAvailable(selector string, callback func(b *Browser), seconds ...int) *Browser {
	b.t.Helper()

	return b.Elsewhere("", func(top *Browser) {
		top.WhenAvailable(selector, callback, seconds...)
	})
}

// Component returns a browser scoped to component, after running its Assert
// method. Its selectors may use the component's element shortcuts.
func (b *Browser) Component(component Component) *Browser {
	b.t.Helper()
	// As in Laravel Dusk, the component's Assert runs in the parent's scope,
	// and the scope narrows to the component after it.
	scoped := b.scoped(b.Resolver.Prefix)
	if b.Page != nil {
		scoped.OnWithoutAssert(b.Page)
	}
	scoped.onComponent(component, b.Resolver)

	return scoped
}

func (b *Browser) onComponent(component Component, parent *ElementResolver) {
	b.t.Helper()
	b.CurrentComponent = component
	elements := maps.Clone(parent.Elements)
	if elements == nil {
		elements = map[string]string{}
	}
	maps.Copy(elements, elementsOf(component))
	b.Resolver.Elements = elements

	if assertion, ok := component.(PageAssertion); ok {
		assertion.Assert(b)
	}

	b.Resolver.Prefix = b.Resolver.Format(component.Selector())
}

// Pause waits for milliseconds.
func (b *Browser) Pause(milliseconds int) *Browser {
	time.Sleep(time.Duration(milliseconds) * time.Millisecond)

	return b
}

// PauseIf waits for milliseconds when condition is true.
func (b *Browser) PauseIf(condition bool, milliseconds int) *Browser {
	if condition {
		return b.Pause(milliseconds)
	}

	return b
}

// PauseUnless waits for milliseconds unless condition is true.
func (b *Browser) PauseUnless(condition bool, milliseconds int) *Browser {
	if !condition {
		return b.Pause(milliseconds)
	}

	return b
}

// Quit closes the browser.
func (b *Browser) Quit() {
	_ = b.Driver.Quit(b.ctx)
}

// Tap calls callback with the browser and returns the browser, to run a
// page's or component's action in a chain.
func (b *Browser) Tap(callback func(b *Browser)) *Browser {
	b.t.Helper()
	callback(b)

	return b
}

// Dump logs the page's source to the test's output.
func (b *Browser) Dump() *Browser {
	b.t.Helper()
	source, err := b.Driver.PageSource(b.ctx)
	b.check(err)
	b.t.Log(source)

	return b
}

// currentURL returns the page's URL, parsed.
func (b *Browser) currentURL() *url.URL {
	b.t.Helper()
	current, err := b.Driver.CurrentURL(b.ctx)
	b.check(err)
	parsed, err := url.Parse(current)
	b.check(err)

	return parsed
}

// script runs script and returns its result, failing the test on an error.
func (b *Browser) script(script string, args ...any) any {
	b.t.Helper()
	result, err := b.Driver.ExecuteScript(b.ctx, script, args...)
	b.check(err)

	return result
}

func quote(value any) string {
	encoded, _ := json.Marshal(value)

	return string(encoded)
}

func itoa(i int) string {
	return strconv.Itoa(i)
}
