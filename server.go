package dusk

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/urls"
	"go.laravel.com/webtest"
)

// grace is how long a finished test waits for the page's last requests.
const grace = 2 * time.Second

// server puts a test's application on a port, so the browser and the test
// share one database transaction, clock, and set of fakes. Each request goes
// through the test's client with a cookie jar of its own, so the browser's
// cookies are the only ones the application sees.
type server struct {
	url  string
	root string // Where the application's own links start: APP_URL.

	client *webtest.Client

	mu     sync.Mutex
	errors []string
}

// listen opens the port the application is served on.
func listen(t testing.TB) net.Listener {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("dusk: the application couldn't be served: %v", err)
	}

	return listener
}

// serve serves client's application on listener until the test ends.
func serve(t testing.TB, listener net.Listener, client *laraveltest.Client) *server {
	s := &server{
		url:    "http://" + listener.Addr().String(),
		root:   strings.TrimRight(urls.To(client.Context(), "/"), "/"),
		client: client.Client,
	}
	stopping, stop := context.WithCancel(context.Background())
	httpServer := &http.Server{Handler: s.handler(stopping), ReadHeaderTimeout: time.Minute}
	go func() { _ = httpServer.Serve(listener) }()

	// Cleanups run last first, so this one finishes before the application
	// closes.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), grace)
		defer cancel()
		if httpServer.Shutdown(ctx) != nil {
			stop()
		}
		stop()
		_ = httpServer.Close()
	})

	return s
}

// local returns what follows root in one of the application's own links,
// such as the one Route gives, or link itself for any other.
func (s *server) local(link string) string {
	if s.root == s.url {
		return link
	}
	rest, found := strings.CutPrefix(link, s.root)
	if !found || rest != "" && !strings.ContainsAny(rest[:1], "/?#") {
		return link
	}

	return s.url + "/" + strings.TrimPrefix(rest, "/")
}

func (s *server) handler(stopping context.Context) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A browser drops requests when it leaves a page. Cancelling them
		// would break the database transaction the rest of the test uses,
		// so they run to the end.
		ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
		defer cancel()
		defer context.AfterFunc(stopping, cancel)()

		res := s.client.NewBrowser().WithoutRedirects().Do(r.WithContext(ctx))
		s.remember(r, res)
		if location := res.Header.Get("Location"); location != "" {
			res.Header.Set("Location", s.local(location))
		}

		for key, values := range res.Header {
			w.Header()[key] = values
		}
		w.WriteHeader(res.Status)
		_, _ = io.WriteString(w, res.Body)
	})
}

// remember keeps what went wrong on the server, to show beside a step that
// fails because of it.
func (s *server) remember(r *http.Request, res *webtest.Response) {
	if res.Status < http.StatusInternalServerError {
		return
	}
	reason := http.StatusText(res.Status)
	if res.Cause != nil {
		reason = strings.TrimSpace(res.Cause.Error())
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.errors = append(s.errors, r.Method+" "+r.URL.Path+": "+reason)
}

func (s *server) problems() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.errors...)
}
