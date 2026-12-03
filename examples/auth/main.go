// Command auth demonstrates password login, registration, password reset, a
// durable SQLite-backed session, and a protected page.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/accounts"
	"github.com/matbur/stargo/auth"
	"github.com/matbur/stargo/csrf"
	"github.com/matbur/stargo/flash"
	"github.com/matbur/stargo/forms"
	"github.com/matbur/stargo/route"
	"github.com/matbur/stargo/security"
	"github.com/matbur/stargo/session"

	_ "modernc.org/sqlite"
)

const (
	demoEmail        = "demo@example.com"
	demoUsername     = "demo"
	fallbackPassword = "stargo-demo"
	defaultDBPath    = ":memory:"
)

var (
	loginRoute    = route.Get("/login")
	loginPost     = route.Post("/login")
	registerRoute = route.Get("/register")
	registerPost  = route.Post("/register")
	forgotRoute   = route.Get("/forgot")
	forgotPost    = route.Post("/forgot")
	resetRoute    = route.Get("/reset")
	resetPost     = route.Post("/reset")
	homeRoute     = route.Get("/")
	logoutPost    = route.Post("/logout")
)

type application struct {
	accounts *accounts.Manager
}

func newApp(accountManager *accounts.Manager, store session.Store, opts ...stargo.Option) (*stargo.App, error) {
	if accountManager == nil {
		return nil, errors.New("auth example: account manager is nil")
	}
	sessionManager, err := session.New(store, session.Insecure())
	if err != nil {
		return nil, err
	}

	app := stargo.New(opts...)
	app.Use(security.Headers())
	app.Use(sessionManager.Middleware())
	app.Use(security.SameOrigin())
	app.Use(csrf.Middleware())

	require := auth.RequireUser(auth.RedirectTo("/login"))
	handlers := application{accounts: accountManager}
	app.Handle(loginRoute, handlers.showLogin)
	app.Handle(loginPost, handlers.login)
	app.Handle(registerRoute, handlers.showRegister)
	app.Handle(registerPost, handlers.register)
	app.Handle(forgotRoute, handlers.showForgot)
	app.Handle(forgotPost, handlers.forgot)
	app.Handle(resetRoute, handlers.showReset)
	app.Handle(resetPost, handlers.reset)
	app.Handle(homeRoute, handlers.home, require)
	app.Handle(logoutPost, handlers.logout, require)
	return app, nil
}

// newDemoManager returns a manager with the demo account registered. A database
// that already contains the demo account keeps its stored password.
func newDemoManager(store accounts.Store, password string, opts ...accounts.Option) (*accounts.Manager, error) {
	manager, err := accounts.New(store, opts...)
	if err != nil {
		return nil, err
	}
	_, err = manager.Register(context.Background(), accounts.Registration{
		Email:    demoEmail,
		Name:     demoUsername,
		Password: password,
	})
	if err != nil && !errors.Is(err, accounts.ErrEmailTaken) {
		return nil, err
	}
	return manager, nil
}

func (a application) showLogin(c *stargo.Ctx) error {
	if _, ok := auth.UserFromRequest(c.R); ok {
		return c.Redirect(http.StatusSeeOther, "/")
	}
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	message := ""
	if c.R.URL.Query().Get("reset") != "" {
		message = "Password updated. Sign in with the new password."
	}
	return c.HTML(loginPage(flash.Read(session.FromRequest(c.R)), message, token, demoEmail))
}

func (a application) login(c *stargo.Ctx) error {
	form, err := forms.Read(c.R)
	if err != nil {
		return stargo.NewHTTPError(http.StatusBadRequest, "expected a form")
	}
	defer form.Close()

	user, err := a.accounts.Authenticate(c.R.Context(), form.Get("email"), form.Get("password"))
	if err != nil {
		if errors.Is(err, accounts.ErrInvalidCredentials) {
			return a.rejectLogin(c, form.Get("email"))
		}
		return err
	}
	s := session.FromRequest(c.R)
	if err := auth.Login(s, user); err != nil {
		return err
	}
	if err := flash.Add(s, flash.KindSuccess, "Signed in as "+user.Name+"."); err != nil {
		return err
	}
	return c.Redirect(http.StatusSeeOther, "/")
}

func (a application) rejectLogin(c *stargo.Ctx, email string) error {
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(loginPage(
		flash.Read(session.FromRequest(c.R)),
		"Invalid email or password.",
		token,
		email,
	))
}

func (a application) showRegister(c *stargo.Ctx) error {
	if _, ok := auth.UserFromRequest(c.R); ok {
		return c.Redirect(http.StatusSeeOther, "/")
	}
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(registerPage(flash.Read(session.FromRequest(c.R)), "", token, "", ""))
}

func (a application) register(c *stargo.Ctx) error {
	form, err := forms.Read(c.R)
	if err != nil {
		return stargo.NewHTTPError(http.StatusBadRequest, "expected a form")
	}
	defer form.Close()

	email := form.Get("email")
	name := form.Get("name")
	password := form.Get("password")
	if password != form.Get("confirm") {
		return a.rejectRegister(c, email, name, "Passwords do not match.")
	}

	user, err := a.accounts.Register(c.R.Context(), accounts.Registration{
		Email:    email,
		Name:     name,
		Password: password,
	})
	switch {
	case errors.Is(err, accounts.ErrEmailTaken):
		return a.rejectRegister(c, email, name, "That email is already registered.")
	case errors.Is(err, accounts.ErrInvalidEmail):
		return a.rejectRegister(c, email, name, "Enter a valid email address.")
	case errors.Is(err, accounts.ErrWeakPassword):
		return a.rejectRegister(c, email, name, "Use a password of at least eight characters.")
	case err != nil:
		return err
	}

	s := session.FromRequest(c.R)
	if err := auth.Login(s, user); err != nil {
		return err
	}
	if err := flash.Add(s, flash.KindSuccess, "Account created. Signed in as "+user.Name+"."); err != nil {
		return err
	}
	return c.Redirect(http.StatusSeeOther, "/")
}

func (a application) rejectRegister(c *stargo.Ctx, email, name, message string) error {
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(registerPage(
		flash.Read(session.FromRequest(c.R)),
		message,
		token,
		email,
		name,
	))
}

func (a application) showForgot(c *stargo.Ctx) error {
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(forgotPage(flash.Read(session.FromRequest(c.R)), "", "", token))
}

func (a application) forgot(c *stargo.Ctx) error {
	form, err := forms.Read(c.R)
	if err != nil {
		return stargo.NewHTTPError(http.StatusBadRequest, "expected a form")
	}
	defer form.Close()

	reset, err := a.accounts.RequestPasswordReset(c.R.Context(), form.Get("email"))
	if err != nil {
		return err
	}
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	message := "If an account exists for that email, a reset link is ready."
	link := ""
	if reset.Token != "" {
		// The demo has no email sender, so it shows the link directly. A real
		// application sends this link by email instead.
		link = "/reset?token=" + url.QueryEscape(reset.Token)
	}
	return c.HTML(forgotPage(flash.Read(session.FromRequest(c.R)), message, link, token))
}

func (a application) showReset(c *stargo.Ctx) error {
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	resetToken := c.R.URL.Query().Get("token")
	message := ""
	if resetToken == "" {
		message = "This reset link is missing its token."
	}
	return c.HTML(resetPage(flash.Read(session.FromRequest(c.R)), message, token, resetToken))
}

func (a application) reset(c *stargo.Ctx) error {
	form, err := forms.Read(c.R)
	if err != nil {
		return stargo.NewHTTPError(http.StatusBadRequest, "expected a form")
	}
	defer form.Close()

	resetToken := form.Get("token")
	password := form.Get("password")
	if password != form.Get("confirm") {
		return a.rejectReset(c, resetToken, "Passwords do not match.")
	}

	_, err = a.accounts.ResetPassword(c.R.Context(), resetToken, password)
	switch {
	case errors.Is(err, accounts.ErrInvalidResetToken):
		return a.rejectReset(c, resetToken, "This reset link is invalid or expired.")
	case errors.Is(err, accounts.ErrWeakPassword):
		return a.rejectReset(c, resetToken, "Use a password of at least eight characters.")
	case err != nil:
		return err
	}

	auth.Logout(session.FromRequest(c.R))
	return c.Redirect(http.StatusSeeOther, "/login?reset=1")
}

func (a application) rejectReset(c *stargo.Ctx, resetToken, message string) error {
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(resetPage(
		flash.Read(session.FromRequest(c.R)),
		message,
		token,
		resetToken,
	))
}

func (a application) home(c *stargo.Ctx) error {
	if c.R.URL.Path != "/" {
		return stargo.NewHTTPError(http.StatusNotFound, "")
	}
	user, ok := auth.UserFromRequest(c.R)
	if !ok {
		return stargo.NewHTTPError(http.StatusUnauthorized, "")
	}
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(homePage(user, flash.Read(session.FromRequest(c.R)), token))
}

func (a application) logout(c *stargo.Ctx) error {
	auth.Logout(session.FromRequest(c.R))
	return c.Redirect(http.StatusSeeOther, "/login")
}

func main() {
	password := os.Getenv("AUTH_PASSWORD")
	if password == "" {
		password = fallbackPassword
	}

	database, err := openDatabase(dbPath())
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	sessionStore, err := session.NewSQLStore(database)
	if err != nil {
		log.Fatal(err)
	}
	if err := sessionStore.EnsureSchema(context.Background()); err != nil {
		log.Fatal(err)
	}
	accountStore, err := accounts.NewSQLStore(database)
	if err != nil {
		log.Fatal(err)
	}
	if err := accountStore.EnsureSchema(context.Background()); err != nil {
		log.Fatal(err)
	}
	accountManager, err := newDemoManager(accountStore, password)
	if err != nil {
		log.Fatal(err)
	}

	app, err := newApp(accountManager, sessionStore)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	if err := app.ListenAndServe(":8080"); err != nil {
		log.Fatal(err)
	}
}

// dbPath returns the SQLite database path. The default is in memory, so a
// restart starts clean; set AUTH_DB to a file to keep accounts and logins across
// restarts.
func dbPath() string {
	path := os.Getenv("AUTH_DB")
	if path == "" {
		return defaultDBPath
	}
	return path
}

// openDatabase opens SQLite and verifies the connection. An in-memory database
// is limited to one connection because every SQLite connection gets its own
// private in-memory database.
func openDatabase(path string) (*sql.DB, error) {
	database, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if path == defaultDBPath {
		database.SetMaxOpenConns(1)
		database.SetMaxIdleConns(1)
	}
	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	return database, nil
}
