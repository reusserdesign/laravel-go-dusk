package dusk_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/reusserdesign/laravel-go-dusk"
)

func TestFindChromeDriver(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("DUSK_CHROMEDRIVER", missing)
	if _, err := dusk.FindChromeDriver(); err == nil || !strings.Contains(err.Error(), "invalid path to Chromedriver") {
		t.Fatalf("got %v", err)
	}

	binary := filepath.Join(t.TempDir(), "chromedriver")
	if err := os.WriteFile(binary, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DUSK_CHROMEDRIVER", binary)
	if found, err := dusk.FindChromeDriver(); err != nil || found != binary {
		t.Fatalf("got %q %v", found, err)
	}
}

func TestOperatingSystemHelpers(t *testing.T) {
	cases := map[[2]string]string{
		{dusk.MacArm, ""}:                 "mac-arm64",
		{dusk.MacArm, "106.0.5249.61"}:    "mac_arm64",
		{dusk.MacArm, "105.0.5195.52"}:    "mac64_m1",
		{dusk.MacIntel, "114.0.5735.90"}:  "mac64",
		{dusk.MacIntel, "115.0.5790.102"}: "mac-x64",
		{dusk.Linux, "100.0.4896.60"}:     "linux64",
		{dusk.Windows, "120.0.6099.109"}:  "win32",
	}
	for input, want := range cases {
		if got, err := dusk.ChromeDriverSlug(input[0], input[1]); err != nil || got != want {
			t.Errorf("ChromeDriverSlug(%q, %q) = %q, %v; want %q", input[0], input[1], got, err, want)
		}
	}
	if _, err := dusk.ChromeDriverSlug("beos", ""); err == nil {
		t.Error("an unknown operating system has a slug")
	}
	if commands, err := dusk.ChromeVersionCommands(dusk.Linux); err != nil || len(commands) != 4 {
		t.Errorf("Linux commands %v %v", commands, err)
	}
	if got := dusk.OperatingSystems(); !reflect.DeepEqual(got, []string{"linux", "linux-arm", "mac", "mac-intel", "mac-arm", "win"}) {
		t.Errorf("operating systems %v", got)
	}
	if !slices.Contains(dusk.OperatingSystems(), dusk.OperatingSystem()) {
		t.Errorf("this operating system, %s, isn't one Dusk knows", dusk.OperatingSystem())
	}
}
