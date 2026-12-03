package ops

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/kube"
)

// The plugin states wp-cli's plugin list reports.
const (
	// PluginActive is a plugin active on the site.
	PluginActive = "active"
	// PluginActiveNetwork is a plugin active on every site of a multisite
	// network.
	PluginActiveNetwork = "active-network"
	// PluginInactive is an installed plugin that is not active.
	PluginInactive = "inactive"
	// PluginMustUse is a must-use plugin, always active while its file is
	// there.
	PluginMustUse = "must-use"
	// PluginDropin is a drop-in, such as object-cache.php, active while its
	// file is there.
	PluginDropin = "dropin"
)

// maxPluginName is the longest plugin name wpfleet passes to wp-cli.
const maxPluginName = 200

// pluginName is what a plugin's name may be: the plugin's directory, or its
// file without .php, so letters, digits, dots, dashes and underscores, never
// starting with a dash that wp-cli would read as a flag.
var pluginName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// ErrBadPlugin is returned for a plugin name wpfleet will not pass to wp-cli.
var ErrBadPlugin = errors.New("invalid plugin name")

// ErrUnknownPlugin is returned for a plugin the site does not have.
var ErrUnknownPlugin = errors.New("the site has no such plugin")

// ErrPluginFixed is returned for a must-use plugin or a drop-in, which are
// on while their file is in the image and cannot be turned off.
var ErrPluginFixed = errors.New("must-use plugins and drop-ins cannot be turned on or off")

// ErrNoSafetyBackup is returned when a safety backup was asked for but the
// fleet has no backup bucket or the site's backups are off.
var ErrNoSafetyBackup = errors.New(
	"no backup can be taken: the fleet has no backup bucket or the site's backups are off")

// ErrBadDatabaseStatus is returned when wp-cli's answer about the database
// version cannot be read.
var ErrBadDatabaseStatus = errors.New("unreadable database version")

// DatabaseStatusCode is the PHP that ReadDatabaseStatus runs with wp eval:
// it prints the database's version, the version the code needs, whether
// the site is a multisite and, on one, the network's version, as JSON.
// wp-settings.php declares $wp_db_version global, so it is set under
// wp-cli too. On a multisite, opening wp-admin as a super admin updates the
// main site alone; the wpmu_upgrade_site network option moves only when
// every site was updated (the network's "Upgrade Network", or wp core
// update-db --network), so it is what says the network is done. The code
// is fixed: nothing from a request reaches it.
const DatabaseStatusCode = `echo json_encode(array("version" => (int) get_option("db_version"),` +
	` "required" => (int) $GLOBALS["wp_db_version"], "multisite" => is_multisite(),` +
	` "network" => is_multisite() ? (int) get_site_option("wpmu_upgrade_site") : 0));`

// MaintainOptions are the options of the maintenance operations; the zero
// value uses the environment's cluster and wp-cli.
type MaintainOptions struct {
	// Pods finds the site's running pod; nil uses the environment's cluster.
	Pods kube.Pods
	// WP runs wp-cli in it; nil copies wp-cli into the pod through the
	// environment's cluster, as wpfleet.yaml's wpcli says.
	WP WP
}

// DatabaseStatus is a site's database version against the one its code
// needs.
type DatabaseStatus struct {
	// Version is the database's version, the db_version option.
	Version int `json:"version"`
	// Required is the version the code needs, WordPress's $wp_db_version.
	Required int `json:"required"`
	// Multisite says the site is a multisite network, whose update runs
	// for every site of the network.
	Multisite bool `json:"multisite"`
	// Network is the version the whole network was last updated to, the
	// wpmu_upgrade_site network option; 0 on a single site.
	Network int `json:"network"`
}

// NeedsUpdate says the code is newer than the database, so WordPress's
// database update has work to do. On a multisite the network counts too:
// its main site can be current while other sites are not. A database newer
// than the code (after a downgrade) does not count: the update would do
// nothing.
func (s DatabaseStatus) NeedsUpdate() bool {
	return s.Lowest() < s.Required
}

// Lowest is the version the update starts from: the database's, or on a
// multisite the lower of the main site's and the network's.
func (s DatabaseStatus) Lowest() int {
	if s.Multisite {
		return min(s.Version, s.Network)
	}

	return s.Version
}

// DatabaseUpdate is what UpdateDatabase did.
type DatabaseUpdate struct {
	// From is the database's version before, as DatabaseStatus.Lowest
	// gives it.
	From int `json:"from"`
	// To is the database's version after, the same way.
	To int `json:"to"`
	// Network says the update ran for every site of a multisite network.
	Network bool `json:"network"`
	// Updated says the update ran; false when the database was already up
	// to date.
	Updated bool `json:"updated"`
}

// Plugin is one installed plugin of a site.
type Plugin struct {
	// Name is the plugin's directory, or its file without .php; wp-cli
	// names it so.
	Name string `json:"name"`
	// Status is one of the Plugin* states.
	Status string `json:"status"`
	// Version is the version in the plugin's header.
	Version string `json:"version"`
	// Title is the plugin's name for people, from its header.
	Title string `json:"title"`
}

// Active says the plugin runs on the site.
func (p Plugin) Active() bool {
	return p.Status != PluginInactive
}

// Switchable says the plugin can be turned on or off: a must-use plugin or
// a drop-in runs while its file is in the image.
func (p Plugin) Switchable() bool {
	return p.Status == PluginActive || p.Status == PluginActiveNetwork || p.Status == PluginInactive
}

// PluginChange is what SetPlugin did.
type PluginChange struct {
	// Plugin is the plugin as it was before.
	Plugin Plugin `json:"plugin"`
	// Active is the state asked for.
	Active bool `json:"active"`
	// Network says the plugin was turned off for a whole multisite network.
	Network bool `json:"network"`
	// Changed says wp-cli was asked to change it; false when it already was
	// as asked.
	Changed bool `json:"changed"`
}

// ValidPluginName checks a plugin name before it goes to wp-cli: a name
// wp-cli could read as a flag or as something other than one plugin is
// refused with ErrBadPlugin.
func ValidPluginName(name string) error {
	if len(name) > maxPluginName || !pluginName.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrBadPlugin, name)
	}

	return nil
}

// SafetyBackupAvailable says whether a backup can be taken before a
// maintenance action: the fleet has a backup bucket and the site's values
// turn its backup CronJob on.
func SafetyBackupAvailable(env *Env, site fleet.Site) (bool, error) {
	if env.Config.Backup.S3.Bucket == "" {
		return false, nil
	}

	return BackupEnabled(env, site)
}

// SafetyBackup takes a backup through the site's CronJob, as RunBackup does,
// after checking that one can be taken; ErrNoSafetyBackup otherwise. The
// callers run it before a maintenance action that changes the database.
func SafetyBackup(
	ctx context.Context, env *Env, site fleet.Site, opts BackupOptions, progress Progress,
) (BackupRun, error) {
	ok, err := SafetyBackupAvailable(env, site)
	if err != nil {
		return BackupRun{}, err
	}

	if !ok {
		return BackupRun{}, fmt.Errorf("%s in %s: %w", site.Name, env.Env.Name, ErrNoSafetyBackup)
	}

	return RunBackup(ctx, env, site, opts, progress)
}

// ReadDatabaseStatus reads the site's database version and the version its
// code needs, through wp-cli in the site's pod.
func ReadDatabaseStatus(ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions) (DatabaseStatus, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return DatabaseStatus{}, err
	}

	return c.databaseStatus(ctx)
}

// UpdateDatabase runs WordPress's database update (wp core update-db, with
// --network on a multisite) when the database, or on a multisite the
// network, is older than the code, and
// reports the versions before and after. wp-cli's output goes to progress
// as EventLog events. A database already up to date is left alone.
func UpdateDatabase(
	ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions, progress Progress,
) (DatabaseUpdate, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return DatabaseUpdate{}, err
	}

	before, err := c.databaseStatus(ctx)
	if err != nil {
		return DatabaseUpdate{}, err
	}

	res := DatabaseUpdate{From: before.Lowest(), To: before.Lowest(), Network: before.Multisite, Updated: false}

	if !before.NeedsUpdate() {
		c.log(progress, fmt.Sprintf("The database is at version %d, which the code needs; nothing to update.\n",
			before.Lowest()))

		return res, nil
	}

	args := []string{"core", "update-db"}
	if before.Multisite {
		args = append(args, "--network")
	}

	err = c.run(ctx, progress, args...)
	if err != nil {
		return res, fmt.Errorf("site %s: updating the database: %w", site.Name, err)
	}

	after, err := c.databaseStatus(ctx)
	if err != nil {
		return res, err
	}

	res.To, res.Updated = after.Lowest(), true

	return res, nil
}

// Flush flushes the site's object cache (wp cache flush) and its rewrite
// rules (wp rewrite flush), the first steps when pages show stale content or
// links answer "not found". wp-cli's output goes to progress as EventLog
// events.
func Flush(ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions, progress Progress) error {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return err
	}

	err = c.run(ctx, progress, "cache", "flush")
	if err != nil {
		return fmt.Errorf("site %s: flushing the cache: %w", site.Name, err)
	}

	err = c.run(ctx, progress, "rewrite", "flush")
	if err != nil {
		return fmt.Errorf("site %s: flushing the rewrite rules: %w", site.Name, err)
	}

	return nil
}

// ListPlugins lists the site's installed plugins by name, must-use plugins
// and drop-ins included, without checking WordPress.org for updates: a
// site's code is its image, and pods often have no egress.
func ListPlugins(ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions) ([]Plugin, error) {
	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return nil, err
	}

	return c.plugins(ctx)
}

// SetPlugin turns an installed plugin on or off in the site's database (wp
// plugin activate or deactivate, with --network for a plugin active on a
// whole network). The plugin's code stays in the image: wpfleet never
// installs, updates or deletes one. The name is checked with
// ValidPluginName and against the installed plugins first, and a must-use
// plugin or a drop-in is refused with ErrPluginFixed.
func SetPlugin(
	ctx context.Context, env *Env, site fleet.Site, name string, active bool, opts MaintainOptions, progress Progress,
) (PluginChange, error) {
	err := ValidPluginName(name)
	if err != nil {
		return PluginChange{}, err
	}

	c, err := connect(ctx, env, site, opts)
	if err != nil {
		return PluginChange{}, err
	}

	plugins, err := c.plugins(ctx)
	if err != nil {
		return PluginChange{}, err
	}

	i := slices.IndexFunc(plugins, func(p Plugin) bool { return p.Name == name })
	if i < 0 {
		return PluginChange{}, fmt.Errorf("site %s: %w: %q", site.Name, ErrUnknownPlugin, name)
	}

	p := plugins[i]
	change := PluginChange{Plugin: p, Active: active, Network: false, Changed: false}

	if !p.Switchable() {
		return change, fmt.Errorf("site %s: %s is %s: %w", site.Name, name, p.Status, ErrPluginFixed)
	}

	if p.Active() == active {
		c.log(progress, fmt.Sprintf("%s is already %s.\n", name, p.Status))

		return change, nil
	}

	args := []string{"plugin", "activate", name}
	if !active {
		args = []string{"plugin", "deactivate", name}
		if p.Status == PluginActiveNetwork {
			args = append(args, "--network")
			change.Network = true
		}
	}

	err = c.run(ctx, progress, args...)
	if err != nil {
		return change, fmt.Errorf("site %s: %s %s: %w", site.Name, args[1], name, err)
	}

	change.Changed = true

	return change, nil
}

// wpSite is wp-cli on one site's running pod, acting on the site at its
// canonical URL, which matters on a multisite network.
type wpSite struct {
	wp   WP
	pod  string
	url  string
	env  string
	site string
}

// connect finds the site's running pod and wp-cli for it.
func connect(ctx context.Context, env *Env, site fleet.Site, opts MaintainOptions) (wpSite, error) {
	base, err := siteURL(env, site)
	if err != nil {
		return wpSite{}, err
	}

	pods, wp, err := adminConn(ctx, env, AdminOptions{User: "", MatchEmail: "", Pods: opts.Pods, WP: opts.WP, Random: nil})
	if err != nil {
		return wpSite{}, err
	}

	pod, err := pods.RunningPod(ctx, site.Name)
	if err != nil {
		return wpSite{}, err
	}

	slog.DebugContext(ctx, "running wp-cli for maintenance", "site", site.Name, "env", env.Env.Name, "pod", pod.Name)

	return wpSite{wp: wp, pod: pod.Name, url: base + "/", env: env.Env.Name, site: site.Name}, nil
}

// output runs wp-cli with args on the site and returns its output.
func (c wpSite) output(ctx context.Context, args ...string) (string, error) {
	return c.wp.Output(ctx, c.pod, append(args, "--url="+c.url)...)
}

// run runs wp-cli with args on the site and sends the command and its
// output to progress, as the log a Job's would be.
func (c wpSite) run(ctx context.Context, progress Progress, args ...string) error {
	c.log(progress, "$ wp "+strings.Join(args, " ")+"\n")

	out, err := c.output(ctx, args...)
	if err != nil {
		c.log(progress, err.Error()+"\n")

		return err
	}

	if out != "" {
		c.log(progress, out+"\n")
	}

	return nil
}

// log sends text to progress as an EventLog of the site.
func (c wpSite) log(progress Progress, text string) {
	progress.emit(Event{Kind: EventLog, Env: c.env, Site: c.site, Job: "", Namespace: "", Text: text})
}

// databaseStatus reads the database's version and the code's.
func (c wpSite) databaseStatus(ctx context.Context) (DatabaseStatus, error) {
	out, err := c.output(ctx, "eval", DatabaseStatusCode)
	if err != nil {
		return DatabaseStatus{}, fmt.Errorf("site %s: reading the database version: %w", c.site, err)
	}

	var s DatabaseStatus

	// A PHP notice printed before the answer must not hide it: the answer
	// is the last line.
	err = json.Unmarshal([]byte(lastLine(out)), &s)
	if err != nil || s.Required <= 0 {
		return DatabaseStatus{}, fmt.Errorf("site %s: %w: %q", c.site, ErrBadDatabaseStatus, out)
	}

	return s, nil
}

// plugins lists the site's plugins, sorted by name.
func (c wpSite) plugins(ctx context.Context) ([]Plugin, error) {
	out, err := c.output(ctx, "plugin", "list", "--format=json", "--fields=name,status,version,title",
		"--skip-update-check")
	if err != nil {
		return nil, fmt.Errorf("site %s: listing plugins: %w", c.site, err)
	}

	var plugins []Plugin

	err = json.Unmarshal([]byte(lastLine(out)), &plugins)
	if err != nil {
		return nil, fmt.Errorf("site %s: reading the plugin list: %w", c.site, err)
	}

	slices.SortFunc(plugins, func(a, b Plugin) int { return cmp.Compare(a.Name, b.Name) })

	return plugins, nil
}

// lastLine is the last line of s.
func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}

	return s
}
