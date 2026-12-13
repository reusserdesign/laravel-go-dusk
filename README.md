# Dusk for Laravel for Go

Browser testing for [Laravel for Go](https://go.laravel.com), after [Laravel Dusk](https://github.com/laravel/dusk). Tests drive real Chrome through ChromeDriver with Dusk's fluent API: visit pages, type, press, click, wait for elements, and assert what the page shows, with pages, components, several browsers at once, and a screenshot and console log of every failure.

```go
func TestLogin(t *testing.T) {
	newDusk(t).Browse(func(b *dusk.Browser) {
		b.Visit("/login").
			Type("email", "taylor@laravel.com").
			Type("password", "password").
			Press("Log in").
			AssertPathIs("/dashboard")
	})
}
```

The browser talks to ChromeDriver over the W3C WebDriver protocol directly, with nothing but the standard library. The test serves its own application on a port, so the browser and the test share one database transaction, clock, and set of fakes.

## Install

```shell
go get github.com/reusserdesign/laravel-go-dusk
```

In `bootstrap/app.go`, register the package with your user model. It adds Dusk's commands and, outside production, the routes that log users in for `LoginAs`:

```go
import "github.com/reusserdesign/laravel-go-dusk"

Packages: []laravel.Package{
	dusk.Register[models.User](),
},
```

Then scaffold the browser tests and install ChromeDriver for your Chrome:

```shell
laravel dusk:install
laravel dusk
```

`dusk:install` writes `tests/browser`: `main_test.go` (Dusk's `DuskTestCase`, with the `newDusk` helper), `example_test.go`, `pages/page.go` and `pages/home_page.go`, the `components`, `screenshots`, `console`, and `source` directories, and a `.gitignore` in each of the last three. Browser tests carry the `dusk` build tag, so `go test ./...` leaves them out, and `laravel dusk` runs them.

## Writing tests

`newDusk(t)` is `dusk.New` with the application served on a port:

```go
func newDusk(t *testing.T) *dusk.Dusk {
	return dusk.New(t, dusk.Serve(func(appURL laraveltest.Option) *laraveltest.Client {
		return tests.New(t, appURL)
	}))
}
```

`dusk.Serve` builds the application with `APP_URL` set to the port, so its links and redirects come back to it. `d.Client()` is that application's `*laraveltest.Client`, for factories and database assertions:

```go
func TestPosts(t *testing.T) {
	d := newDusk(t)
	user := d.Client().Create(factories.User())

	d.Browse(func(b *dusk.Browser) {
		b.LoginAs(user).
			Visit("/posts/create").
			Type("title", "Hello").
			Press("Publish").
			WaitForText("Published")
	})

	d.Client().AssertDatabaseHas("posts", db.Values{"title": "Hello"})
}
```

To test a server you run yourself, pass `dusk.URL("https://shop.test")` or set `DUSK_APP_URL`. `dusk.App(client)` serves a client you already built, though links in its pages still lead to its `APP_URL`.

Each method returns the browser, so steps chain. A step that fails, or an assertion, saves a screenshot of every browser of the test and stops the test. When the application failed a request on the way, the failure says so:

```
Did not see expected text [Welcome] within element [body].

The application failed:
  GET /broken: panic: the gateway timed out
```

### Several browsers

```go
d.Browse2(func(first, second *dusk.Browser) {
	first.LoginAs(taylor).Visit("/chat")
	second.LoginAs(abigail).Visit("/chat").Type("message", "Hey Taylor").Press("Send")
	first.WaitForText("Hey Taylor")
})
```

`BrowseN(n, func([]*dusk.Browser))` opens more, and `d.Browser()` opens one at a time.

### Pages and components

A page is any type with a `URL() string` method, and optionally `Assert(*dusk.Browser)`, `Elements() map[string]string`, and, through the `pages.Page` it embeds, `SiteElements()`:

```go
type Login struct{ pages.Page }

func (Login) URL() string { return "/login" }

func (p Login) Assert(b *dusk.Browser) { b.AssertPathIs(p.URL()) }

func (Login) Elements() map[string]string {
	return map[string]string{"@email": "input[name=email]"}
}

// SignIn is the page's own action: Laravel Dusk calls it as $browser->signIn().
func (Login) SignIn(b *dusk.Browser, email, password string) {
	b.Type("@email", email).Type("password", password).Press("Log in")
}
```

```go
page := pages.Login{}
b.VisitPage(page).Tap(func(b *dusk.Browser) { page.SignIn(b, "taylor@laravel.com", "password") })
```

A component has a `Selector() string`, and the same optional methods:

```go
b.WithinComponent(components.DatePicker{}, func(picker *dusk.Browser) {
	picker.Click("@next-month").Click("@day-12")
})
```

`@name` selectors use a page's or component's shortcut, or else match `[dusk="name"]`. Change the attribute with `d.SelectorAttribute`.

### The API

Everything Laravel Dusk's `Browser` does, by Go names:

- Navigation: `Visit`, `VisitPage`, `VisitRoute`, `Blank`, `On`, `OnWithoutAssert`, `Refresh`, `Back`, `Forward`, `Maximize`, `Resize`, `FitContent`, `Move`, `ScrollIntoView`, `ScrollTo`, `WithinFrame`, `Within`, `With`, `Elsewhere`, `ElsewhereWhenAvailable`, `Component`, `WithinComponent`, `Pause`, `PauseIf`, `PauseUnless`, `Tap`, `Dump`, `Quit`.
- Screenshots and logs: `Screenshot`, `ResponsiveScreenshots`, `ScreenshotElement`, `StoreConsoleLog`, `StoreSource`, `DisableFitOnFailure`, `EnableFitOnFailure`.
- Elements: `Elements`, `Element`, `ClickLink`, `Value`, `SetValue`, `Text`, `Attribute`, `Keys`, `Type`, `TypeSlowly`, `Append`, `AppendSlowly`, `Clear`, `Select`, `Radio`, `Check`, `Uncheck`, `Attach`, `Press`, `PressAndWaitFor`, `Drag`, `DragUp`, `DragDown`, `DragLeft`, `DragRight`, `DragOffset`, `AcceptDialog`, `TypeInDialog`, `DismissDialog`.
- Mouse and keyboard: `Click`, `ClickAtPoint`, `ClickAtXPath`, `ClickAndHold`, `ClickWhenEnabled`, `ClickWhenVisible`, `DoubleClick`, `RightClick`, `ControlClick`, `MoveMouse`, `Mouseover`, `ReleaseMouse`, and `WithKeyboard` with `Press`, `Release`, `Type`, and `Pause`. `Keys` takes `{enter}`-style names and `[]string{"{shift}", "taylor"}` chords.
- Cookies and scripts: `Cookie`, `PlainCookie`, `AddCookie`, `AddPlainCookie`, `SetCookie`, `DeleteCookie`, `Script`. Encrypted cookies use the served application's key, or `APP_KEY`, in Laravel's format.
- Authentication: `Login`, `LoginAs` (a user, an ID, or an email address), `Logout`, `AssertAuthenticated`, `AssertGuest`, `AssertAuthenticatedAs`.
- Assertions: every one of Laravel Dusk's, from `AssertTitle` and `AssertSee` to `AssertSelectHasOptions`, `AssertIndeterminate`, `AssertFocused`, the cookie, link, attribute, dialog, and Vue assertions, and the URL assertions (`AssertURLIs`, `AssertPathIs`, `AssertRouteIs`, `AssertQueryStringHas`, `AssertFragmentIs`, ...).
- Waits: `WaitFor`, `WaitUntilPresent`, `WaitUntilMissing`, `WaitUntilMissingText`, `WaitForText`, `WaitForTextIn`, `WaitForAttributeIn`, `WaitForLink`, `WaitForInput`, `WaitForLocation`, `WaitForRoute`, `WaitUntilEnabled`, `WaitUntilDisabled`, `WaitUntil`, `WaitUntilVue`, `WaitUntilVueIsNot`, `WaitForDialog`, `WaitForReload`, `ClickAndWaitForReload`, `WaitForEvent`, `WaitUsing`, `WhenAvailable`. Each waits `d.WaitSeconds` (5) unless given seconds, and times out with Dusk's message.

Optional arguments are trailing variadics: `b.WaitFor("#modal", 10)`, `b.AssertSee("welcome", true)` to ignore case, `b.Click()` to click where the mouse is.

`b.Driver` is the `*webdriver.Session` underneath, for what the API has no method for, as `$browser->driver` is in PHP.

### Settings

The fields of `*dusk.Dusk` are Dusk's `Browser` statics: `WaitSeconds`, `PauseBeforeWaiting`, `ScreenshotsDir`, `ConsoleDir`, `SourceDir`, `ResponsiveSizes`, `IgnoreConsoleMessages`, `SelectorAttribute`, and `User`, the user `Login` logs in. Options of `dusk.New`: `Serve`, `App`, `URL`, `Driver` (a WebDriver server of your own, such as Selenium), and `Capabilities`.

| Variable | |
| --- | --- |
| `DUSK_DRIVER_URL` | A running WebDriver server to use instead of starting ChromeDriver |
| `DUSK_CHROMEDRIVER` | The ChromeDriver binary to start |
| `DUSK_HEADLESS_DISABLED` | Show the browser instead of running headless. `laravel dusk --browse` sets it. |
| `DUSK_START_MAXIMIZED` | Start the window maximized instead of 1920x1080 |
| `DUSK_CHROME_BINARY` | The Chrome binary to run |
| `DUSK_CHROME_ARGS` | More Chrome arguments, such as `--no-sandbox` |
| `DUSK_REQUIRE_BROWSER` | Fail instead of skipping when there's no ChromeDriver or Chrome, as in CI |
| `DUSK_APP_URL` | The application to test when the test doesn't serve one |
| `DUSK_PATH`, `DUSK_DOMAIN` | Where the login routes go: `_dusk`, on any domain |

Without `DUSK_CHROMEDRIVER`, Dusk runs the ChromeDriver that `dusk:chrome-driver` installed, then `chromedriver` on the `PATH`, then the one in `CHROMEWEBDRIVER`, which GitHub's runners set. Without any, browser tests skip. Each test starts ChromeDriver if no running test has; `dusk.Main(m)` in `TestMain` keeps one running for the whole package, as Dusk's `startChromeDriver` does for a test class.

## Routes

`dusk.Register` adds Laravel Dusk's routes to the web group, outside production (or only in `Config.Environments`):

| Route | Name | |
| --- | --- | --- |
| `GET /_dusk/login/{userId}/{guard?}` | `dusk.login` | Logs in the user with that ID, or that email address |
| `GET /_dusk/logout/{guard?}` | `dusk.logout` | Logs the user out |
| `GET /_dusk/user/{guard?}` | `dusk.user` | The user's ID and type, or `[]` for a guest |

Users are found with `auth.ModelUsers`, or the `Config.Users` you give:

```go
dusk.Register[models.User](func(cfg *dusk.Config[models.User]) {
	cfg.Users = models.Users{}
})
```

## Commands

| Command | |
| --- | --- |
| `dusk` | Runs `go test -tags dusk ./tests/browser/...`, after deleting the last run's failure screenshots, console logs, and sources. `--browse` shows the browser, `--filter` is `-run`, and packages and `go test` flags go after `--`. |
| `dusk:fails` | Runs the tests that failed in the last `dusk` run, stopping at the first failure |
| `dusk:install` | Scaffolds `tests/browser` and installs ChromeDriver. `--proxy`, `--ssl-no-verify` |
| `dusk:chrome-driver [version]` | Installs ChromeDriver for a Chrome version, a full ChromeDriver version, or the latest stable Chrome. `--detect` uses the installed Chrome's, `--all` installs one for every OS, `--proxy`, `--ssl-no-verify`, and `--directory` |
| `dusk:make Name` | Creates a test in `tests/browser`. `Admin/Users` makes `tests/browser/admin/users_test.go`. |
| `dusk:page Name` | Creates a page in `tests/browser/pages` |
| `dusk:component Name` | Creates a component in `tests/browser/components` |
| `dusk:purge` | Deletes the failure screenshots, console logs, and sources |

ChromeDriver installs as `chromedriver-{os}` in `laravel-dusk` in your user cache directory, as Laravel Dusk names them in its `bin`, where Dusk for Laravel for Rust finds them too.

## Differences from Laravel Dusk

- Tests are Go tests, so PHPUnit and Pest become `go test`: `browse` is `d.Browse`, and a closure's extra parameters are `Browse2` and `BrowseN`. A failure stops the test with `t.Fatal`. Without Chrome or ChromeDriver, browser tests skip instead of erroring.
- The application runs inside the test, not behind `php artisan serve`, so the browser sees the test's own database transaction and fakes, and `DatabaseMigrations`/`DatabaseTruncation` aren't needed.
- `dusk` doesn't swap `.env.dusk` in for `.env`: it passes `.env.dusk.{APP_ENV}` or `.env.dusk` to the tests' process, whose environment comes before `.env`.
- `dusk:fails` keeps the last run's failures in `tests/browser/console/.failures` instead of PHPUnit's result cache.
- Laravel for Go has one session guard, so the login routes take and ignore a guard, and `LoginAs` has no guard argument.
- `ClickLink`, `SeeLink`, and `ScrollTo` find visible links and scroll in plain JavaScript, so Dusk doesn't inject jQuery into the page.
- PHP's macros, `dd`, `tinker`, and `stop` aren't ported: write functions that take a `*dusk.Browser`, and use `Dump`. A page's methods are called with the browser (`page.SignIn(b, ...)`), not through `__call`.
- `value($selector, $value)` is two methods, `Value` and `SetValue`, and `cookie($name, $value)` is `Cookie` and `AddCookie`.

## Testing this package

```shell
go test ./...
```

The protocol layer and the browser's logic run against a fake ChromeDriver. The browser tests drive real Chrome against a served application, and skip without ChromeDriver. To run them, install ChromeDriver for your Chrome (`laravel dusk:chrome-driver --detect` in any application with the package, or point `DUSK_CHROMEDRIVER` at one), and require it:

```shell
DUSK_REQUIRE_BROWSER=1 go test ./...
```

CI installs Chrome and ChromeDriver with `browser-actions/setup-chrome` and runs them that way.

## License

MIT. See [LICENSE](LICENSE).
