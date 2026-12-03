package ui

// The states of a site's database, as the maintenance section and a card
// show them.
const (
	// DatabaseUnknown is a database whose version could not be read.
	DatabaseUnknown DatabaseState = iota
	// DatabaseCurrent is a database at the version the code needs.
	DatabaseCurrent
	// DatabaseOutdated is a database older than the code, which WordPress's
	// database update brings up to date.
	DatabaseOutdated
)

// DatabaseState is whether a site's database needs WordPress's database
// update.
type DatabaseState int

// MaintenanceView is the maintenance section of a site's page, for people
// with maintain: the database's state with "Update database", "Clear cache
// and refresh permalinks", and the installed plugins to turn on or off.
type MaintenanceView struct {
	// Env and Site name the site.
	Env, Site string
	// CSRF is the session's token for the forms.
	CSRF string
	// Database is the database's state.
	Database DatabaseState
	// CanBackUp offers a backup before the database update: the fleet has a
	// bucket and the site's backups are on.
	CanBackUp bool
	// PluginsFailed says the plugins could not be listed.
	PluginsFailed bool
	// Plugins are the installed plugins, by name.
	Plugins []PluginRow
}

// PluginRow is one installed plugin.
type PluginRow struct {
	// Name is the plugin's name for wp-cli, which the forms send.
	Name string
	// Title is its name for people; empty shows Name.
	Title string
	// Version is the version in its header.
	Version string
	// Active says it runs on the site.
	Active bool
	// Network says it runs on every site of a multisite network.
	Network bool
	// Fixed says it cannot be turned on or off: a must-use plugin or a
	// drop-in.
	Fixed bool
}

// Label is how the plugin is named to people.
func (p PluginRow) Label() string {
	if p.Title != "" {
		return p.Title
	}

	return p.Name
}
