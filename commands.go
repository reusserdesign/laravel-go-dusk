package dusk

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/str"
)

// Commands returns Dusk's console commands, which take Laravel Dusk's
// names. [Register] adds them.
func Commands() []laravel.Command {
	return []laravel.Command{
		&DuskCommand{}, &DuskFailsCommand{}, &InstallCommand{}, &ChromeDriverCommand{}, &MakeCommand{}, &PageCommand{}, &ComponentCommand{}, &PurgeCommand{},
	}
}

// Where browser tests and what they save go, beneath the application's root.
const (
	testsDir       = "tests/browser"
	screenshotsDir = testsDir + "/screenshots"
	consoleDir     = testsDir + "/console"
	sourceDir      = testsDir + "/source"
	failuresFile   = consoleDir + "/.failures"
)

func basePath(ctx context.Context) string {
	return config.From(ctx).App.BasePath
}

// runGo runs the go command in dir, so tests can replace it.
var runGo = func(ctx context.Context, dir string, env, args []string, stdout, stderr io.Writer) (int, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 1, err
	}

	return 0, nil
}

// DuskCommand is the dusk command, which runs the browser tests: go test with the
// dusk build tag on tests/browser, or the packages given. Like Laravel
// Dusk's, it first deletes the failure screenshots, console logs, and page
// sources of the last run, and loads .env.dusk.{APP_ENV} or .env.dusk.
type DuskCommand struct {
	browse     bool
	withoutTTY bool
	filter     string
}

func (*DuskCommand) Name() string        { return "dusk" }
func (*DuskCommand) Description() string { return "Run the Dusk tests for the application" }

func (c *DuskCommand) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.browse, "browse", false, "Open a browser instead of using headless mode")
	f.BoolVar(&c.withoutTTY, "without-tty", false, "Disable output to TTY")
	f.StringVar(&c.filter, "filter", "", "Run only the tests whose names match this `regexp`, as go test -run does")
}

func (*DuskCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        "ARGS",
		Description: "Packages and go test flags, after --, such as -- -count=1 ./tests/browser/...",
		Many:        true,
	}}
}

func (c *DuskCommand) Run(ctx context.Context, out *console.Console) error {
	return c.run(ctx, out, nil)
}

// run runs go test with extra arguments.
func (c *DuskCommand) run(ctx context.Context, out *console.Console, extra []string) error {
	root := basePath(ctx)
	purge(root, nil)

	args := []string{"test", "-tags", "dusk"}
	if c.filter != "" {
		args = append(args, "-run", c.filter)
	}
	args = append(args, extra...)
	args = append(args, out.Args...)
	if !hasPackage(append(extra, out.Args...)) {
		args = append(args, "./"+testsDir+"/...")
	}

	env := os.Environ()
	env = append(env, duskEnvironment(root, string(config.From(ctx).App.Env))...)
	if c.browse && os.Getenv("CI") == "" {
		env = append(env, "DUSK_HEADLESS_DISABLED=1")
	}

	var output bytes.Buffer
	code, err := runGo(ctx, root, env, args, io.MultiWriter(out.Stdout(), &output), out.Stderr())
	if err != nil {
		return err
	}
	recordFailures(root, output.Bytes())
	if code != 0 {
		return &console.ExitError{Code: code}
	}

	return nil
}

// hasPackage reports whether args name a package to test.
func hasPackage(args []string) bool {
	for i, arg := range args {
		if arg == "-args" {
			return false
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		// A value of a flag such as -run isn't a package.
		if i > 0 && slices.Contains([]string{"-run", "-skip", "-count", "-timeout", "-parallel", "-tags", "-coverprofile", "-p"}, args[i-1]) {
			continue
		}
		if arg == "." || strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../") || strings.Contains(arg, "/") {
			return true
		}
	}

	return false
}

// duskEnvironment returns the variables of .env.dusk.{env}, or .env.dusk,
// for the tests' process. Laravel Dusk swaps them in for .env; here they
// take precedence the way the process environment takes precedence over
// .env, without touching it.
func duskEnvironment(root, env string) []string {
	for _, name := range []string{".env.dusk." + env, ".env.dusk"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue
		}

		return parseDotenv(data)
	}

	return nil
}

// parseDotenv reads KEY=value lines, skipping comments and blank lines and
// unquoting quoted values.
func parseDotenv(data []byte) []string {
	var vars []string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' && value[len(value)-1] == '"' || value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		} else if comment := strings.Index(value, " #"); comment >= 0 {
			value = strings.TrimSpace(value[:comment])
		}
		vars = append(vars, key+"="+value)
	}

	return vars
}

var failedTest = regexp.MustCompile(`(?m)^\s*--- FAIL: (\S+)`)

// recordFailures keeps the names of the top-level tests that failed, for
// dusk:fails.
func recordFailures(root string, output []byte) {
	var names []string
	for _, match := range failedTest.FindAllSubmatch(output, -1) {
		name, _, _ := strings.Cut(string(match[1]), "/")
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	path := filepath.Join(root, failuresFile)
	if len(names) == 0 {
		_ = os.Remove(path)
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(strings.Join(names, "\n")+"\n"), 0o644)
}

// DuskFailsCommand is dusk:fails, which runs the tests that failed in the last run of
// dusk, stopping at the first failure.
type DuskFailsCommand struct {
	DuskCommand
}

func (*DuskFailsCommand) Name() string { return "dusk:fails" }
func (*DuskFailsCommand) Description() string {
	return "Run the failing Dusk tests from the last run and stop on failure"
}

func (c *DuskFailsCommand) Run(ctx context.Context, out *console.Console) error {
	data, err := os.ReadFile(filepath.Join(basePath(ctx), failuresFile))
	names := strings.Fields(string(data))
	if err != nil || len(names) == 0 {
		out.Info("No failing Dusk tests from the last run.")
		return nil
	}
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = regexp.QuoteMeta(name)
	}
	c.filter = "^(" + strings.Join(quoted, "|") + ")$"

	return c.DuskCommand.run(ctx, out, []string{"-failfast", "-count=1"})
}

// PurgeCommand is dusk:purge, which deletes the failure screenshots, console logs,
// and page sources.
type PurgeCommand struct{}

func (*PurgeCommand) Name() string        { return "dusk:purge" }
func (*PurgeCommand) Description() string { return "Purge dusk test debugging files" }

func (*PurgeCommand) Run(ctx context.Context, out *console.Console) error {
	purge(basePath(ctx), out)

	return nil
}

// purge deletes what the last run saved, reporting it on out unless out is
// nil.
func purge(root string, out *console.Console) {
	for _, target := range []struct{ dir, pattern string }{
		{screenshotsDir, "failure-*"},
		{consoleDir, "*.log"},
		{sourceDir, "*.txt"},
	} {
		dir := filepath.Join(root, target.dir)
		if _, err := os.Stat(dir); err != nil {
			if out != nil {
				out.Debugf("Unable to purge missing directory [%s].", target.dir)
			}
			continue
		}
		_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if matched, _ := filepath.Match(target.pattern, entry.Name()); matched {
				_ = os.Remove(path)
			}
			return nil
		})
		if out != nil {
			out.Infof("Purged %q from [%s].", target.pattern, target.dir)
		}
	}
}

// InstallCommand is dusk:install, which scaffolds tests/browser, its pages, and
// its debugging directories, then installs ChromeDriver.
type InstallCommand struct {
	proxy       string
	sslNoVerify bool
}

func (*InstallCommand) Name() string        { return "dusk:install" }
func (*InstallCommand) Description() string { return "Install Dusk into the application" }

func (c *InstallCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.proxy, "proxy", "", "The proxy to download the binary through (example: \"tcp://127.0.0.1:9000\")")
	f.BoolVar(&c.sslNoVerify, "ssl-no-verify", false, "Bypass SSL certificate verification when installing through a proxy")
}

func (c *InstallCommand) Run(ctx context.Context, out *console.Console) error {
	root := basePath(ctx)
	module, err := modulePath(root)
	if err != nil {
		return err
	}

	for _, dir := range []string{"pages", "components"} {
		if err := os.MkdirAll(filepath.Join(root, testsDir, dir), 0o755); err != nil {
			return err
		}
	}
	for _, dir := range []string{screenshotsDir, consoleDir, sourceDir} {
		if _, err := os.Stat(filepath.Join(root, dir)); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, dir, ".gitignore"), []byte("*\n!.gitignore\n"), 0o644); err != nil {
			return err
		}
	}

	files := map[string][]byte{
		testsDir + "/main_test.go":       mainTestStub(module, hasTestsHelper(root)),
		testsDir + "/example_test.go":    exampleTestStub(),
		testsDir + "/pages/page.go":      basePageStub(),
		testsDir + "/pages/home_page.go": homePageStub(),
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := createFile(filepath.Join(root, name), files[name]); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	out.Success("Dusk scaffolding installed successfully.")

	out.Step("Downloading ChromeDriver binaries...")
	driver := &ChromeDriverCommand{proxy: c.proxy, sslNoVerify: c.sslNoVerify}

	return driver.install(ctx, out, "")
}

// modulePath returns the module path in root's go.mod, such as app.
func modulePath(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("dusk needs the application's go.mod: %w", err)
	}
	for line := range strings.Lines(string(data)) {
		if module, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(module), `"`), nil
		}
	}

	return "", errors.New("dusk: the application's go.mod names no module")
}

// hasTestsHelper reports whether the application has the tests.New helper
// of Laravel for Go's starter kits.
func hasTestsHelper(root string) bool {
	data, err := os.ReadFile(filepath.Join(root, "tests", "tests.go"))

	return err == nil && bytes.Contains(data, []byte("func New("))
}

// createFile writes data to a new file at path, creating its directory. Its
// error matches [fs.ErrExist] when there's a file at path already.
func createFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(data)

	return errors.Join(err, file.Close())
}

// gofmt formats generated source, which always parses.
func gofmt(source string) []byte {
	formatted, err := format.Source([]byte(source))
	if err != nil {
		panic("dusk: a stub doesn't parse: " + err.Error() + "\n" + source)
	}

	return formatted
}

// buildCall returns the statement that builds the test's application with
// APP_URL set: through the starter kits' tests.New, or else bootstrap.
func buildCall(helper bool) string {
	if helper {
		return `return tests.New(t, appURL)`
	}

	return `return laraveltest.New(t, bootstrap.Options(), laraveltest.RefreshDatabase, appURL)`
}

func helperImport(module string, helper bool) string {
	if helper {
		return `"` + module + `/tests"`
	}

	return `"` + module + `/bootstrap"`
}

func mainTestStub(module string, helper bool) []byte {
	build, imports := buildCall(helper), helperImport(module, helper)

	return gofmt(`//go:build dusk

package browser_test

import (
	"testing"

	"github.com/reusserdesign/laravel-go-dusk"
	"go.laravel.com/laraveltest"

	` + imports + `
)

// TestMain runs the browser tests with one ChromeDriver for all of them.
func TestMain(m *testing.M) {
	dusk.Main(m)
}

// newDusk opens the browsers of a test, on the application it serves.
func newDusk(t *testing.T) *dusk.Dusk {
	return dusk.New(t, dusk.Serve(func(appURL laraveltest.Option) *laraveltest.Client {
		` + build + `
	}))
}
`)
}

func exampleTestStub() []byte {
	return gofmt(`//go:build dusk

package browser_test

import (
	"testing"

	"github.com/reusserdesign/laravel-go-dusk"
)

// TestBasicExample is a basic browser test example.
func TestBasicExample(t *testing.T) {
	newDusk(t).Browse(func(b *dusk.Browser) {
		b.Visit("/").AssertSee("Laravel")
	})
}
`)
}

func basePageStub() []byte {
	return gofmt(`// Package pages holds the pages of the browser tests.
package pages

// Page is embedded by every page, for the element shortcuts the whole site
// shares.
type Page struct{}

// SiteElements returns the global element shortcuts for the site.
func (Page) SiteElements() map[string]string {
	return map[string]string{
		"@element": "#selector",
	}
}
`)
}

func homePageStub() []byte {
	return gofmt(`package pages

import "github.com/reusserdesign/laravel-go-dusk"

// HomePage is the application's home page.
type HomePage struct {
	Page
}

// URL returns the URL for the page.
func (HomePage) URL() string {
	return "/"
}

// Assert asserts that the browser is on the page.
func (HomePage) Assert(b *dusk.Browser) {
	//
}

// Elements returns the element shortcuts for the page.
func (HomePage) Elements() map[string]string {
	return map[string]string{
		"@element": "#selector",
	}
}
`)
}

var typeName = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

// splitName splits a generator's name argument, such as Admin/Dashboard,
// into its directories and a type name.
func splitName(name string) (dirs []string, typ string, err error) {
	parts := strings.Split(strings.Trim(strings.ReplaceAll(name, `\`, "/"), "/"), "/")
	typ = parts[len(parts)-1]
	if typ != "" {
		typ = strings.ToUpper(typ[:1]) + typ[1:]
	}
	if !typeName.MatchString(typ) {
		return nil, "", fmt.Errorf("the name `%s` needs to start with a letter and have only letters and digits", name)
	}
	for _, dir := range parts[:len(parts)-1] {
		dirs = append(dirs, str.Snake(dir))
	}

	return dirs, typ, nil
}

// generated writes a generator's file, refusing to replace one.
func generated(out *console.Console, root, path string, data []byte, kind string) error {
	err := createFile(filepath.Join(root, path), data)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists", kind)
	}
	if err != nil {
		return err
	}
	out.Successf("%s [%s] created successfully.", kind, path)

	return nil
}

func nameArgument() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "The name of the class", Required: true}}
}

// MakeCommand is dusk:make, which creates a browser test in tests/browser.
type MakeCommand struct{}

func (*MakeCommand) Name() string                  { return "dusk:make" }
func (*MakeCommand) Description() string           { return "Create a new Dusk test class" }
func (*MakeCommand) Arguments() []laravel.Argument { return nameArgument() }

func (*MakeCommand) Run(ctx context.Context, out *console.Console) error {
	dirs, typ, err := splitName(out.Args[0])
	if err != nil {
		return err
	}
	typ = strings.TrimSuffix(typ, "Test")
	file := filepath.ToSlash(filepath.Join(append([]string{testsDir}, append(dirs, str.Snake(typ)+"_test.go")...)...))
	root := basePath(ctx)
	pkg, open, imports := "browser_test", "newDusk(t)", ""
	if len(dirs) > 0 {
		// newDusk is in tests/browser's package, so a test in another
		// package serves the application itself.
		module, err := modulePath(root)
		if err != nil {
			return err
		}
		pkg = dirs[len(dirs)-1] + "_test"
		open = "dusk.New(t, dusk.Serve(func(appURL laraveltest.Option) *laraveltest.Client {\n" + buildCall(hasTestsHelper(root)) + "\n}))"
		imports = "\n\t\"go.laravel.com/laraveltest\"\n\n\t" + helperImport(module, hasTestsHelper(root))
	}

	return generated(out, root, file, testStub(pkg, typ, open, imports), "Test")
}

func testStub(pkg, typ, open, imports string) []byte {

	return gofmt(`//go:build dusk

package ` + pkg + `

import (
	"testing"

	"github.com/reusserdesign/laravel-go-dusk"` + imports + `
)

// Test` + typ + ` is a Dusk test example.
func Test` + typ + `(t *testing.T) {
	` + open + `.Browse(func(b *dusk.Browser) {
		b.Visit("/").AssertSee("Laravel")
	})
}
`)
}

// PageCommand is dusk:page, which creates a page in tests/browser/pages.
type PageCommand struct{}

func (*PageCommand) Name() string                  { return "dusk:page" }
func (*PageCommand) Description() string           { return "Create a new Dusk page class" }
func (*PageCommand) Arguments() []laravel.Argument { return nameArgument() }

func (*PageCommand) Run(ctx context.Context, out *console.Console) error {
	root := basePath(ctx)
	dirs, typ, err := splitName(out.Args[0])
	if err != nil {
		return err
	}

	pkg, embed, imports := "pages", "Page", ""
	_, baseErr := os.Stat(filepath.Join(root, testsDir, "pages", "page.go"))
	if len(dirs) > 0 {
		pkg = dirs[len(dirs)-1]
		embed = ""
		if baseErr == nil {
			module, err := modulePath(root)
			if err != nil {
				return err
			}
			embed = "pages.Page"
			imports = "\n\t\"" + module + "/" + testsDir + "/pages\""
		}
	} else if baseErr != nil {
		embed = ""
	}

	file := filepath.ToSlash(filepath.Join(append([]string{testsDir, "pages"}, append(dirs, str.Snake(typ)+".go")...)...))

	return generated(out, root, file, pageStub(pkg, typ, embed, imports), "Page")
}

func pageStub(pkg, typ, embed, imports string) []byte {
	body := ""
	if embed != "" {
		body = "\n\t" + embed + "\n"
	}

	return gofmt(`package ` + pkg + `

import (
	"github.com/reusserdesign/laravel-go-dusk"` + imports + `
)

// ` + typ + ` is a page of the application.
type ` + typ + ` struct {` + body + `}

// URL returns the URL for the page.
func (` + typ + `) URL() string {
	return "/"
}

// Assert asserts that the browser is on the page.
func (p ` + typ + `) Assert(b *dusk.Browser) {
	b.AssertPathIs(p.URL())
}

// Elements returns the element shortcuts for the page.
func (` + typ + `) Elements() map[string]string {
	return map[string]string{
		"@element": "#selector",
	}
}
`)
}

// ComponentCommand is dusk:component, which creates a component in
// tests/browser/components.
type ComponentCommand struct{}

func (*ComponentCommand) Name() string                  { return "dusk:component" }
func (*ComponentCommand) Description() string           { return "Create a new Dusk component class" }
func (*ComponentCommand) Arguments() []laravel.Argument { return nameArgument() }

func (*ComponentCommand) Run(ctx context.Context, out *console.Console) error {
	dirs, typ, err := splitName(out.Args[0])
	if err != nil {
		return err
	}
	pkg := "components"
	if len(dirs) > 0 {
		pkg = dirs[len(dirs)-1]
	}
	file := filepath.ToSlash(filepath.Join(append([]string{testsDir, "components"}, append(dirs, str.Snake(typ)+".go")...)...))

	return generated(out, basePath(ctx), file, componentStub(pkg, typ), "Component")
}

func componentStub(pkg, typ string) []byte {
	return gofmt(`package ` + pkg + `

import "github.com/reusserdesign/laravel-go-dusk"

// ` + typ + ` is a component that appears on the application's pages.
type ` + typ + ` struct{}

// Selector returns the root selector for the component.
func (` + typ + `) Selector() string {
	return "#selector"
}

// Assert asserts that the browser page contains the component.
func (c ` + typ + `) Assert(b *dusk.Browser) {
	b.AssertVisible(c.Selector())
}

// Elements returns the element shortcuts for the component.
func (` + typ + `) Elements() map[string]string {
	return map[string]string{
		"@element": "#selector",
	}
}
`)
}
