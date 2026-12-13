package dusk_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/reusserdesign/laravel-go-dusk"
)

// page wraps body in an HTML page titled title.
func page(title, body string) *web.Response {
	return web.HTML("<!doctype html><html><head><title>" + title + "</title></head><body>" + body + "</body></html>")
}

const formPage = `
<nav class="main"><a href="/">Home</a> <a href="/dashboard" style="display:none">Hidden</a></nav>
<form method="POST" action="/submit" enctype="multipart/form-data">
	<input name="name" value="">
	<textarea name="bio"></textarea>
	<select name="size"><option value="s">Small</option><option value="m">Medium</option><option value="l" disabled>Large</option></select>
	<select name="toppings[]" multiple><option value="ham">Ham</option><option value="pineapple">Pineapple</option><option value="olives">Olives</option></select>
	<input type="checkbox" name="terms" value="yes">
	<input type="checkbox" name="partial" id="partial">
	<input type="radio" name="plan" value="free"> <input type="radio" name="plan" value="pro">
	<input type="file" name="avatar">
	<button type="submit" dusk="submit">Save profile</button>
</form>
<button id="later" onclick="setTimeout(function(){ document.getElementById('shown').style.display='block'; document.getElementById('gone').remove(); }, 300)">Later</button>
<div id="shown" style="display:none">Appeared</div>
<div id="gone">Disappearing</div>
<button id="ask" onclick="var answer = prompt('Your name?'); document.getElementById('answer').textContent = answer || 'none'">Ask</button>
<div id="answer"></div>
<input id="keys" onkeydown="if (event.key === 'Enter') document.getElementById('entered').textContent = this.value">
<div id="entered"></div>
<button id="fire" onclick="setTimeout(function(){ document.dispatchEvent(new Event('saved')) }, 100)">Fire</button>
<iframe id="frame" srcdoc="<p id='inside'>Inside the frame</p>"></iframe>
<script>document.getElementById('partial').indeterminate = true; console.error('form page loaded');</script>
`

// newApp builds the test application, served on a port.
func newApp(t testing.TB) *dusk.Dusk {
	t.Helper()

	d := dusk.New(t, dusk.Serve(func(appURL laraveltest.Option) *laraveltest.Client {
		return laraveltest.New(t, laravel.Options{
			Drivers:    []db.Driver{sqlite.Driver},
			Migrations: []db.Migration{{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable}},
			Packages:   []laravel.Package{dusk.Register[User]()},
			Middleware: func(m *laravel.Middleware, _ *config.Config) {
				m.Web.Append(auth.Session[User]{})
			},
			Routes: laravel.Routes{Web: routes},
		}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase, appURL)
	}))
	// What the browsers save stays out of the repository.
	dir := t.TempDir()
	d.ScreenshotsDir = filepath.Join(dir, "screenshots")
	d.ConsoleDir = filepath.Join(dir, "console")
	d.SourceDir = filepath.Join(dir, "source")

	return d
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/", func(*web.Request) *web.Response {
		return page("Welcome", `<h1>Laravel</h1><a href="/form">Open the form</a> <a href="/go">Redirect me</a>`)
	}).Name("home")
	route.Get("/form", func(*web.Request) *web.Response { return page("Form", formPage) }).Name("form")
	route.Post("/submit", func(r *web.Request) *web.Response {
		form, err := r.Bind[struct {
			Name     string      `json:"name"`
			Bio      string      `json:"bio"`
			Size     string      `json:"size"`
			Toppings []string    `json:"toppings"`
			Terms    string      `json:"terms"`
			Plan     string      `json:"plan"`
			Avatar   *web.Upload `json:"avatar"`
		}]()
		if err != nil {
			return web.Fail(err)
		}
		avatar := ""
		if form.Avatar != nil {
			avatar = form.Avatar.Name
		}
		return page("Saved", "<p id=result>"+strings.Join([]string{
			form.Name, form.Bio, form.Size, strings.Join(form.Toppings, "+"), form.Terms, form.Plan, avatar,
		}, "|")+"</p>")
	})
	route.Get("/go", func(r *web.Request) *web.Response { return web.RedirectRoute("posts.show", "post", 42) })
	route.Get("/posts/{post}", func(r *web.Request) *web.Response {
		return page("Post", "<h1>Post "+r.PathValue("post")+"</h1>")
	}).Name("posts.show")
	route.Get("/theme", func(r *web.Request) *web.Response {
		theme := "none"
		if c, err := r.Cookie("theme"); err == nil {
			theme = c.Value
		}
		return page("Theme", "<p id=theme>"+theme+"</p>")
	})
	route.Middleware(auth.Authenticate{}).Get("/dashboard", func(r *web.Request) *web.Response {
		return page("Dashboard", "<p>Hello, "+auth.User[User](r).Name+"</p>")
	})
	route.Get("/login", func(*web.Request) *web.Response { return page("Login", "<p>Please log in</p>") }).Name("login")
	route.Get("/broken", func(*web.Request) *web.Response { panic("the gateway timed out") })
}

func TestMain(m *testing.M) {
	dusk.Main(m)
}

func TestBrowsingTheServedApplication(t *testing.T) {
	d := newApp(t)

	d.Browse(func(b *dusk.Browser) {
		b.Visit("/").
			AssertTitle("Welcome").AssertTitleContains("Wel").
			AssertSee("Laravel").AssertDontSee("Symfony").
			AssertSeeLink("Open the form").
			ClickLink("Redirect me").
			AssertPathIs("/posts/42").AssertRouteIs("posts.show", "post", 42).
			AssertSee("Post 42").
			Back().AssertPathIs("/").
			VisitRoute("form").AssertPathIs("/form").
			AssertSeeLink("Home").AssertDontSeeLink("Hidden")
	})
}

func TestFillingAndSubmittingAForm(t *testing.T) {
	d := newApp(t)
	avatar := filepath.Join(t.TempDir(), "taylor.png")
	if err := os.WriteFile(avatar, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	d.Browse(func(b *dusk.Browser) {
		b.Visit("/form").
			Type("name", "Taylor").AppendSlowly("name", "!", 10).
			AssertInputValue("name", "Taylor!").
			Type("bio", "Builds Laravel").
			Select("size", "m").AssertSelected("size", "m").AssertNotSelected("size", "s").
			AssertSelectHasOptions("size", []string{"s", "m"}).AssertSelectMissingOption("size", "xl").
			Select("toppings[]", []string{"ham", "olives"}).
			Check("terms").AssertChecked("terms").
			AssertIndeterminate("#partial").
			Radio("plan", "pro").AssertRadioSelected("plan", "pro").AssertRadioNotSelected("plan", "free").
			Attach("avatar", avatar).
			AssertButtonEnabled("Save profile").
			Press("@submit").
			WaitForText("Taylor!").
			AssertSeeIn("#result", "Taylor!|Builds Laravel|m|ham+olives|yes|pro|taylor.png")
	})
}

func TestWaitingForThePage(t *testing.T) {
	d := newApp(t)

	d.Browse(func(b *dusk.Browser) {
		b.Visit("/form").
			AssertMissing("#shown").
			Press("Later").
			WaitFor("#shown").AssertVisible("#shown").
			WaitUntilMissing("#gone").WaitUntilMissingText("Disappearing").
			WaitForTextIn("#shown", "Appeared").
			WaitUntil("document.readyState === 'complete'").
			Click("#fire").WaitForEvent("saved", "document").
			WaitForReload(func(b *dusk.Browser) { b.Refresh() }).
			WaitForLink("Home", 1)
	})
}

func TestDialogsKeysAndFrames(t *testing.T) {
	d := newApp(t)

	d.Browse(func(b *dusk.Browser) {
		b.Visit("/form").
			Press("Ask").WaitForDialog().AssertDialogOpened("Your name?").TypeInDialog("Abigail").AcceptDialog().
			AssertSeeIn("#answer", "Abigail").
			Keys("#keys", "taylor", []string{"{shift}", "otwell"}, "{enter}").
			AssertSeeIn("#entered", "taylorOTWELL").
			WithinFrame("#frame", func(frame *dusk.Browser) {
				frame.AssertSee("Inside the frame")
			}).
			AssertScript("1 + 1", 2).AssertScript("document.title === 'Form'")
		if got := b.Script("return document.title")[0]; got != "Form" {
			t.Errorf("Script returned %v", got)
		}
	})
}

func TestLoggingInAsAUser(t *testing.T) {
	d := newApp(t)
	user := User{Name: "Taylor", Email: "taylor@laravel.com", Password: "secret"}
	if err := model.Create(d.Client().Context(), &user); err != nil {
		t.Fatal(err)
	}

	d.Browse(func(b *dusk.Browser) {
		b.Visit("/dashboard").AssertPathIs("/login").AssertGuest().
			LoginAs(user).
			Visit("/dashboard").AssertSee("Hello, Taylor").
			AssertAuthenticated().AssertAuthenticatedAs(user).
			AssertPathIs("/dashboard").
			Logout().AssertGuest().
			LoginAs("taylor@laravel.com").AssertAuthenticatedAs(&user)
	})
}

func TestCookiesUseTheApplicationsKey(t *testing.T) {
	d := newApp(t)

	d.Browse(func(b *dusk.Browser) {
		b.Visit("/").
			AddCookie("theme", "dark").
			AssertCookieValue("theme", "dark").
			Visit("/theme").AssertSeeIn("#theme", "dark")
	})
}

func TestSeveralBrowsers(t *testing.T) {
	d := newApp(t)
	user := User{Name: "Abigail", Email: "abigail@laravel.com", Password: "secret"}
	if err := model.Create(d.Client().Context(), &user); err != nil {
		t.Fatal(err)
	}

	d.Browse2(func(first, second *dusk.Browser) {
		first.LoginAs(user).Visit("/dashboard").AssertSee("Hello, Abigail")
		second.Visit("/dashboard").AssertPathIs("/login")
	})
}

func TestScreenshotsAndConsoleLogs(t *testing.T) {
	d := newApp(t)
	dir := t.TempDir()
	d.ScreenshotsDir = filepath.Join(dir, "screenshots")
	d.ConsoleDir = filepath.Join(dir, "console")

	d.Browse(func(b *dusk.Browser) {
		b.Visit("/form").
			Screenshot("form").
			ScreenshotElement("#later", "button").
			StoreConsoleLog("form")
	})

	for _, file := range []string{"screenshots/form.png", "screenshots/button.png", "console/form.log"} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || len(data) == 0 {
			t.Errorf("%s: %v", file, err)
		}
	}
	console, _ := os.ReadFile(filepath.Join(dir, "console", "form.log"))
	if !strings.Contains(string(console), "form page loaded") {
		t.Errorf("console log %s", console)
	}
}

func TestAFailingStepSaysWhatTheApplicationDid(t *testing.T) {
	dir := t.TempDir()

	r := record(t, func(t testing.TB) {
		d := newApp(t)
		d.ScreenshotsDir = filepath.Join(dir, "screenshots")
		d.ConsoleDir = filepath.Join(dir, "console")
		d.Browse(func(b *dusk.Browser) {
			b.Visit("/broken").AssertSee("Welcome")
		})
	})

	if r.Skipped() {
		t.Skip(r.message())
	}
	message := r.message()
	if !strings.Contains(message, "Did not see expected text [Welcome] within element [body].") ||
		!strings.Contains(message, "The application failed:\n  GET /broken: panic: the gateway timed out") {
		t.Fatalf("got %q", message)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "screenshots", "failure-*-0.png"))
	if len(matches) != 1 {
		t.Fatalf("failure screenshots: %v", matches)
	}
}
