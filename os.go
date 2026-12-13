package dusk

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Operating systems Dusk installs ChromeDriver for, by Laravel Dusk's IDs.
const (
	Linux    = "linux"
	LinuxArm = "linux-arm"
	Mac      = "mac"
	MacIntel = "mac-intel"
	MacArm   = "mac-arm"
	Windows  = "win"
)

type platform struct {
	slug     string
	commands []string
}

var macCommands = []string{
	`/Applications/Google\ Chrome\ for\ Testing.app/Contents/MacOS/Google\ Chrome\ for\ Testing --version`,
	`/Applications/Google\ Chrome.app/Contents/MacOS/Google\ Chrome --version`,
}

var linuxCommands = []string{
	"/usr/bin/google-chrome --version",
	"/usr/bin/chromium-browser --version",
	"/usr/bin/chromium --version",
	"/usr/bin/google-chrome-stable --version",
}

var platforms = map[string]platform{
	Linux:    {"linux64", linuxCommands},
	LinuxArm: {"linux-arm64", linuxCommands},
	Mac:      {"mac-x64", macCommands},
	MacIntel: {"mac-x64", macCommands},
	MacArm:   {"mac-arm64", macCommands},
	Windows:  {"win32", []string{`reg query "HKEY_CURRENT_USER\Software\Google\Chrome\BLBeacon" /v version`}},
}

// OperatingSystems returns the IDs of every operating system ChromeDriver
// can be installed for, in Laravel Dusk's order.
func OperatingSystems() []string {
	return []string{Linux, LinuxArm, Mac, MacIntel, MacArm, Windows}
}

// OperatingSystem returns the ID of the operating system this process runs
// on, such as mac-arm or linux.
func OperatingSystem() string {
	return operatingSystem(runtime.GOOS, runtime.GOARCH)
}

func operatingSystem(goos, goarch string) string {
	switch {
	case goos == "windows":
		return Windows
	case goos == "darwin" && goarch == "arm64":
		return MacArm
	case goos == "darwin" && goarch == "amd64":
		return MacIntel
	case goos == "darwin":
		return Mac
	case goarch == "arm64":
		return LinuxArm
	}

	return Linux
}

// ChromeVersionCommands returns the shell commands that print the installed
// Chrome's version on the operating system os.
func ChromeVersionCommands(os string) ([]string, error) {
	p, ok := platforms[os]
	if !ok {
		return nil, fmt.Errorf("unable to find commands for Operating System [%s]", os)
	}

	return p.commands, nil
}

// ChromeDriverSlug returns the platform name of ChromeDriver's downloads for
// the operating system os, such as mac-arm64. Before Chrome 115, ChromeDriver
// named the Mac builds differently, so a version below 115 picks the old
// name; version "" means the newest.
func ChromeDriverSlug(os, version string) (string, error) {
	p, ok := platforms[os]
	if !ok {
		return "", fmt.Errorf("unable to find ChromeDriver slug for Operating System [%s]", os)
	}
	if version != "" && compareVersions(version, "115.0") < 0 {
		switch p.slug {
		case "mac-arm64":
			if compareVersions(version, "106.0.5249") < 0 {
				return "mac64_m1", nil
			}

			return "mac_arm64", nil
		case "mac-x64":
			return "mac64", nil
		}
	}

	return p.slug, nil
}

// compareVersions compares dotted versions as PHP's version_compare does for
// plain numbers: -1, 0, or 1.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		} else {
			return -1
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		} else {
			return 1
		}
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	}

	return 0
}

// ChromeDriverName returns the file name ChromeDriver is installed under for
// the operating system os, such as chromedriver-mac-arm.
func ChromeDriverName(os string) string {
	if os == Windows {
		return "chromedriver-win.exe"
	}

	return "chromedriver-" + os
}

// ChromeDriverDirectory returns the directory dusk:chrome-driver installs
// ChromeDriver in: laravel-dusk in the user's cache directory, which
// Laravel for Rust's Dusk shares.
func ChromeDriverDirectory() string {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}

	return filepath.Join(cache, "laravel-dusk")
}
