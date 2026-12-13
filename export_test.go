package dusk

import (
	"context"
	"io"
)

// SetRunGo replaces how the dusk command runs go test, until the returned
// function restores it.
func SetRunGo(run func(ctx context.Context, dir string, env, args []string, stdout, stderr io.Writer) (int, error)) func() {
	previous := runGo
	runGo = run

	return func() { runGo = previous }
}

// SetDownloadURLs points dusk:chrome-driver at fake servers, until the
// returned function restores them.
func SetDownloadURLs(chromeForTesting, legacy string) func() {
	previousCFT, previousLegacy := chromeForTestingURL, legacyDriverURL
	chromeForTestingURL, legacyDriverURL = chromeForTesting, legacy

	return func() { chromeForTestingURL, legacyDriverURL = previousCFT, previousLegacy }
}
