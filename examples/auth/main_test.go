package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/session"
	stargotest "github.com/matbur/stargo/testing"
)

const testPassword = "stargo-demo"

var tokenPattern = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)

func newTestClient(t *testing.T, opts ...stargotest.Option) *stargotest.Client {
	t.Helper()
	app, err := newApp(testPassword, session.NewMemoryStore(), stargo.WithTracer(nil))
	if err != nil {
		t.Fatalf("newApp() error = %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return stargotest.NewClient(t, app, opts...)
}

func tokenFrom(t *testing.T, body string) string {
	t.Helper()
	match := tokenPattern.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no CSRF token in %q", body)
	}
	return match[1]
}

func loginToken(t *testing.T, client *stargotest.Client) string {
	t.Helper()
	return tokenFrom(t, client.Get("/login").AssertStatus(http.StatusOK).Text())
}

func credentials(password, token string) url.Values {
	return url.Values{
		"username":   {demoUsername},
		"password":   {password},
		"csrf_token": {token},
	}
}

func TestProtectedPageRedirectsToLogin(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, stargotest.WithoutRedirects())
	client.Get("/").
		AssertStatus(http.StatusSeeOther).
		AssertHeader("Location", "/login")

	client.Get("/login").
		AssertStatus(http.StatusOK).
		AssertContains("Sign in", `name="username"`, `name="password"`, `name="csrf_token"`)
}

func TestWrongPasswordStaysOnLogin(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := loginToken(t, client)
	client.PostForm("/login", credentials("wrong", token)).
		AssertStatus(http.StatusOK).
		AssertContains("Invalid username or password.")
}

func TestUnsafeRequestWithoutTokenIsRejected(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, stargotest.WithoutRedirects())
	client.PostForm("/login", url.Values{
		"username": {demoUsername},
		"password": {testPassword},
	}).AssertStatus(http.StatusForbidden)
}

func TestTokenFromAnotherSessionIsRejected(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, stargotest.WithoutRedirects())
	loginToken(t, client)

	client.PostForm("/login", credentials(testPassword, "not-the-token")).
		AssertStatus(http.StatusForbidden)
}

func TestLoginReusesSessionAndLogoutClearsIt(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := loginToken(t, client)
	client.PostForm("/login", credentials(testPassword, token)).
		AssertStatus(http.StatusOK).
		AssertContains("Welcome, demo", "Log out")

	cookie, ok := client.Cookie("session")
	if !ok || cookie == "" {
		t.Fatal("login did not set the session cookie")
	}

	home := client.Get("/").
		AssertStatus(http.StatusOK).
		AssertContains("Welcome, demo")
	logoutToken := tokenFrom(t, home.Text())

	client.Get("/missing").AssertStatus(http.StatusNotFound)

	client.PostForm("/logout", nil).AssertStatus(http.StatusForbidden)
	client.Get("/").
		AssertStatus(http.StatusOK).
		AssertContains("Welcome, demo")

	client.PostForm("/logout", url.Values{"csrf_token": {logoutToken}}).
		AssertStatus(http.StatusOK).
		AssertContains("Sign in")
	client.Get("/").
		AssertStatus(http.StatusOK).
		AssertContains("Sign in")
}

func TestLoginPageRedirectsWhenSignedIn(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := loginToken(t, client)
	client.PostForm("/login", credentials(testPassword, token)).
		AssertStatus(http.StatusOK).
		AssertContains("Welcome, demo")

	response := client.Get("/login").AssertStatus(http.StatusOK)
	if !strings.Contains(response.Text(), "Welcome, demo") {
		t.Fatalf("signed-in login page = %q", response.Text())
	}
}

func TestLoginFlashShownOnce(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := loginToken(t, client)
	client.PostForm("/login", credentials(testPassword, token)).
		AssertStatus(http.StatusOK).
		AssertCount("Signed in as demo.", 1)

	client.Get("/").
		AssertStatus(http.StatusOK).
		AssertNotContains("Signed in as demo.")
}

func TestSecurityHeadersAndCrossOriginGate(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, stargotest.WithoutRedirects())
	client.Get("/login").
		AssertStatus(http.StatusOK).
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeader("X-Frame-Options", "DENY").
		AssertHeader("Referrer-Policy", "strict-origin-when-cross-origin")

	client.PostForm("/login", url.Values{}, stargotest.WithHeader("Sec-Fetch-Site", "cross-site")).
		AssertStatus(http.StatusForbidden).
		AssertContains("Cross-origin request blocked")
}
