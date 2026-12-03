package ui

import "time"

// RollbackView is the page that asks before a rollback: which version the
// site's settings go back to, what changes in the site file, and the one
// button that does it.
type RollbackView struct {
	// Env and Site are the site.
	Env, Site string
	// EnvLabel names Env to people, in the page's language.
	EnvLabel string
	// Live says Env is the environment visitors see.
	Live bool
	// To is the full commit the rollback goes back to, which the form
	// sends; Short is the part the page shows.
	To, Short string
	// Author, When and Subject describe that commit; they stay empty, and
	// the page leaves them out, when the rollback cannot be planned.
	Author  string
	When    time.Time
	Subject string
	// Changed says the rollback changes the site file; when false there is
	// nothing to roll back and no button.
	Changed bool
	// Diff is the change of the site file, secrets masked.
	Diff string
	// Digest identifies the change shown, so the server refuses another.
	Digest string
	// Error says the rollback cannot be planned; Detail is why, for the
	// technical details.
	Error, Detail string
	// CSRF is the session's token for the form.
	CSRF string
}
