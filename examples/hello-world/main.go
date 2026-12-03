// Command hello-world is the smallest complete Stargo application: one route,
// one handler, and one HTML page. It loads no Datastar and no JavaScript.
package main

import (
	"log"
	"net/http"
	"strings"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/matbur/stargo"
)

func page() g.Node {
	return h.Doctype(h.HTML(
		g.Attr("lang", "en"),
		h.Head(
			h.Meta(h.Charset("UTF-8")),
			h.Meta(h.Name("viewport"), h.Content("width=device-width, initial-scale=1")),
			h.TitleEl(g.Text("Hello, Stario")),
			h.StyleEl(g.Raw(`
				body {
					font-family: system-ui, sans-serif;
					padding: 2rem;
					max-width: 36rem;
					margin: 0 auto;
				}
			`)),
		),
		h.Body(
			h.H1(g.Text("Hello, Stario")),
			h.P(g.Text("This page is one handler and one route.")),
		),
	))
}

func newApp(opts ...stargo.Option) *stargo.App {
	app := stargo.New(opts...)
	app.HandleFunc("GET /{$}", func(c *stargo.Ctx) error {
		return c.HTML(page())
	})
	app.NotFound("/", func(c *stargo.Ctx) error {
		return c.HTMLStatus(http.StatusNotFound, errorPage(
			"Page not found",
			"The page you asked for does not exist.",
		))
	})
	app.MethodNotAllowed("/", func(c *stargo.Ctx, allowed []string) error {
		return c.HTMLStatus(http.StatusMethodNotAllowed, errorPage(
			"Method not allowed",
			"Allowed methods: "+strings.Join(allowed, ", ")+".",
		))
	})
	return app
}

// errorPage is the branded page for requests the router cannot answer.
func errorPage(title, message string) g.Node {
	return h.Doctype(h.HTML(
		g.Attr("lang", "en"),
		h.Head(
			h.Meta(h.Charset("UTF-8")),
			h.TitleEl(g.Text(title)),
		),
		h.Body(
			h.H1(g.Text(title)),
			h.P(g.Text(message)),
			h.P(h.A(h.Href("/"), g.Text("Go home"))),
		),
	))
}

func main() {
	app := newApp()
	defer app.Close()

	if err := app.ListenAndServe(":8080"); err != nil {
		log.Fatal(err)
	}
}
