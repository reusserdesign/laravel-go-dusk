// Package dusk is browser testing for Laravel for Go applications, after
// Laravel Dusk. It drives real Chrome through ChromeDriver with Dusk's fluent
// API: visit pages, type, press, click, wait for elements, and assert what the
// page shows, with pages, components, several browsers at once, and a
// screenshot and console log of every failure.
//
//	func TestLogin(t *testing.T) {
//		d := dusk.New(t, dusk.Serve(func(appURL laraveltest.Option) *laraveltest.Client {
//			return tests.New(t, appURL)
//		}))
//		user := d.Client().Create(factories.User())
//
//		d.Browse(func(b *dusk.Browser) {
//			b.Visit("/login").
//				Type("email", user.Email).
//				Type("password", "password").
//				Press("Log in").
//				AssertPathIs("/dashboard")
//		})
//	}
//
// [Serve] runs the test's own application on a port, so the browser and the
// test share its database transaction, clock, and fakes. Without Chrome or
// ChromeDriver, [New] skips the test, unless DUSK_REQUIRE_BROWSER is set.
package dusk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// Size is a window size for [Dusk.ResponsiveSizes].
type Size struct {
	Width, Height int
}

// Dusk opens browsers for one test and cleans up after it: when the test
// fails, it saves a screenshot of every browser, and after the test it saves
// their console logs and closes them. Create one with [New].
//
// Its exported fields are Laravel Dusk's Browser statics. Change them before
// opening the first browser.
type Dusk struct {
	// WaitSeconds is how long the wait methods wait by default: 5 seconds.
	WaitSeconds int
	// PauseBeforeWaiting makes each wait pause for its interval before the
	// first check. It is on by default.
	PauseBeforeWaiting bool
	// ScreenshotsDir is where screenshots go: tests/browser/screenshots
	// beneath the module root.
	ScreenshotsDir string
	// ConsoleDir is where console logs go: tests/browser/console.
	ConsoleDir string
	// SourceDir is where page sources go: tests/browser/source.
	SourceDir string
	// ResponsiveSizes are the window sizes [Browser.ResponsiveScreenshots]
	// takes a screenshot at, by name.
	ResponsiveSizes map[string]Size
	// IgnoreConsoleMessages are the console messages left out of the logs
	// that [Browser.StoreConsoleLog] saves, by any part of their text.
	IgnoreConsoleMessages []string
	// SelectorAttribute is the attribute an @name selector matches: dusk,
	// so @submit matches [dusk="submit"].
	SelectorAttribute string
	// User returns the user [Browser.Login] logs in.
	User func() any

	t            testing.TB
	ctx          context.Context
	baseURL      string
	build        func()
	server       *server
	client       *laraveltest.Client
	driverURL    string
	capabilities webdriver.Capabilities

	mu       sync.Mutex
	browsers []*Browser
	captured bool
}

// Option configures [New].
type Option func(d *Dusk)

// Serve builds the test's application with build and serves it on a port,
// so the browser and the test share its database, clock, and fakes. build
// receives an option that sets APP_URL to the port's address, so the links
// and redirects the application makes lead back to it; pass it last to
// laraveltest.New:
//
//	dusk.Serve(func(appURL laraveltest.Option) *laraveltest.Client {
//		return laraveltest.New(t, bootstrap.Options(), laraveltest.RefreshDatabase, appURL)
//	})
func Serve(build func(appURL laraveltest.Option) *laraveltest.Client) Option {
	return func(d *Dusk) {
		d.build = func() {
			listener := listen(d.t)
			client := build(laraveltest.Env(map[string]string{"APP_URL": "http://" + listener.Addr().String()}))
			d.client = client
			d.server = serve(d.t, listener, client)
			d.baseURL = d.server.url
		}
	}
}

// App serves a test's existing application on a port. Its redirects to
// APP_URL come back to the port, and so do the links [Browser.Visit] opens,
// but links in its pages still lead to APP_URL: prefer [Serve], which sets
// APP_URL to the port.
func App(client *laraveltest.Client) Option {
	return func(d *Dusk) {
		d.build = func() {
			d.client = client
			d.server = serve(d.t, listen(d.t), client)
			d.baseURL = d.server.url
		}
	}
}

// URL tests the application already running at url, such as a server you
// started yourself, instead of one the test serves.
func URL(url string) Option {
	return func(d *Dusk) {
		d.baseURL = strings.TrimRight(url, "/")
	}
}

// Driver uses the WebDriver server at url, such as Selenium or a ChromeDriver
// you started yourself, instead of starting ChromeDriver.
func Driver(url string) Option {
	return func(d *Dusk) {
		d.driverURL = url
	}
}

// Capabilities replaces the capabilities each browser session asks for,
// which by default are Chrome's with the arguments of [ChromeArguments].
func Capabilities(capabilities webdriver.Capabilities) Option {
	return func(d *Dusk) {
		d.capabilities = capabilities
	}
}

// New returns the browsers of test t. It starts ChromeDriver for the test,
// unless DUSK_DRIVER_URL names a WebDriver server or [Driver] does, and
// skips t when ChromeDriver can't be found, unless DUSK_REQUIRE_BROWSER is
// set. Without [Serve], [App], or [URL], the browsers visit DUSK_APP_URL or
// APP_URL.
func New(t testing.TB, options ...Option) *Dusk {
	t.Helper()

	root := config.Root()
	d := &Dusk{
		WaitSeconds:        5,
		PauseBeforeWaiting: true,
		ScreenshotsDir:     filepath.Join(root, "tests", "browser", "screenshots"),
		ConsoleDir:         filepath.Join(root, "tests", "browser", "console"),
		SourceDir:          filepath.Join(root, "tests", "browser", "source"),
		ResponsiveSizes: map[string]Size{
			"xs":  {360, 640},
			"sm":  {640, 360},
			"md":  {768, 1024},
			"lg":  {1024, 768},
			"xl":  {1280, 1024},
			"2xl": {1536, 864},
		},
		IgnoreConsoleMessages: []string{"favicon.ico"},
		SelectorAttribute:     "dusk",
		t:                     t,
		ctx:                   context.Background(),
	}

	if d.driverURL == "" {
		d.driverURL = os.Getenv("DUSK_DRIVER_URL")
	}
	for _, option := range options {
		if option != nil {
			option(d)
		}
	}
	if d.build == nil && d.baseURL == "" {
		for _, name := range []string{"DUSK_APP_URL", "APP_URL"} {
			if url := os.Getenv(name); url != "" {
				d.baseURL = strings.TrimRight(url, "/")
				break
			}
		}
		if d.baseURL == "" {
			t.Fatal("dusk: there's no application to test: pass dusk.Serve, dusk.App, or dusk.URL, or set DUSK_APP_URL")
		}
	}

	// Find a browser before building the application, so a test without
	// one skips before it touches the database.
	if d.driverURL == "" {
		url, release, err := acquireDriver(d.ctx)
		if err != nil {
			d.unavailable(err)
		}
		t.Cleanup(release)
		d.driverURL = url
	}
	if d.build != nil {
		d.build()
	}
	if d.capabilities == nil {
		d.capabilities = ChromeCapabilities()
	}
	t.Cleanup(d.finish)

	return d
}

// unavailable skips the test because there's no browser, or fails it when
// DUSK_REQUIRE_BROWSER says a browser must run.
func (d *Dusk) unavailable(err error) {
	d.t.Helper()
	if os.Getenv("DUSK_REQUIRE_BROWSER") != "" {
		d.t.Fatalf("dusk: %v", err)
	}
	d.t.Skipf("dusk: skipping the browser test: %v", err)
}

// ChromeArguments returns the arguments Chrome starts with, as Laravel
// Dusk's DuskTestCase passes them: headless unless DUSK_HEADLESS_DISABLED is
// set, maximized if DUSK_START_MAXIMIZED is, and any in DUSK_CHROME_ARGS.
func ChromeArguments() []string {
	arguments := []string{"--window-size=1920,1080"}
	if os.Getenv("DUSK_START_MAXIMIZED") != "" {
		arguments[0] = "--start-maximized"
	}
	arguments = append(arguments, "--disable-search-engine-choice-screen", "--disable-smooth-scrolling")
	if os.Getenv("DUSK_HEADLESS_DISABLED") == "" {
		arguments = append(arguments, "--disable-gpu", "--headless=new")
	}

	return append(arguments, strings.Fields(os.Getenv("DUSK_CHROME_ARGS"))...)
}

// ChromeCapabilities returns the capabilities of a Chrome session with
// [ChromeArguments], the Chrome binary in DUSK_CHROME_BINARY if set, and its
// console kept for [Browser.StoreConsoleLog].
func ChromeCapabilities() webdriver.Capabilities {
	options := map[string]any{"args": ChromeArguments()}
	if binary := os.Getenv("DUSK_CHROME_BINARY"); binary != "" {
		options["binary"] = binary
	}

	return webdriver.Capabilities{
		"browserName":        "chrome",
		"goog:chromeOptions": options,
		"goog:loggingPrefs":  map[string]string{"browser": "ALL"},
	}
}

// Client returns the test's application that [Serve] or [App] serves, for
// creating models and asserting on the database, or nil when testing a URL.
func (d *Dusk) Client() *laraveltest.Client {
	return d.client
}

// BaseURL returns the address the browsers visit paths on.
func (d *Dusk) BaseURL() string {
	return d.baseURL
}

// Browse calls callback with the test's first browser, opening it if
// needed, as Laravel Dusk's browse does.
func (d *Dusk) Browse(callback func(b *Browser)) {
	d.t.Helper()
	callback(d.browserAt(0))
}

// Browse2 calls callback with two browsers, such as to test two users
// chatting.
func (d *Dusk) Browse2(callback func(first, second *Browser)) {
	d.t.Helper()
	callback(d.browserAt(0), d.browserAt(1))
}

// BrowseN calls callback with n browsers.
func (d *Dusk) BrowseN(n int, callback func(browsers []*Browser)) {
	d.t.Helper()
	browsers := make([]*Browser, n)
	for i := range browsers {
		browsers[i] = d.browserAt(i)
	}
	callback(browsers)
}

// Browser returns a new browser of the test.
func (d *Dusk) Browser() *Browser {
	d.t.Helper()
	d.mu.Lock()
	n := len(d.browsers)
	d.mu.Unlock()

	return d.browserAt(n)
}

// browserAt returns the browser numbered i, opening browsers up to it.
func (d *Dusk) browserAt(i int) *Browser {
	d.t.Helper()
	for {
		d.mu.Lock()
		if i < len(d.browsers) {
			b := d.browsers[i]
			d.mu.Unlock()

			return b
		}
		index := len(d.browsers)
		d.mu.Unlock()

		session, err := d.createSession()
		if err != nil {
			if index == 0 && browserMissing(err) {
				d.unavailable(err)
			}
			d.t.Fatalf("dusk: the browser didn't start: %v", err)
		}
		b := newBrowser(d, session, index)
		d.mu.Lock()
		d.browsers = append(d.browsers, b)
		d.mu.Unlock()
	}
}

// createSession starts a browser session, trying five times as Laravel
// Dusk does.
func (d *Dusk) createSession() (*webdriver.Session, error) {
	var err error
	for range 5 {
		var session *webdriver.Session
		session, err = webdriver.NewSession(d.ctx, d.driverURL, d.capabilities)
		if err == nil {
			return session, nil
		}
		if browserMissing(err) {
			return nil, err
		}
		time.Sleep(50 * time.Millisecond)
	}

	return nil, err
}

// browserMissing reports whether err says there's no browser to start.
func browserMissing(err error) bool {
	if !webdriver.IsCode(err, webdriver.CodeSessionNotCreated) && !webdriver.IsCode(err, "unknown error") {
		return false
	}
	message := strings.ToLower(err.Error())

	return strings.Contains(message, "cannot find chrome binary") || strings.Contains(message, "no chrome binary") ||
		strings.Contains(message, "chrome failed to start") || strings.Contains(message, "unable to find")
}

// testName returns the test's name as it goes in file names.
func (d *Dusk) testName() string {
	name := strings.NewReplacer("/", "_", " ", "_", string(filepath.Separator), "_").Replace(d.t.Name())
	if len(name) > 140 {
		name = name[len(name)-140:]
	}

	return name
}

// captureFailures saves a screenshot of every browser, and the source of
// those that made a source assertion, once per test.
func (d *Dusk) captureFailures() {
	d.mu.Lock()
	if d.captured {
		d.mu.Unlock()
		return
	}
	d.captured = true
	browsers := append([]*Browser(nil), d.browsers...)
	d.mu.Unlock()

	name := d.testName()
	for i, b := range browsers {
		if b.state.fitOnFailure {
			_ = b.fitContent()
		}
		if err := b.screenshot(fmt.Sprintf("failure-%s-%d", name, i)); err != nil {
			d.t.Logf("dusk: the failure screenshot wasn't saved: %v", err)
		}
		if b.state.madeSourceAssertion {
			_ = b.storeSource(fmt.Sprintf("%s-%d", name, i))
		}
	}
}

// finish saves the failure screenshots if the test failed without them,
// saves the console logs, and closes the browsers.
func (d *Dusk) finish() {
	if d.t.Failed() {
		d.captureFailures()
	}

	d.mu.Lock()
	browsers := d.browsers
	d.browsers = nil
	d.mu.Unlock()

	name := d.testName()
	for i, b := range browsers {
		if err := b.storeConsoleLog(fmt.Sprintf("%s-%d", name, i)); err != nil && !errors.Is(err, errNoConsole) {
			d.t.Logf("dusk: the console log wasn't saved: %v", err)
		}
		_ = b.state.session.Quit(d.ctx)
	}
}

// Main runs a package's tests with one ChromeDriver for all of them, as
// Laravel Dusk's DuskTestCase starts one for each test class. Call it from
// TestMain:
//
//	func TestMain(m *testing.M) {
//		dusk.Main(m)
//	}
//
// Without it, each test starts ChromeDriver if no other running test has.
func Main(m *testing.M) {
	release := func() {}
	if os.Getenv("DUSK_DRIVER_URL") == "" {
		if _, done, err := acquireDriver(context.Background()); err == nil {
			release = done
		}
	}
	code := m.Run()
	release()
	os.Exit(code)
}
