package dusk

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// Where dusk:chrome-driver looks up and downloads ChromeDriver, so tests can
// point it at a fake.
var (
	chromeForTestingURL = "https://googlechromelabs.github.io/chrome-for-testing"
	legacyDriverURL     = "https://chromedriver.storage.googleapis.com"
)

// legacyVersions are the ChromeDriver releases for Chrome before 70.
var legacyVersions = map[int]string{
	43: "2.20", 44: "2.20", 45: "2.20",
	46: "2.21", 47: "2.21", 48: "2.21",
	49: "2.22", 50: "2.22",
	51: "2.23", 52: "2.24", 53: "2.26", 54: "2.27", 55: "2.28",
	56: "2.29", 57: "2.29",
	58: "2.31", 59: "2.32", 60: "2.33", 61: "2.34", 62: "2.35", 63: "2.36", 64: "2.37", 65: "2.38",
	66: "2.40", 67: "2.41", 68: "2.42", 69: "2.44",
}

// ChromeDriverCommand is dusk:chrome-driver, which installs the ChromeDriver
// for a version of Chrome, the installed one with --detect, or the latest
// stable one, in [ChromeDriverDirectory], where [FindChromeDriver] looks.
type ChromeDriverCommand struct {
	all         bool
	detect      bool
	proxy       string
	sslNoVerify bool
	directory   string
}

func (*ChromeDriverCommand) Name() string        { return "dusk:chrome-driver" }
func (*ChromeDriverCommand) Description() string { return "Install the ChromeDriver binary" }

func (c *ChromeDriverCommand) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.all, "all", false, "Install a ChromeDriver binary for every OS")
	f.BoolVar(&c.detect, "detect", false, "Detect the installed Chrome / Chromium version")
	f.StringVar(&c.proxy, "proxy", "", "The proxy to download the binary through (example: \"tcp://127.0.0.1:9000\")")
	f.BoolVar(&c.sslNoVerify, "ssl-no-verify", false, "Bypass SSL certificate verification when installing through a proxy")
	f.StringVar(&c.directory, "directory", "", "The `directory` to install ChromeDriver in, instead of the user's cache")
}

func (*ChromeDriverCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "VERSION", Description: "The Chrome version, such as 120, or ChromeDriver's full version"}}
}

func (c *ChromeDriverCommand) Run(ctx context.Context, out *console.Console) error {
	version := ""
	if len(out.Args) > 0 {
		version = out.Args[0]
	}

	return c.install(ctx, out, version)
}

// install installs ChromeDriver for version.
func (c *ChromeDriverCommand) install(ctx context.Context, out *console.Console, version string) error {
	version, err := c.version(ctx, out, version)
	if err != nil {
		return err
	}
	directory := c.directory
	if directory == "" {
		directory = ChromeDriverDirectory()
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}

	current := OperatingSystem()
	for _, system := range OperatingSystems() {
		if !c.all && system != current {
			continue
		}
		if c.all && system == LinuxArm && compareVersions(version, "153.0") < 0 {
			continue
		}
		archive, err := c.download(ctx, version, system)
		if err != nil {
			return err
		}
		if err := extract(archive, directory, system); err != nil {
			return err
		}
	}

	kind := "binary"
	if c.all {
		kind = "binaries"
	}
	out.Successf("ChromeDriver %s successfully installed for version %s.", kind, version)

	return nil
}

// version resolves the ChromeDriver version to install for version: the
// installed Chrome's with --detect, the latest stable when there's none, a
// full version as it is, and a Chrome milestone's otherwise.
func (c *ChromeDriverCommand) version(ctx context.Context, out *console.Console, version string) (string, error) {
	if c.detect {
		version = detectChromeVersion(ctx, OperatingSystem())
		if version == "" {
			out.Error("Chrome version could not be detected.")
		}
	}
	if version == "" {
		return c.latestVersion(ctx)
	}
	milestone, err := strconv.Atoi(version)
	if err != nil {
		return version, nil
	}

	switch {
	case milestone < 70:
		legacy, ok := legacyVersions[milestone]
		if !ok {
			return "", fmt.Errorf("could not determine the ChromeDriver version for Chrome %d", milestone)
		}

		return legacy, nil
	case milestone < 115:
		body, err := c.get(ctx, fmt.Sprintf("%s/LATEST_RELEASE_%d", legacyDriverURL, milestone))
		if err != nil {
			return "", err
		}

		return strings.TrimSpace(string(body)), nil
	}

	milestones, err := c.milestones(ctx)
	if err != nil {
		return "", err
	}
	found, ok := milestones.Milestones[strconv.Itoa(milestone)]
	if !ok || found.Version == "" {
		return "", errors.New("could not determine the ChromeDriver version")
	}

	return found.Version, nil
}

func (c *ChromeDriverCommand) latestVersion(ctx context.Context) (string, error) {
	body, err := c.get(ctx, chromeForTestingURL+"/last-known-good-versions-with-downloads.json")
	if err != nil {
		return "", err
	}
	var versions struct {
		Channels map[string]struct {
			Version string `json:"version"`
		} `json:"channels"`
	}
	if err := json.Unmarshal(body, &versions); err != nil || versions.Channels["Stable"].Version == "" {
		return "", errors.New("could not get the latest ChromeDriver version")
	}

	return versions.Channels["Stable"].Version, nil
}

// milestones are Chrome for Testing's latest versions per milestone.
type milestones struct {
	Milestones map[string]struct {
		Version   string `json:"version"`
		Downloads struct {
			ChromeDriver []struct {
				Platform string `json:"platform"`
				URL      string `json:"url"`
			} `json:"chromedriver"`
		} `json:"downloads"`
	} `json:"milestones"`
}

func (c *ChromeDriverCommand) milestones(ctx context.Context) (*milestones, error) {
	body, err := c.get(ctx, chromeForTestingURL+"/latest-versions-per-milestone-with-downloads.json")
	if err != nil {
		return nil, err
	}
	var parsed milestones
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("the ChromeDriver versions couldn't be read: %w", err)
	}

	return &parsed, nil
}

// downloadURL returns where ChromeDriver version for os is.
func (c *ChromeDriverCommand) downloadURL(ctx context.Context, version, system string) (string, error) {
	slug, err := ChromeDriverSlug(system, version)
	if err != nil {
		return "", err
	}
	if compareVersions(version, "115.0") < 0 {
		return fmt.Sprintf("%s/%s/chromedriver_%s.zip", legacyDriverURL, version, slug), nil
	}

	major, _, _ := strings.Cut(version, ".")
	versions, err := c.milestones(ctx)
	if err != nil {
		return "", err
	}
	for _, download := range versions.Milestones[major].Downloads.ChromeDriver {
		if download.Platform == slug {
			return download.URL, nil
		}
	}

	return "", errors.New("could not get the ChromeDriver version")
}

func (c *ChromeDriverCommand) download(ctx context.Context, version, system string) ([]byte, error) {
	url, err := c.downloadURL(ctx, version, system)
	if err != nil {
		return nil, err
	}
	archive, err := c.get(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("unable to download ChromeDriver from [%s]: %w", url, err)
	}

	return archive, nil
}

// extract writes the ChromeDriver binary in archive to directory as
// chromedriver-{system}.
func extract(archive []byte, directory, system string) error {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("could not extract the ChromeDriver binary: %w", err)
	}
	for _, file := range reader.File {
		base := path.Base(strings.ReplaceAll(file.Name, `\`, "/"))
		if file.FileInfo().IsDir() || !strings.HasPrefix(base, "chromedriver") {
			continue
		}
		source, err := file.Open()
		if err != nil {
			return err
		}
		binary, err := io.ReadAll(source)
		_ = source.Close()
		if err != nil {
			return err
		}
		name := strings.Replace(base, "chromedriver", "chromedriver-"+system, 1)
		target := filepath.Join(directory, name)
		temporary := fmt.Sprintf("%s.%d.tmp", target, os.Getpid())
		if err := writeExecutable(temporary, binary); err != nil {
			return err
		}

		return os.Rename(temporary, target)
	}

	return errors.New("could not extract the ChromeDriver binary")
}

func writeExecutable(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o755); err != nil {
		return err
	}

	return os.Chmod(path, 0o755)
}

// get fetches url through the proxy, if any.
func (c *ChromeDriverCommand) get(ctx context.Context, link string) ([]byte, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if c.proxy != "" {
		proxy, err := url.Parse(strings.Replace(c.proxy, "tcp://", "http://", 1))
		if err != nil {
			return nil, fmt.Errorf("the proxy %q isn't a URL: %w", c.proxy, err)
		}
		transport.Proxy = http.ProxyURL(proxy)
	}
	if c.sslNoVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // The user asked for it.
	}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Minute}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, fmt.Errorf("unable to fetch contents from [%s]: %s", link, response.Status)
	}

	return io.ReadAll(response.Body)
}

var chromeVersion = regexp.MustCompile(`(\d+)(\.\d+){3}`)

// detectChromeVersion returns the installed Chrome's major version, or ""
// when no command finds it.
func detectChromeVersion(ctx context.Context, system string) string {
	commands, err := ChromeVersionCommands(system)
	if err != nil {
		return ""
	}
	for _, command := range commands {
		output, _ := shell(ctx, command).Output()
		if match := chromeVersion.FindSubmatch(output); match != nil {
			return string(match[1])
		}
	}

	return ""
}

func shell(ctx context.Context, command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "cmd", "/C", command)
	}

	return exec.CommandContext(ctx, "sh", "-c", command)
}
