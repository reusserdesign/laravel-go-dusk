package dusk_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/reusserdesign/laravel-go-dusk"
)

// console builds an application with Dusk's commands whose root is dir.
func console(t *testing.T, dir string) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{dusk.Register[User]()}},
		laraveltest.Env(map[string]string{"APP_BASE_PATH": dir}))
}

// project returns a directory with the go.mod and tests.New helper of a
// starter kit application.
func project(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module example.com/shop\n\ngo 1.27\n")
	write(t, filepath.Join(dir, "tests", "tests.go"), "package tests\n\nfunc New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client { return nil }\n")

	return dir
}

func write(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// parses fails the test unless the Go file at path parses.
func parses(t *testing.T, path string) string {
	t.Helper()
	source := read(t, path)
	if _, err := parser.ParseFile(token.NewFileSet(), path, source, parser.AllErrors); err != nil {
		t.Fatalf("%s doesn't parse: %v\n%s", path, err, source)
	}

	return source
}

func TestMakeCommandsGenerateGoFiles(t *testing.T) {
	dir := project(t)
	app := console(t, dir)

	app.Command("dusk:make LoginTest").AssertSuccessful().AssertErrorOutputContains("tests/browser/login_test.go")
	login := parses(t, filepath.Join(dir, "tests/browser/login_test.go"))
	for _, want := range []string{"//go:build dusk", "package browser_test", "func TestLogin(t *testing.T)", "newDusk(t).Browse("} {
		if !strings.Contains(login, want) {
			t.Errorf("login_test.go lacks %q:\n%s", want, login)
		}
	}

	app.Command("dusk:make Admin/UserList").AssertSuccessful()
	nested := parses(t, filepath.Join(dir, "tests/browser/admin/user_list_test.go"))
	for _, want := range []string{"package admin_test", "func TestUserList(", `"example.com/shop/tests"`, "return tests.New(t, appURL)"} {
		if !strings.Contains(nested, want) {
			t.Errorf("user_list_test.go lacks %q:\n%s", want, nested)
		}
	}

	app.Command("dusk:page Login").AssertSuccessful()
	page := parses(t, filepath.Join(dir, "tests/browser/pages/login.go"))
	if !strings.Contains(page, "type Login struct{}") || !strings.Contains(page, "b.AssertPathIs(p.URL())") {
		t.Errorf("without the base page, the page embeds nothing:\n%s", page)
	}

	write(t, filepath.Join(dir, "tests/browser/pages/page.go"), "package pages\n\ntype Page struct{}\n")
	app.Command("dusk:page Checkout").AssertSuccessful()
	if checkout := parses(t, filepath.Join(dir, "tests/browser/pages/checkout.go")); !strings.Contains(checkout, "\tPage\n") {
		t.Errorf("the page doesn't embed Page:\n%s", checkout)
	}
	app.Command("dusk:page Admin/Dashboard").AssertSuccessful()
	dashboard := parses(t, filepath.Join(dir, "tests/browser/pages/admin/dashboard.go"))
	for _, want := range []string{"package admin", "pages.Page", `"example.com/shop/tests/browser/pages"`} {
		if !strings.Contains(dashboard, want) {
			t.Errorf("dashboard.go lacks %q:\n%s", want, dashboard)
		}
	}

	app.Command("dusk:component DatePicker").AssertSuccessful()
	component := parses(t, filepath.Join(dir, "tests/browser/components/date_picker.go"))
	if !strings.Contains(component, "func (DatePicker) Selector() string") || !strings.Contains(component, "b.AssertVisible(c.Selector())") {
		t.Errorf("date_picker.go:\n%s", component)
	}

	app.Command("dusk:page Login").AssertFailed().AssertErrorOutputContains("Page already exists")
	app.Command("dusk:make 9lives").AssertFailed().AssertErrorOutputContains("needs to start with a letter")
}

func TestPurgeDeletesWhatTheLastRunSaved(t *testing.T) {
	dir := project(t)
	for _, file := range []string{
		"screenshots/failure-TestLogin-0.png", "screenshots/home.png", "screenshots/.gitignore",
		"console/TestLogin-0.log", "console/.gitignore", "source/TestLogin-0.txt", "source/keep.html",
	} {
		write(t, filepath.Join(dir, "tests/browser", file), "x")
	}

	console(t, dir).Command("dusk:purge").AssertSuccessful().AssertErrorOutputContains(`Purged "failure-*" from [tests/browser/screenshots].`)

	var left []string
	_ = filepath.WalkDir(filepath.Join(dir, "tests/browser"), func(path string, entry os.DirEntry, _ error) error {
		if !entry.IsDir() {
			rel, _ := filepath.Rel(filepath.Join(dir, "tests/browser"), path)
			left = append(left, filepath.ToSlash(rel))
		}
		return nil
	})
	want := []string{"console/.gitignore", "screenshots/.gitignore", "screenshots/home.png", "source/keep.html"}
	if !reflect.DeepEqual(left, want) {
		t.Fatalf("left %v, want %v", left, want)
	}
}

// goRuns records the go commands the dusk command runs.
type goRuns struct {
	mu     sync.Mutex
	args   [][]string
	envs   [][]string
	output string
	code   int
}

func (g *goRuns) run(_ context.Context, _ string, env, args []string, stdout, _ io.Writer) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.args = append(g.args, args)
	g.envs = append(g.envs, env)
	_, _ = io.WriteString(stdout, g.output)

	return g.code, nil
}

func TestDuskRunsTheBrowserTestsAndFailsReRunsTheFailures(t *testing.T) {
	dir := project(t)
	write(t, filepath.Join(dir, ".env.dusk"), "# Dusk's own settings\nAPP_URL=http://shop.test\nMAIL_FROM=\"shop@example.com\"\nexport QUEUE=sync # inline\n")
	write(t, filepath.Join(dir, "tests/browser/screenshots/failure-TestOld-0.png"), "x")
	t.Setenv("CI", "")
	runs := &goRuns{code: 1, output: "--- FAIL: TestLogin (1.2s)\n    --- FAIL: TestLogin/remembered (0.1s)\n--- FAIL: TestCheckout (0.3s)\nFAIL\n"}
	defer dusk.SetRunGo(runs.run)()
	app := console(t, dir)

	app.Command("dusk --browse").AssertExitCode(1).AssertOutputContains("--- FAIL: TestCheckout")
	if want := []string{"test", "-tags", "dusk", "./tests/browser/..."}; !reflect.DeepEqual(runs.args[0], want) {
		t.Fatalf("args %q, want %q", runs.args[0], want)
	}
	for _, want := range []string{"APP_URL=http://shop.test", "MAIL_FROM=shop@example.com", "QUEUE=sync", "DUSK_HEADLESS_DISABLED=1"} {
		if !slices.Contains(runs.envs[0], want) {
			t.Errorf("the environment lacks %s", want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "tests/browser/screenshots/failure-TestOld-0.png")); !os.IsNotExist(err) {
		t.Errorf("the old failure screenshot wasn't purged: %v", err)
	}
	if failures := read(t, filepath.Join(dir, "tests/browser/console/.failures")); failures != "TestLogin\nTestCheckout\n" {
		t.Fatalf("failures %q", failures)
	}

	runs.code, runs.output = 0, "ok\n"
	app.Command("dusk:fails").AssertSuccessful()
	if want := []string{"test", "-tags", "dusk", "-run", "^(TestLogin|TestCheckout)$", "-failfast", "-count=1", "./tests/browser/..."}; !reflect.DeepEqual(runs.args[1], want) {
		t.Fatalf("dusk:fails args %q, want %q", runs.args[1], want)
	}
	if _, err := os.Stat(filepath.Join(dir, "tests/browser/console/.failures")); !os.IsNotExist(err) {
		t.Errorf("a passing run kept the failures: %v", err)
	}
	app.Command("dusk:fails").AssertSuccessful().AssertErrorOutputContains("No failing Dusk tests from the last run.")

	app.Command("dusk --filter Login -- -count=1 ./tests/browser/admin/...").AssertSuccessful()
	if want := []string{"test", "-tags", "dusk", "-run", "Login", "-count=1", "./tests/browser/admin/..."}; !reflect.DeepEqual(runs.args[2], want) {
		t.Fatalf("args %q, want %q", runs.args[2], want)
	}
}

// chromeForTesting is a fake of the Chrome for Testing and ChromeDriver
// download servers, whose archives hold a binary named after their URL.
func chromeForTesting(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var fetched []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		fetched = append(fetched, r.URL.Path)
		mu.Unlock()
		switch {
		case r.URL.Path == "/cft/last-known-good-versions-with-downloads.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"channels": map[string]any{"Stable": map[string]any{"version": "158.0.8127.107"}}})
		case r.URL.Path == "/cft/latest-versions-per-milestone-with-downloads.json":
			milestone := func(version string) map[string]any {
				var downloads []map[string]string
				for _, platform := range []string{"linux64", "linux-arm64", "mac-x64", "mac-arm64", "win32"} {
					downloads = append(downloads, map[string]string{"platform": platform, "url": server.URL + "/zips/" + version + "/" + platform})
				}
				return map[string]any{"version": version, "downloads": map[string]any{"chromedriver": downloads}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"milestones": map[string]any{
				"120": milestone("120.0.6099.109"), "158": milestone("158.0.8127.107"),
			}})
		case r.URL.Path == "/legacy/LATEST_RELEASE_100":
			_, _ = io.WriteString(w, "100.0.4896.60\n")
		case strings.HasPrefix(r.URL.Path, "/zips/") || strings.HasPrefix(r.URL.Path, "/legacy/"):
			_, _ = w.Write(archive(t, strings.Contains(r.URL.Path, "win"), r.URL.Path))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(dusk.SetDownloadURLs(server.URL+"/cft", server.URL+"/legacy"))

	return server, &fetched
}

// archive returns a ChromeDriver zip as Chrome for Testing makes them, with
// the license first, holding content as the binary.
func archive(t *testing.T, windows bool, content string) []byte {
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	name := "chromedriver"
	if windows {
		name += ".exe"
	}
	for file, data := range map[string]string{"chromedriver-dir/LICENSE.chromedriver": "license"} {
		f, _ := w.Create(file)
		_, _ = io.WriteString(f, data)
	}
	_, _ = w.Create("chromedriver-dir/")
	f, err := w.Create("chromedriver-dir/" + name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(f, content)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

func installed(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		files[entry.Name()] = read(t, filepath.Join(dir, entry.Name()))
		if info, _ := entry.Info(); runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s isn't executable", entry.Name())
		}
	}

	return files
}

func TestChromeDriverCommandResolvesVersionsLikeDusk(t *testing.T) {
	chromeForTesting(t)
	app := console(t, project(t))
	current := dusk.ChromeDriverName(dusk.OperatingSystem())
	slug, _ := dusk.ChromeDriverSlug(dusk.OperatingSystem(), "")
	oldSlug, _ := dusk.ChromeDriverSlug(dusk.OperatingSystem(), "100.0.4896.60")

	cases := []struct {
		args, version, binary string
	}{
		{"", "158.0.8127.107", "/zips/158.0.8127.107/" + slug},
		{"120", "120.0.6099.109", "/zips/120.0.6099.109/" + slug},
		{"100", "100.0.4896.60", "/legacy/100.0.4896.60/chromedriver_" + oldSlug + ".zip"},
		{"60", "2.33", "/legacy/2.33/chromedriver_" + oldSlug + ".zip"},
		{"115.0.5790.102", "115.0.5790.102", ""},
	}
	for _, c := range cases {
		dir := t.TempDir()
		result := app.Command("dusk:chrome-driver " + c.args + " --directory " + dir)
		if c.binary == "" {
			result.AssertFailed().AssertErrorOutputContains("could not get the ChromeDriver version")
			continue
		}
		result.AssertSuccessful().AssertErrorOutputContains("ChromeDriver binary successfully installed for version " + c.version + ".")
		if files := installed(t, dir); !reflect.DeepEqual(files, map[string]string{current: c.binary}) {
			t.Errorf("%q installed %v, want %s from %s", c.args, files, current, c.binary)
		}
	}
}

func TestChromeDriverCommandInstallsEveryOS(t *testing.T) {
	chromeForTesting(t)
	app := console(t, project(t))

	dir := t.TempDir()
	app.Command("dusk:chrome-driver --all --directory " + dir).AssertSuccessful().AssertErrorOutputContains("ChromeDriver binaries successfully installed")
	files := installed(t, dir)
	want := map[string]string{
		"chromedriver-linux":     "/zips/158.0.8127.107/linux64",
		"chromedriver-linux-arm": "/zips/158.0.8127.107/linux-arm64",
		"chromedriver-mac":       "/zips/158.0.8127.107/mac-x64",
		"chromedriver-mac-intel": "/zips/158.0.8127.107/mac-x64",
		"chromedriver-mac-arm":   "/zips/158.0.8127.107/mac-arm64",
		"chromedriver-win.exe":   "/zips/158.0.8127.107/win32",
	}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("installed %v", files)
	}

	older := t.TempDir()
	app.Command("dusk:chrome-driver 120 --all --directory " + older).AssertSuccessful()
	if _, ok := installed(t, older)["chromedriver-linux-arm"]; ok {
		t.Error("ChromeDriver for Linux on ARM was installed for a version without one")
	}
}

func TestInstallScaffoldsTheBrowserTests(t *testing.T) {
	chromeForTesting(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("LocalAppData", filepath.Join(home, "AppData"))
	dir := project(t)

	console(t, dir).Command("dusk:install").AssertSuccessful().
		AssertErrorOutputContains("Dusk scaffolding installed successfully.").
		AssertErrorOutputContains("ChromeDriver binary successfully installed")

	for _, file := range []string{"main_test.go", "example_test.go", "pages/page.go", "pages/home_page.go"} {
		parses(t, filepath.Join(dir, "tests/browser", file))
	}
	if main := read(t, filepath.Join(dir, "tests/browser/main_test.go")); !strings.Contains(main, "dusk.Main(m)") || !strings.Contains(main, `"example.com/shop/tests"`) {
		t.Errorf("main_test.go:\n%s", main)
	}
	for _, sub := range []string{"screenshots", "console", "source"} {
		if gitignore := read(t, filepath.Join(dir, "tests/browser", sub, ".gitignore")); gitignore != "*\n!.gitignore\n" {
			t.Errorf("%s/.gitignore is %q", sub, gitignore)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "tests/browser/components")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dusk.ChromeDriverDirectory(), dusk.ChromeDriverName(dusk.OperatingSystem()))); err != nil {
		t.Errorf("ChromeDriver wasn't installed in the cache: %v", err)
	}

	// Without the starter kit's helper, the tests build the application
	// from bootstrap.
	bare := t.TempDir()
	write(t, filepath.Join(bare, "go.mod"), "module app\n")
	console(t, bare).Command("dusk:install").AssertSuccessful()
	if main := read(t, filepath.Join(bare, "tests/browser/main_test.go")); !strings.Contains(main, "bootstrap.Options(), laraveltest.RefreshDatabase, appURL") {
		t.Errorf("main_test.go:\n%s", main)
	}
}
