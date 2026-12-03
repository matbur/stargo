package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/accounts"
	"github.com/matbur/stargo/session"
	stargotest "github.com/matbur/stargo/testing"
)

const (
	testPassword = "stargo-demo"
	testReset    = "bob-password"
)

var (
	tokenPattern    = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)
	resetLink       = regexp.MustCompile(`/reset\?token=([A-Za-z0-9_-]+)`)
	noSessionCookie = "session"
)

func newTestClient(t *testing.T, opts ...stargotest.Option) *stargotest.Client {
	t.Helper()
	manager, err := newDemoManager(accounts.NewMemoryStore(), testPassword)
	if err != nil {
		t.Fatalf("newDemoManager() error = %v", err)
	}
	app, err := newApp(manager, session.NewMemoryStore(), stargo.WithTracer(nil))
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
		"email":      {demoEmail},
		"password":   {password},
		"csrf_token": {token},
	}
}

func registerValues(email, name, password, token string) url.Values {
	return url.Values{
		"email":      {email},
		"name":       {name},
		"password":   {password},
		"confirm":    {password},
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
		AssertContains("Sign in", `name="email"`, `name="password"`, `name="csrf_token"`)
}

func TestWrongPasswordStaysOnLogin(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := loginToken(t, client)
	client.PostForm("/login", credentials("wrong", token)).
		AssertStatus(http.StatusOK).
		AssertContains("Invalid email or password.")
}

func TestUnsafeRequestWithoutTokenIsRejected(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, stargotest.WithoutRedirects())
	client.PostForm("/login", url.Values{
		"email":    {demoEmail},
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

	cookie, ok := client.Cookie(noSessionCookie)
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

func TestRegistrationSignsInAndChecksDuplicate(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := tokenFrom(t, client.Get("/register").AssertStatus(http.StatusOK).Text())
	client.PostForm("/register", registerValues("bob@example.com", "Bob", testReset, token)).
		AssertStatus(http.StatusOK).
		AssertContains("Welcome, Bob", "Account created.")

	home := client.Get("/").AssertStatus(http.StatusOK).Text()
	client.PostForm("/logout", url.Values{"csrf_token": {tokenFrom(t, home)}}).
		AssertStatus(http.StatusOK)

	client.Get("/").
		AssertStatus(http.StatusOK).
		AssertContains("Sign in")

	token = tokenFrom(t, client.Get("/register").AssertStatus(http.StatusOK).Text())
	client.PostForm("/register", registerValues("BOB@example.com", "Bob", testReset, token)).
		AssertStatus(http.StatusOK).
		AssertContains("That email is already registered.")
}

func TestRegistrationRejectsShortPasswordAndMismatch(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := tokenFrom(t, client.Get("/register").AssertStatus(http.StatusOK).Text())
	client.PostForm("/register", registerValues("bob@example.com", "Bob", "short", token)).
		AssertStatus(http.StatusOK).
		AssertContains("Use a password of at least eight characters.")

	token = tokenFrom(t, client.Get("/register").AssertStatus(http.StatusOK).Text())
	values := registerValues("bob@example.com", "Bob", testReset, token)
	values.Set("confirm", "different")
	client.PostForm("/register", values).
		AssertStatus(http.StatusOK).
		AssertContains("Passwords do not match.")
}

func TestPasswordResetFlow(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	token := tokenFrom(t, client.Get("/register").AssertStatus(http.StatusOK).Text())
	client.PostForm("/register", registerValues("bob@example.com", "Bob", testReset, token)).
		AssertStatus(http.StatusOK).
		AssertContains("Welcome, Bob")

	forgotToken := tokenFrom(t, client.Get("/forgot").AssertStatus(http.StatusOK).Text())
	response := client.PostForm("/forgot", url.Values{
		"email":      {"bob@example.com"},
		"csrf_token": {forgotToken},
	}).AssertStatus(http.StatusOK)
	match := resetLink.FindStringSubmatch(response.Text())
	if match == nil {
		t.Fatalf("no reset link in %q", response.Text())
	}
	resetToken := match[1]

	resetPage := client.Get("/reset?token=" + url.QueryEscape(resetToken)).
		AssertStatus(http.StatusOK)
	csrf := tokenFrom(t, resetPage.Text())
	client.PostForm("/reset", url.Values{
		"token":      {resetToken},
		"password":   {"new-password"},
		"confirm":    {"new-password"},
		"csrf_token": {csrf},
	}).
		AssertStatus(http.StatusOK).
		AssertContains("Password updated. Sign in with the new password.")

	login := client.Get("/login").AssertStatus(http.StatusOK).Text()
	client.PostForm("/login", credentialsFor("bob@example.com", "new-password", tokenFrom(t, login))).
		AssertStatus(http.StatusOK).
		AssertContains("Welcome, Bob")
}

func TestPasswordResetRejectsReusedToken(t *testing.T) {
	t.Parallel()

	client := newTestClient(t)
	forgotToken := tokenFrom(t, client.Get("/forgot").AssertStatus(http.StatusOK).Text())
	response := client.PostForm("/forgot", url.Values{
		"email":      {demoEmail},
		"csrf_token": {forgotToken},
	}).AssertStatus(http.StatusOK)
	match := resetLink.FindStringSubmatch(response.Text())
	if match == nil {
		t.Fatalf("no reset link in %q", response.Text())
	}

	values := url.Values{
		"token":      {match[1]},
		"password":   {"new-password"},
		"confirm":    {"new-password"},
		"csrf_token": {tokenFrom(t, response.Text())},
	}
	client.PostForm("/reset", values).
		AssertStatus(http.StatusOK).
		AssertContains("Password updated")

	csrf := tokenFrom(t, client.Get("/reset?token="+url.QueryEscape(match[1])).Text())
	values.Set("csrf_token", csrf)
	client.PostForm("/reset", values).
		AssertStatus(http.StatusOK).
		AssertContains("This reset link is invalid or expired.")
}

func credentialsFor(email, password, token string) url.Values {
	return url.Values{
		"email":      {email},
		"password":   {password},
		"csrf_token": {token},
	}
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
