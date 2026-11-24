// Package flash carries one-shot notices across a redirect.
//
// A message is added to the session before the handler redirects, and the next
// page reads and removes it, so the notice appears exactly once:
//
//	flash.Add(session.FromRequest(c.R), flash.KindSuccess, "Room saved.")
//	return c.Redirect(http.StatusSeeOther, "/rooms")
//
// On the page that renders it:
//
//	for _, message := range flash.Read(session.FromRequest(c.R)) {
//		// render message.Kind and message.Text
//	}
//
// Messages are stored as JSON in the session data map, so a durable store keeps
// them. Reading drains the queue; a page that forgets to read leaves the
// messages for the next request.
package flash
