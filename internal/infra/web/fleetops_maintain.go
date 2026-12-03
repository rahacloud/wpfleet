package web

import (
	"context"

	"github.com/rahacloud/wpfleet/internal/ops"
)

// noMaintain is the zero options of the maintenance operations: the
// environment's own cluster and wp-cli.
func noMaintain() ops.MaintainOptions {
	return ops.MaintainOptions{Pods: nil, WP: nil}
}

// DatabaseStatus reads a site's database version against its code's.
func (o FleetOps) DatabaseStatus(ctx context.Context, env, site string) (ops.DatabaseStatus, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return ops.DatabaseStatus{}, err
	}

	return ops.ReadDatabaseStatus(ctx, e, s, noMaintain())
}

// SafetyBackupAvailable says whether a backup can be taken before a
// maintenance action.
func (o FleetOps) SafetyBackupAvailable(env, site string) (bool, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return false, err
	}

	return ops.SafetyBackupAvailable(e, s)
}

// SafetyBackup takes a backup before a maintenance action.
func (o FleetOps) SafetyBackup(ctx context.Context, env, site string, progress ops.Progress) (ops.BackupRun, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return ops.BackupRun{}, err
	}

	return ops.SafetyBackup(ctx, e, s, o.backupOptions(), progress)
}

// UpdateDatabase runs WordPress's database update.
func (o FleetOps) UpdateDatabase(
	ctx context.Context, env, site string, progress ops.Progress,
) (ops.DatabaseUpdate, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return ops.DatabaseUpdate{}, err
	}

	return ops.UpdateDatabase(ctx, e, s, noMaintain(), progress)
}

// Flush flushes a site's object cache and rewrite rules.
func (o FleetOps) Flush(ctx context.Context, env, site string, progress ops.Progress) error {
	e, s, err := o.site(env, site)
	if err != nil {
		return err
	}

	return ops.Flush(ctx, e, s, noMaintain(), progress)
}

// ListPlugins lists a site's installed plugins.
func (o FleetOps) ListPlugins(ctx context.Context, env, site string) ([]ops.Plugin, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return nil, err
	}

	return ops.ListPlugins(ctx, e, s, noMaintain())
}

// SetPlugin turns an installed plugin of a site on or off.
func (o FleetOps) SetPlugin(
	ctx context.Context, env, site, plugin string, active bool, progress ops.Progress,
) (ops.PluginChange, error) {
	e, s, err := o.site(env, site)
	if err != nil {
		return ops.PluginChange{}, err
	}

	return ops.SetPlugin(ctx, e, s, plugin, active, noMaintain(), progress)
}
