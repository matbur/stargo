// Command auth demonstrates password login, a durable SQLite-backed session,
// and a protected page.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/matbur/stargo"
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
	demoUserID       = "demo"
	demoUsername     = "demo"
	fallbackPassword = "stargo-demo"
	defaultDBPath    = ":memory:"
)

var (
	loginRoute = route.Get("/login")
	loginPost  = route.Post("/login")
	homeRoute  = route.Get("/")
	logoutPost = route.Post("/logout")
)

type application struct {
	passwordHash string
}

func newApp(password string, store session.Store, opts ...stargo.Option) (*stargo.App, error) {
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	manager, err := session.New(store, session.Insecure())
	if err != nil {
		return nil, err
	}

	app := stargo.New(opts...)
	app.Use(security.Headers())
	app.Use(manager.Middleware())
	app.Use(security.SameOrigin())
	app.Use(csrf.Middleware())

	require := auth.RequireUser(auth.RedirectTo("/login"))
	app.Use(func(next http.Handler) http.Handler {
		protected := require(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/login" {
				next.ServeHTTP(w, r)
				return
			}
			protected.ServeHTTP(w, r)
		})
	})

	handlers := application{passwordHash: passwordHash}
	app.Handle(loginRoute, handlers.showLogin)
	app.Handle(loginPost, handlers.login)
	app.Handle(homeRoute, handlers.home)
	app.Handle(logoutPost, handlers.logout)
	return app, nil
}

func (a application) showLogin(c *stargo.Ctx) error {
	if _, ok := auth.UserFromRequest(c.R); ok {
		return c.Redirect(http.StatusSeeOther, "/")
	}
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(loginPage(flash.Read(session.FromRequest(c.R)), "", token))
}

func (a application) login(c *stargo.Ctx) error {
	form, err := forms.Read(c.R)
	if err != nil {
		return stargo.NewHTTPError(http.StatusBadRequest, "expected a form")
	}
	defer form.Close()

	if form.Get("username") != demoUsername {
		return a.rejectLogin(c)
	}
	ok, err := auth.VerifyPassword(form.Get("password"), a.passwordHash)
	if err != nil {
		return err
	}
	if !ok {
		return a.rejectLogin(c)
	}
	s := session.FromRequest(c.R)
	if err := auth.Login(s, auth.User{ID: demoUserID, Name: demoUsername}); err != nil {
		return err
	}
	if err := flash.Add(s, flash.KindSuccess, "Signed in as "+demoUsername+"."); err != nil {
		return err
	}
	return c.Redirect(http.StatusSeeOther, "/")
}

func (a application) rejectLogin(c *stargo.Ctx) error {
	token, err := csrf.Field(session.FromRequest(c.R))
	if err != nil {
		return err
	}
	return c.HTML(loginPage(
		flash.Read(session.FromRequest(c.R)),
		"Invalid username or password.",
		token,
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

	store, err := session.NewSQLStore(database)
	if err != nil {
		log.Fatal(err)
	}
	if err := store.EnsureSchema(context.Background()); err != nil {
		log.Fatal(err)
	}

	app, err := newApp(password, store)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	if err := app.ListenAndServe(":8080"); err != nil {
		log.Fatal(err)
	}
}

// dbPath returns the SQLite database path. The default is in memory, so a
// restart starts clean; set AUTH_DB to a file to keep logins across restarts.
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
