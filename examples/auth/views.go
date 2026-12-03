package main

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/matbur/stargo/auth"
	"github.com/matbur/stargo/flash"
)

func page(title string, body ...g.Node) g.Node {
	return h.Doctype(h.HTML(
		g.Attr("lang", "en"),
		h.Head(
			h.Meta(h.Charset("UTF-8")),
			h.Meta(h.Name("viewport"), h.Content("width=device-width, initial-scale=1")),
			h.TitleEl(g.Text(title)),
			h.StyleEl(g.Raw(`
				body {
					font-family: system-ui, sans-serif;
					padding: 2rem;
					max-width: 28rem;
					margin: 0 auto;
				}
				form { display: grid; gap: 0.75rem; margin-block: 1.5rem; }
				label { display: grid; gap: 0.25rem; }
				input, button { font: inherit; padding: 0.5rem; }
				.error { color: #b00020; }
				.flash-region { display: grid; gap: 0.5rem; }
				.flash { margin: 0; padding: 0.5rem 0.75rem; border-radius: 0.25rem; }
				.flash-success { background: #e6f4ea; color: #1e6b34; }
				.flash-info { background: #e8f0fe; color: #1a3f8f; }
				.flash-warning { background: #fef7e0; color: #7a5900; }
				.flash-error { background: #fde8e8; color: #b00020; }
				nav { display: flex; gap: 1rem; margin-block: 1rem; }
			`)),
		),
		h.Body(body...),
	))
}

// flashRegion renders pending notices above the page content.
func flashRegion(messages []flash.Message) g.Node {
	items := make([]g.Node, 0, len(messages))
	for _, message := range messages {
		items = append(items, h.P(
			g.Attr("class", "flash flash-"+string(message.Kind)),
			g.Text(message.Text),
		))
	}
	return h.Div(g.Attr("class", "flash-region"), g.Group(items))
}

func loginPage(messages []flash.Message, message string, token g.Node, email string) g.Node {
	children := []g.Node{
		h.H1(g.Text("Sign in")),
		flashRegion(messages),
		h.P(g.Text("Demo account: " + demoEmail + " / the AUTH_PASSWORD value.")),
	}
	if message != "" {
		children = append(children, h.P(g.Attr("class", "error"), g.Text(message)))
	}
	children = append(children,
		h.Form(
			h.Method("post"),
			h.Action("/login"),
			token,
			h.Label(
				g.Text("Email"),
				h.Input(h.Type("email"), h.Name("email"), h.Value(email), h.Required()),
			),
			h.Label(
				g.Text("Password"),
				h.Input(h.Type("password"), h.Name("password"), h.Required()),
			),
			h.Button(h.Type("submit"), g.Text("Log in")),
		),
		h.Nav(
			h.A(h.Href("/register"), g.Text("Create an account")),
			h.A(h.Href("/forgot"), g.Text("Forgot password?")),
		),
	)
	return page("Sign in", children...)
}

func registerPage(messages []flash.Message, message string, token g.Node, email, name string) g.Node {
	children := []g.Node{
		h.H1(g.Text("Create an account")),
		flashRegion(messages),
	}
	if message != "" {
		children = append(children, h.P(g.Attr("class", "error"), g.Text(message)))
	}
	children = append(children,
		h.Form(
			h.Method("post"),
			h.Action("/register"),
			token,
			h.Label(
				g.Text("Name"),
				h.Input(h.Name("name"), h.Value(name)),
			),
			h.Label(
				g.Text("Email"),
				h.Input(h.Type("email"), h.Name("email"), h.Value(email), h.Required()),
			),
			h.Label(
				g.Text("Password"),
				h.Input(h.Type("password"), h.Name("password"), h.Required()),
			),
			h.Label(
				g.Text("Confirm password"),
				h.Input(h.Type("password"), h.Name("confirm"), h.Required()),
			),
			h.Button(h.Type("submit"), g.Text("Register")),
		),
		h.Nav(h.A(h.Href("/login"), g.Text("Back to sign in"))),
	)
	return page("Create an account", children...)
}

func forgotPage(messages []flash.Message, message, link string, token g.Node) g.Node {
	children := []g.Node{
		h.H1(g.Text("Forgot password")),
		flashRegion(messages),
		h.Form(
			h.Method("post"),
			h.Action("/forgot"),
			token,
			h.Label(
				g.Text("Email"),
				h.Input(h.Type("email"), h.Name("email"), h.Required()),
			),
			h.Button(h.Type("submit"), g.Text("Request a reset link")),
		),
	}
	if message != "" {
		children = append(children, h.P(g.Text(message)))
	}
	if link != "" {
		children = append(children, h.P(
			h.A(h.Href(link), g.Text("Open the reset link")),
			g.Text(" (the demo has no email sender)."),
		))
	}
	children = append(children, h.Nav(h.A(h.Href("/login"), g.Text("Back to sign in"))))
	return page("Forgot password", children...)
}

func resetPage(messages []flash.Message, message string, token g.Node, resetToken string) g.Node {
	children := []g.Node{
		h.H1(g.Text("Reset password")),
		flashRegion(messages),
	}
	if message != "" {
		children = append(children, h.P(g.Attr("class", "error"), g.Text(message)))
	}
	children = append(children,
		h.Form(
			h.Method("post"),
			h.Action("/reset"),
			token,
			h.Input(h.Type("hidden"), h.Name("token"), h.Value(resetToken)),
			h.Label(
				g.Text("New password"),
				h.Input(h.Type("password"), h.Name("password"), h.Required()),
			),
			h.Label(
				g.Text("Confirm new password"),
				h.Input(h.Type("password"), h.Name("confirm"), h.Required()),
			),
			h.Button(h.Type("submit"), g.Text("Change password")),
		),
		h.Nav(h.A(h.Href("/login"), g.Text("Back to sign in"))),
	)
	return page("Reset password", children...)
}

func homePage(user auth.User, messages []flash.Message, token g.Node) g.Node {
	return page("Signed in",
		h.H1(g.Text("Welcome, "+user.Name)),
		flashRegion(messages),
		h.P(g.Text("This page is only reachable with a session that carries a user.")),
		h.Form(
			h.Method("post"),
			h.Action("/logout"),
			token,
			h.Button(h.Type("submit"), g.Text("Log out")),
		),
	)
}
