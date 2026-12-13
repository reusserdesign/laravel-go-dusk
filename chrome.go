package dusk

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reusserdesign/laravel-go-dusk/webdriver"
)

// ErrNoChromeDriver is returned when no ChromeDriver binary can be found.
var ErrNoChromeDriver = errors.New("dusk: ChromeDriver isn't installed: run `laravel dusk:chrome-driver`, put chromedriver on your PATH, or set DUSK_CHROMEDRIVER or DUSK_DRIVER_URL")

// FindChromeDriver returns the ChromeDriver binary to run: DUSK_CHROMEDRIVER,
// then the one dusk:chrome-driver installed for this operating system, then
// chromedriver on the PATH, then the one in CHROMEWEBDRIVER, which GitHub's
// runners set.
func FindChromeDriver() (string, error) {
	if path := os.Getenv("DUSK_CHROMEDRIVER"); path != "" {
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("invalid path to Chromedriver [%s]: %w", path, err)
		}

		return path, nil
	}
	installed := filepath.Join(ChromeDriverDirectory(), ChromeDriverName(OperatingSystem()))
	if _, err := os.Stat(installed); err == nil {
		return installed, nil
	}
	if path, err := exec.LookPath("chromedriver"); err == nil {
		return path, nil
	}
	if dir := os.Getenv("CHROMEWEBDRIVER"); dir != "" {
		path := filepath.Join(dir, "chromedriver")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}

	return "", ErrNoChromeDriver
}

// ChromeProcess is a running ChromeDriver, as Laravel Dusk's ChromeProcess
// starts one.
type ChromeProcess struct {
	// URL is where the driver listens, such as http://127.0.0.1:9515.
	URL string

	cmd  *exec.Cmd
	done chan struct{}
}

// StartChromeDriver runs the ChromeDriver binary at path (or the one
// [FindChromeDriver] finds when path is "") with arguments, on a free port
// unless arguments pass --port, and waits until it is ready.
func StartChromeDriver(ctx context.Context, path string, arguments ...string) (*ChromeProcess, error) {
	if path == "" {
		found, err := FindChromeDriver()
		if err != nil {
			return nil, err
		}
		path = found
	}

	port := ""
	for _, argument := range arguments {
		if value, ok := strings.CutPrefix(argument, "--port="); ok {
			port = value
		}
	}
	if port == "" {
		free, err := freePort()
		if err != nil {
			return nil, err
		}
		port = strconv.Itoa(free)
		arguments = append(arguments, "--port="+port)
	}

	cmd := exec.Command(path, arguments...)
	cmd.Env = append(os.Environ(), chromeEnvironment()...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("dusk: ChromeDriver didn't start: %w", err)
	}
	process := &ChromeProcess{URL: "http://127.0.0.1:" + port, cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(process.done)
	}()

	client := &webdriver.Client{URL: process.URL}
	deadline := time.Now().Add(20 * time.Second)
	for {
		ready, err := client.Status(ctx)
		if err == nil && ready {
			return process, nil
		}
		select {
		case <-process.done:
			return nil, fmt.Errorf("dusk: ChromeDriver at %s exited before it was ready", path)
		case <-ctx.Done():
			process.Stop()
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			process.Stop()
			return nil, fmt.Errorf("dusk: ChromeDriver at %s wasn't ready after 20 seconds", path)
		}
	}
}

// chromeEnvironment returns the variables ChromeDriver needs: on Linux, a
// display for a headed browser.
func chromeEnvironment() []string {
	switch OperatingSystem() {
	case Linux, LinuxArm:
		if os.Getenv("DISPLAY") == "" {
			return []string{"DISPLAY=:0"}
		}
	}

	return nil
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()

	return listener.Addr().(*net.TCPAddr).Port, nil
}

// Stop stops the driver.
func (p *ChromeProcess) Stop() {
	if p == nil || p.cmd.Process == nil {
		return
	}
	_ = p.cmd.Process.Kill()
	<-p.done
}

// drivers shares one ChromeDriver among the tests of a process that run at
// once, starting it for the first and stopping it after the last.
var drivers struct {
	mu      sync.Mutex
	users   int
	process *ChromeProcess
}

// acquireDriver returns the URL of the shared ChromeDriver, starting it if
// no test is using it, and a function that gives it back.
func acquireDriver(ctx context.Context) (string, func(), error) {
	drivers.mu.Lock()
	defer drivers.mu.Unlock()

	if drivers.process == nil {
		process, err := StartChromeDriver(ctx, "")
		if err != nil {
			return "", nil, err
		}
		drivers.process = process
	}
	drivers.users++

	var once sync.Once
	release := func() {
		once.Do(func() {
			drivers.mu.Lock()
			defer drivers.mu.Unlock()
			drivers.users--
			if drivers.users == 0 {
				drivers.process.Stop()
				drivers.process = nil
			}
		})
	}

	return drivers.process.URL, release, nil
}
