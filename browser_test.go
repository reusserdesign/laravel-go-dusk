package dusk_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/crypt"

	"github.com/reusserdesign/laravel-go-dusk"
	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// open returns a browser of a recorded test on the fake driver, saving what
// it saves in dir.
func open(t testing.TB, server string, dir string) (*dusk.Dusk, *dusk.Browser) {
	d := dusk.New(t, dusk.URL("http://app.test/"), dusk.Driver(server))
	d.ScreenshotsDir = filepath.Join(dir, "screenshots")
	d.ConsoleDir = filepath.Join(dir, "console")
	d.SourceDir = filepath.Join(dir, "source")
	d.PauseBeforeWaiting = false

	return d, d.Browser()
}

func TestVisitOpensPathsOnTheBaseURL(t *testing.T) {
	driver, server := newDriver(t)
	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.Visit("/login").Visit("dashboard").Visit("https://laravel.com/docs").Blank().Refresh().Back().Forward()
	})

	want := []string{"http://app.test/login", "http://app.test/dashboard", "https://laravel.com/docs", "about:blank", "/refresh", "/back", "/forward"}
	if r.Failed() || !reflect.DeepEqual(driver.navigation, want) {
		t.Fatalf("navigation %q, failed %v: %s", driver.navigation, r.Failed(), r.message())
	}
	if driver.quits != 1 {
		t.Fatalf("the browser was quit %d times", driver.quits)
	}
}

func TestFormsResolveFieldsTheWayDuskDoes(t *testing.T) {
	driver, server := newDriver(t)
	email := driver.add(&element{tag: "input"}, "body input[name='email']")
	bio := driver.add(&element{tag: "textarea"}, "body textarea[name='bio']")
	remember := driver.add(&element{tag: "input", attributes: map[string]string{"type": "checkbox"}}, "body input[type=checkbox][name='remember']")
	terms := driver.add(&element{tag: "input", selected: true, attributes: map[string]string{"type": "checkbox"}}, "body input[type=checkbox][name='terms']")
	plan := driver.add(&element{tag: "input", attributes: map[string]string{"type": "radio"}}, "body input[type=radio][name='plan'][value='pro']")
	small := &element{tag: "option", attributes: map[string]string{"value": "s"}}
	large := &element{tag: "option", attributes: map[string]string{"value": "l"}}
	driver.add(&element{tag: "select", children: map[string][]*element{"option:not([disabled])": {small, large}}}, "body select[name='size']")
	other := driver.add(&element{tag: "button", text: "Log in elsewhere"}, "body button")
	login := driver.add(&element{tag: "button", text: " Log in "}, "body button")

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.Type("email", "taylor@laravel.com").
			Append("email", "!").
			Type("bio", "Hi").
			Check("remember").
			Check("terms").
			Radio("plan", "pro").
			Select("size", "l").
			Press("Log in")
	})

	if r.Failed() {
		t.Fatal(r.message())
	}
	if email.value != "taylor@laravel.com!" || bio.value != "Hi" {
		t.Fatalf("typed %q and %q", email.value, bio.value)
	}
	if remember.clicks != 1 || terms.clicks != 0 || plan.clicks != 1 || large.clicks != 1 || small.clicks != 0 {
		t.Fatalf("clicks: remember %d, terms %d, plan %d, large %d, small %d", remember.clicks, terms.clicks, plan.clicks, large.clicks, small.clicks)
	}
	if login.clicks != 1 || other.clicks != 0 {
		t.Fatalf("pressed the button containing the text, not the exact one: %d %d", login.clicks, other.clicks)
	}
}

func TestKeysEncodesNamedKeysAndChords(t *testing.T) {
	driver, server := newDriver(t)
	input := driver.add(&element{tag: "input"}, "body #search")

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.Keys("#search", []string{"{shift}", "taylor"}, "swift", "{enter}")
	})

	want := webdriver.Shift + "taylor" + webdriver.Null + "swift" + webdriver.Enter
	if r.Failed() || input.value != want {
		t.Fatalf("sent %q, want %q: %s", input.value, want, r.message())
	}
}

func TestAFailingAssertionSavesTheScreenshotAndConsole(t *testing.T) {
	driver, server := newDriver(t)
	driver.add(&element{tag: "body", text: "Welcome back"}, "body")
	driver.log = []webdriver.LogEntry{
		{Level: "SEVERE", Message: "http://app.test/favicon.ico - Failed to load resource"},
		{Level: "SEVERE", Message: "Uncaught TypeError: x is undefined"},
	}
	dir := t.TempDir()

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, dir)
		b.AssertSee("Welcome").AssertSee("welcome", true).AssertSee("Goodbye")
		t.Error("the test went on after the assertion failed")
	})

	if !r.Failed() || r.message() != "Did not see expected text [Goodbye] within element [body]." {
		t.Fatalf("failed %v: %q", r.Failed(), r.message())
	}
	name := strings.NewReplacer("/", "_").Replace(t.Name() + "/recorded")
	if _, err := os.Stat(filepath.Join(dir, "screenshots", "failure-"+name+"-0.png")); err != nil {
		t.Fatal(err)
	}
	console, err := os.ReadFile(filepath.Join(dir, "console", name+"-0.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(console), "favicon") || !strings.Contains(string(console), "TypeError") {
		t.Fatalf("console log %s", console)
	}
}

func TestSourceIsSavedWhenASourceAssertionFails(t *testing.T) {
	driver, server := newDriver(t)
	driver.source = "<html><body>Hi</body></html>"
	dir := t.TempDir()

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, dir)
		b.AssertSourceHas("<body>").AssertSourceMissing("<body>")
	})

	if r.message() != "Found unexpected source code [<body>]." {
		t.Fatalf("got %q", r.message())
	}
	name := strings.NewReplacer("/", "_").Replace(t.Name() + "/recorded")
	if source, err := os.ReadFile(filepath.Join(dir, "source", name+"-0.txt")); err != nil || string(source) != driver.source {
		t.Fatalf("source %q %v", source, err)
	}
}

func TestWaitsTimeOutWithDusksMessage(t *testing.T) {
	driver, server := newDriver(t)
	driver.add(&element{tag: "div", hidden: true}, "body #later")

	r := record(t, func(t testing.TB) {
		d, b := open(t, server.URL, t.TempDir())
		d.WaitSeconds = 0
		b.WaitUntilMissing("#later").WaitFor("#later")
	})

	if r.message() != "Waited 0 seconds for selector [#later]." {
		t.Fatalf("got %q", r.message())
	}
}

func TestWaitForTextInEscapesPercentSigns(t *testing.T) {
	driver, server := newDriver(t)
	driver.add(&element{tag: "span", text: "50%"}, "body .discount")

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.WaitForTextIn(".discount", "50%").WaitForTextIn(".discount", "75%", 0)
	})

	if r.message() != `Waited 0 seconds for text "75%" in selector .discount` {
		t.Fatalf("got %q", r.message())
	}
}

func TestClickTriesTheNextMatchWhenAClickIsIntercepted(t *testing.T) {
	driver, server := newDriver(t)
	covered := driver.add(&element{tag: "a", intercepted: true}, "body .menu a")
	visible := driver.add(&element{tag: "a"}, "body .menu a")

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.Click(".menu a")
	})

	if r.Failed() || covered.clicks != 0 || visible.clicks != 1 {
		t.Fatalf("clicks %d %d: %s", covered.clicks, visible.clicks, r.message())
	}
}

type loginPage struct{}

func (loginPage) URL() string { return "/login" }

func (p loginPage) Assert(b *dusk.Browser) { b.AssertPathIs(p.URL()) }

func (loginPage) Elements() map[string]string {
	return map[string]string{"@email": "input[name=email]", "@email-confirmation": "#confirm"}
}

func (loginPage) SiteElements() map[string]string { return map[string]string{"@nav": "nav.main"} }

type datePicker struct{}

func (datePicker) Selector() string { return "@picker" }

func (datePicker) Elements() map[string]string { return map[string]string{"@day": "td.day"} }

func TestPagesAndComponentsScopeSelectors(t *testing.T) {
	driver, server := newDriver(t)
	email := driver.add(&element{tag: "input"}, "body input[name=email]")
	confirm := driver.add(&element{tag: "input"}, "body #confirm")
	driver.add(&element{tag: "nav", text: "Home"}, "body nav.main")
	driver.add(&element{tag: "div"}, `body [dusk="picker"]`)
	day := driver.add(&element{tag: "td", text: "12"}, `body [dusk="picker"] td.day`)
	modal := driver.add(&element{tag: "button", text: "OK"}, "body #modal button")

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		driver.url = "http://app.test/login"
		b.VisitPage(loginPage{}).
			Type("@email", "a").
			Type("@email-confirmation", "b").
			AssertSeeIn("@nav", "Home").
			WithinComponent(datePicker{}, func(picker *dusk.Browser) {
				if got := picker.Resolver.Format("@day"); got != `body [dusk="picker"] td.day` {
					t.Errorf("formatted %q", got)
				}
				picker.Click("@day")
			}).
			Within("#modal", func(modal *dusk.Browser) {
				modal.Press("OK")
			})
	})

	if r.Failed() || email.value != "a" || confirm.value != "b" || day.clicks != 1 || modal.clicks != 1 {
		t.Fatalf("email %q confirm %q day %d modal %d: %s", email.value, confirm.value, day.clicks, modal.clicks, r.message())
	}
}

func TestURLAssertions(t *testing.T) {
	driver, server := newDriver(t)
	driver.script = func(script string, _ []any) any {
		if strings.Contains(script, "location.href") {
			return driver.url
		}
		return nil
	}

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		driver.url = "https://app.test:8443/posts/1/edit?tags[]=a&tags[]=b&page=2#comments"
		b.AssertURLIs("https://app.test:8443/posts/*/edit").
			AssertSchemeIs("https").AssertSchemeIsNot("http").
			AssertHostIs("app.test").AssertHostIsNot("laravel.com").
			AssertPortIs("8443").AssertPortIsNot("80").
			AssertPathIs("/posts/*/edit").AssertPathIsNot("/posts").
			AssertPathBeginsWith("/posts").AssertPathEndsWith("/edit").AssertPathContains("/1/").
			AssertQueryStringHas("page").AssertQueryStringHas("page", "2").AssertQueryStringHas("page", 2).
			AssertQueryStringHas("tags", []string{"a", "b"}).AssertQueryStringMissing("sort").
			AssertFragmentIs("comm*").AssertFragmentBeginsWith("com").AssertFragmentIsNot("top").
			AssertPathIs("/users")
	})

	if r.message() != "Actual path [/posts/1/edit] does not equal expected path [/users]." {
		t.Fatalf("got %q", r.message())
	}
}

func TestEncryptedCookies(t *testing.T) {
	t.Setenv("APP_KEY", crypt.GenerateKey(crypt.AES256CBC))
	driver, server := newDriver(t)

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.AddCookie("theme", "dark").AddPlainCookie("seen", "yes").
			AssertCookieValue("theme", "dark").AssertHasCookie("theme").
			AssertPlainCookieValue("seen", "yes").AssertCookieMissing("other").
			DeleteCookie("seen").AssertPlainCookieMissing("seen")
		if b.Cookie("theme") != "dark" || b.PlainCookie("theme") == "dark" {
			t.Errorf("cookie %q, plain %q", b.Cookie("theme"), b.PlainCookie("theme"))
		}
	})

	if r.Failed() {
		t.Fatal(r.message())
	}
	if raw := driver.cookies["theme"].Value; raw == "dark" || raw == "" {
		t.Fatalf("the cookie wasn't encrypted: %q", raw)
	}
}

func TestDialogs(t *testing.T) {
	driver, server := newDriver(t)
	driver.alert = "Delete it?"

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.WaitForDialog().AssertDialogOpened("Delete it?").TypeInDialog("yes").AcceptDialog().WaitForDialog(0)
	})

	if driver.alertText != "yes" || r.message() != "Waited 0 seconds for dialog." {
		t.Fatalf("typed %q: %q", driver.alertText, r.message())
	}
}

func TestFieldStateAssertions(t *testing.T) {
	driver, server := newDriver(t)
	driver.add(&element{tag: "input", attributes: map[string]string{"value": "Taylor", "data-role": "admin", "aria-label": "Name", "autofocus": "true"}}, "body input[name='name']")
	driver.add(&element{tag: "button", text: "Save", disabled: true}, "body button")
	driver.add(&element{tag: "input", attributes: map[string]string{"type": "checkbox", "indeterminate": "true"}}, "body input[type=checkbox][name='all']", "body all")
	driver.add(&element{tag: "li", text: "one"}, "body li")
	driver.add(&element{tag: "li", text: "two"}, "body li")

	r := record(t, func(t testing.TB) {
		_, b := open(t, server.URL, t.TempDir())
		b.AssertInputValue("name", "Taylor").AssertInputValueIsNot("name", "Abigail").
			AssertAttribute("input[name='name']", "data-role", "admin").
			AssertDataAttribute("input[name='name']", "role", "admin").
			AssertAriaAttribute("input[name='name']", "label", "Name").
			AssertAttributeContains("input[name='name']", "data-role", "adm").
			AssertAttributeDoesntContain("input[name='name']", "data-role", "guest").
			AssertAttributeMissing("input[name='name']", "disabled").
			AssertValue("input[name='name']", "Taylor").
			AssertEnabled("name").AssertFocused("name").
			AssertButtonDisabled("Save").
			AssertNotChecked("all").AssertIndeterminate("all").
			AssertCount("li", 2).
			AssertPresent("li").AssertNotPresent("table").AssertMissing("table").
			AssertVisible("li").
			AssertCount("li", 3)
	})

	if r.message() != "Expected element [body li] exactly 3 times, but found it 2 times." {
		t.Fatalf("got %q", r.message())
	}
}

func TestSkipsWithoutChrome(t *testing.T) {
	t.Setenv("DUSK_REQUIRE_BROWSER", "")
	_, server := newRemoteWithoutChrome(t)

	r := record(t, func(t testing.TB) {
		dusk.New(t, dusk.URL("http://app.test"), dusk.Driver(server)).Browser()
		t.Error("the test ran without a browser")
	})
	if !r.Skipped() || !strings.Contains(r.message(), "cannot find Chrome binary") {
		t.Fatalf("skipped %v: %q", r.Skipped(), r.message())
	}

	t.Setenv("DUSK_REQUIRE_BROWSER", "1")
	r = record(t, func(t testing.TB) {
		dusk.New(t, dusk.URL("http://app.test"), dusk.Driver(server)).Browser()
	})
	if r.Skipped() || !r.Failed() || !strings.Contains(r.message(), "cannot find Chrome binary") {
		t.Fatalf("skipped %v failed %v: %q", r.Skipped(), r.Failed(), r.message())
	}
}

// newRemoteWithoutChrome is a ChromeDriver on a machine without Chrome.
func newRemoteWithoutChrome(t *testing.T) (*httptest.Server, string) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"value":{"error":"session not created","message":"session not created: cannot find Chrome binary"}}`))
	}))
	t.Cleanup(server.Close)

	return server, server.URL
}

func TestChromeCapabilities(t *testing.T) {
	t.Setenv("DUSK_HEADLESS_DISABLED", "")
	t.Setenv("DUSK_START_MAXIMIZED", "")
	t.Setenv("DUSK_CHROME_ARGS", "--no-sandbox --lang=en")
	t.Setenv("DUSK_CHROME_BINARY", "/opt/chrome")

	capabilities := dusk.ChromeCapabilities()
	options := capabilities["goog:chromeOptions"].(map[string]any)
	want := []string{"--window-size=1920,1080", "--disable-search-engine-choice-screen", "--disable-smooth-scrolling", "--disable-gpu", "--headless=new", "--no-sandbox", "--lang=en"}
	if !reflect.DeepEqual(options["args"], want) || options["binary"] != "/opt/chrome" || capabilities["browserName"] != "chrome" {
		t.Fatalf("got %v", capabilities)
	}

	t.Setenv("DUSK_HEADLESS_DISABLED", "1")
	t.Setenv("DUSK_START_MAXIMIZED", "1")
	t.Setenv("DUSK_CHROME_ARGS", "")
	if got := dusk.ChromeArguments(); !reflect.DeepEqual(got, []string{"--start-maximized", "--disable-search-engine-choice-screen", "--disable-smooth-scrolling"}) {
		t.Fatalf("headed %v", got)
	}
}
