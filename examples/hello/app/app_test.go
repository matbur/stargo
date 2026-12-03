package app_test

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/examples/hello/app"
	"github.com/matbur/stargo/route"
	stargotest "github.com/matbur/stargo/testing"
)

func TestPageRendersAndLinksResolve(t *testing.T) {
	t.Parallel()

	application := app.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = application.Close() })

	response := stargotest.NewClient(t, application).
		Get("/").
		AssertStatus(http.StatusOK).
		AssertContains(`id="counter"`, "data-init=", "font-family: system-ui")

	body := response.Text()
	registered := []route.Route{app.Home, app.Live, app.Progress, app.Command}
	tenantHref := app.Tenant.HrefNamed("tenant", "acme", "id", "1")
	if !strings.Contains(body, tenantHref) {
		t.Fatalf("page does not link to the tenant route %q: %q", tenantHref, body)
	}
	resolves := func(href string) bool {
		if href == tenantHref {
			return true
		}
		for _, handle := range registered {
			if href == handle.Href() {
				return true
			}
		}
		return false
	}

	hrefs := regexp.MustCompile(`href="([^"]+)"`).FindAllStringSubmatch(body, -1)
	if len(hrefs) == 0 {
		t.Fatalf("page has no links: %q", body)
	}
	for _, match := range hrefs {
		if !resolves(match[1]) {
			t.Fatalf("href %q does not resolve to a registered route", match[1])
		}
	}
	if !resolves(app.Live.Href()) {
		t.Fatal("live route does not build its own href")
	}
}

func TestTenantHostRoute(t *testing.T) {
	t.Parallel()

	application := app.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = application.Close() })

	request := httptest.NewRequest(http.MethodGet, "/tenant/1", nil)
	request.Host = "acme.example.test"
	recorder := httptest.NewRecorder()
	application.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Body.String(); got != "tenant acme, room 1" {
		t.Fatalf("body = %q, want tenant acme, room 1", got)
	}
}

func TestPageCompressesForBrotliClient(t *testing.T) {
	t.Parallel()

	application := app.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = application.Close() })

	response := stargotest.NewClient(t, application).
		Get("/", stargotest.WithHeader("Accept-Encoding", "br")).
		AssertStatus(http.StatusOK).
		AssertHeader("Content-Encoding", "br").
		AssertHeader("Vary", "Accept-Encoding")

	decoded, err := io.ReadAll(brotli.NewReader(bytes.NewReader(response.Body)))
	if err != nil {
		t.Fatalf("brotli decode error = %v", err)
	}
	if !strings.Contains(string(decoded), `id="counter"`) {
		t.Fatalf("decoded page does not contain the counter: %q", decoded)
	}
}

func TestProgressStreamsChunks(t *testing.T) {
	t.Parallel()

	application := app.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = application.Close() })

	server := httptest.NewServer(application)
	t.Cleanup(server.Close)

	response, err := http.Get(server.URL + app.Progress.Href())
	if err != nil {
		t.Fatalf("GET progress error = %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if got := response.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	reader := bufio.NewReader(response.Body)
	start := time.Now()
	first, err := reader.ReadString('\n')
	firstElapsed := time.Since(start)
	if err != nil {
		t.Fatalf("read first chunk error = %v", err)
	}
	if first != "starting\n" {
		t.Fatalf("first chunk = %q, want starting", first)
	}
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read rest error = %v", err)
	}
	totalElapsed := time.Since(start)
	if !strings.Contains(string(rest), "ready\n") {
		t.Fatalf("rest = %q, want the final chunk", rest)
	}
	if totalElapsed-firstElapsed < 100*time.Millisecond {
		t.Fatalf("all chunks arrived within %v; the response was buffered", totalElapsed)
	}
}

func TestCommandRejectsOversizedSignals(t *testing.T) {
	t.Parallel()

	application := app.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = application.Close() })

	body := bytes.Repeat([]byte("x"), 1<<20+1)
	client := stargotest.NewClient(t, application)
	client.Do(client.Request(
		http.MethodPost,
		app.Command.Href(),
		stargotest.WithBody("application/json", body),
	)).AssertStatus(http.StatusRequestEntityTooLarge)
}

func TestLiveStreamReceivesPublishedPatch(t *testing.T) {
	t.Parallel()

	application := app.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = application.Close() })

	client := stargotest.NewClient(t, application)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream := client.Open(client.Request(http.MethodGet, app.Live.Href()).WithContext(ctx))
	defer stream.Close()

	initial, ok := stream.NextPatch()
	if !ok {
		t.Fatal("NextPatch() returned no initial patch")
	}
	if initial.Kind != stargotest.PatchElements ||
		initial.Selector != "#counter" ||
		initial.Elements != `<div id="counter">0</div>` {
		t.Fatalf("initial patch = %+v", initial)
	}

	client.Do(client.Request(
		http.MethodPost,
		app.Command.Href(),
		stargotest.WithBody("application/json", []byte(`{}`)),
	)).AssertStatus(http.StatusNoContent).AssertHeader("Cache-Control", "no-store")

	updated, ok := stream.NextPatch()
	if !ok {
		t.Fatal("NextPatch() returned no counter patch")
	}
	if updated.Kind != stargotest.PatchElements ||
		updated.Selector != "#counter" ||
		updated.Elements != `<div id="counter">1</div>` {
		t.Fatalf("counter patch = %+v", updated)
	}
}
