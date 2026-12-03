package ui

// LogsView is the logs page of a site.
type LogsView struct {
	// Env and Site name the site.
	Env, Site string
	// EnvLabel names the environment to people, in the page's language.
	EnvLabel string
	// Tail is how many of each pod's last lines the page starts with.
	Tail int
	// ErrorsOnly says the page shows only the errors.
	ErrorsOnly bool
	// AllURL and ErrorsURL are the page with every line and with the errors
	// only.
	AllURL, ErrorsURL string
	// StreamURL is the server-sent events stream of the lines.
	StreamURL string
}
