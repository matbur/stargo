// Package accounts stores user accounts and provides registration,
// authentication, and password reset.
//
// A Manager hashes passwords with auth.HashPassword and needs a Store. The
// package ships an in-memory store and a SQL store, and returns the registered
// or authenticated user as auth.User so a handler can pass it to auth.Login:
//
//	manager, err := accounts.New(store)
//	user, err := manager.Authenticate(c.R.Context(), email, password)
//	if err != nil {
//		return err
//	}
//	auth.Login(session.FromRequest(c.R), user)
//
// Registration, authentication, and reset are plain calls; pages, redirects,
// and email delivery stay in the application.
package accounts
