// Package csrf protects unsafe requests with a token bound to the session.
//
// The token is generated on first use and stored in the session, so it survives
// requests and disappears with the session. Render it into a form:
//
//	token, err := csrf.Field(session.FromRequest(c.R))
//	if err != nil {
//		return err
//	}
//	// add token to the form
//
// Register the middleware after the session middleware, because the token
// cannot be verified without a session:
//
//	app.Use(manager.Middleware())
//	app.Use(csrf.Middleware())
//
// A Datastar request has no form field, so send the token in the
// `X-CSRF-Token` header instead:
//
//	token, err := csrf.Token(session.FromRequest(c.R))
//	// ds.Post("/rooms", ds.WithHeaders(map[string]string{"X-CSRF-Token": token}))
//
// The middleware accepts the header or the hidden field, compares in constant
// time, and answers 403 by default. The default cookie is SameSite=Lax; the
// token stays the enforcement for unsafe methods.
package csrf
