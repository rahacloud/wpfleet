package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/rahacloud/wpfleet/internal/domain/access"
	"github.com/rahacloud/wpfleet/internal/domain/audit"
	"github.com/rahacloud/wpfleet/internal/domain/settings"
	"github.com/rahacloud/wpfleet/internal/infra/gitrepo"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui"
	"github.com/rahacloud/wpfleet/internal/infra/web/ui/i18n"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// SettingsEditor reads and saves the settings of a site from the allow-list
// of the settings package. FleetOps implements it; tests pass a fake.
type SettingsEditor interface {
	// ReadSettings reads a site's settings and the hash of the values they
	// come from, from the fleet as it is now.
	ReadSettings(env, site string) (ops.SiteSettings, error)
	// PlanSettings checks input, a value as text by key, against the site
	// and says what saving it changes, without writing. A hash other than
	// that of the site's values is ops.ErrSettingsChanged; a refused value
	// is ops.ErrInvalidSettings.
	PlanSettings(env, site string, input map[string]string, hash string) (ops.SettingsPlan, error)
	// ApplySettings plans input again in the fleet at dir, which is the
	// clone Repo.Commit hands its edit, writes it and returns the plan and
	// the changed files relative to dir; no files when nothing changes,
	// including when the values moved but already hold every value of
	// input.
	ApplySettings(dir, env, site string, input map[string]string, hash string) (ops.SettingsPlan, []string, error)
}

// errSettingsMoved is the error of a save whose changes differ, in the
// clone, from the ones the person saw, so the commit would not say what it
// did.
var errSettingsMoved = errors.New("the settings changed while saving; try again")

// hashField is the form field that carries the hash of the site's values
// the form was filled from.
const hashField = "hash"

// settingsPage shows a site's settings, for people with configure.
func (s *Server) settingsPage(c *echo.Context) error {
	env, site := c.Param("env"), c.Param("site")
	if s.deps.Settings == nil {
		return echo.ErrNotFound
	}

	if !s.allows(sessionOf(c), env, site, access.Configure) {
		return echo.ErrForbidden
	}

	err := s.viewable(c, env, site)
	if err != nil {
		return err
	}

	view, err := s.settingsView(c, env, site)
	if err != nil {
		return err
	}

	return s.renderSettings(c, http.StatusOK, view)
}

// saveSettings checks the form, commits the changed settings under the
// person's name and deploys the site as a task. A refused value, values that
// changed since the form was filled (or a form that does not say which it
// was filled from), or a form that changes nothing brings the page back
// instead, and nothing is written.
func (s *Server) saveSettings(c *echo.Context) error {
	if s.deps.Settings == nil {
		return echo.ErrNotFound
	}

	t, ok, err := s.prepare(c, ui.ActionConfigure, access.Configure)
	if !ok {
		return err
	}

	ctx := c.Request().Context()
	l := s.lang(c)
	hash := c.FormValue(hashField)
	input := settingsInput(c, s.allows(t.sess, t.env, t.site, access.Deploy))

	// Without the hash nothing says the values the person saw are still the
	// site's, and an empty one would turn the check off.
	if hash == "" {
		s.auditTarget(ctx, t, audit.ResultDenied, "the form did not say which values it was filled from")

		return s.settingsAgain(c, t, http.StatusBadRequest, func(v *ui.SettingsView) {
			v.Error = l.T(i18n.SettingsNoHash)
		})
	}

	plan, err := s.deps.Settings.PlanSettings(t.env, t.site, input, hash)

	switch {
	case errors.Is(err, ops.ErrInvalidSettings):
		refused := settings.FieldErrors(err)
		s.auditTarget(ctx, t, audit.ResultDenied, "invalid settings: "+strings.Join(paths(refused), ", "))

		return s.settingsAgain(c, t, http.StatusBadRequest, func(v *ui.SettingsView) {
			v.Hash, v.Error = hash, l.T(i18n.SettingsInvalid)
			keepTyped(v, input, refused, l)
		})
	case errors.Is(err, ops.ErrSettingsChanged):
		s.auditTarget(ctx, t, audit.ResultDenied, "the site's values changed since the form was loaded")

		return s.settingsAgain(c, t, http.StatusConflict, func(v *ui.SettingsView) {
			v.Error = l.T(i18n.SettingsStale)
		})
	case err != nil:
		s.auditTarget(ctx, t, audit.ResultFailed, joinDetail("planning the settings", err.Error()))

		return err
	case !plan.Changed():
		s.auditTarget(ctx, t, audit.ResultOK, "nothing changed")

		return s.settingsAgain(c, t, http.StatusOK, func(v *ui.SettingsView) {
			v.Notice = l.T(i18n.SettingsUnchanged)
		})
	}

	release, ok, err := s.lock(c, t)
	if !ok {
		return err
	}

	return s.start(c, t.sess, t.env, t.site, t.action, release, func(ctx context.Context, tk *task) outcome {
		return s.configure(ctx, tk, t, plan)
	})
}

// configure commits the plan in the clone, unless the branch already holds
// it, and deploys the commit.
func (s *Server) configure(ctx context.Context, tk *task, t target, plan ops.SettingsPlan) outcome {
	detail := strings.Join(plan.Summary(), "; ")

	tk.lineFor(say(i18n.ReadingSettings), say(i18n.Syncing))

	_, err := s.deps.Repo.Sync(ctx)
	if err != nil {
		return failed(i18n.FailedSync, fmt.Errorf("syncing the fleet repository: %w", err), "", detail)
	}

	tk.lineFor(say(i18n.SavingSettings), say(i18n.CommittingSettings))

	msg := fmt.Sprintf("Change the settings of %s in %s\n\n%s\n\nRequested in wpfleet by %s.\n",
		t.site, t.env, strings.Join(plan.Summary(), "\n"), displayName(t.sess.Identity))
	author := gitrepo.Signature{Name: authorName(t.sess.Identity), Email: t.sess.Identity.Email}

	sha, err := s.deps.Repo.Commit(ctx, msg, author, s.settingsEdit(t, plan))

	switch {
	case errors.Is(err, gitrepo.ErrNothingToCommit):
		tk.lineFor(say(i18n.SettingsAlreadySet), say(i18n.SettingsAlreadySet))

		sha, err = s.deps.Repo.Sync(ctx)
		if err != nil {
			return failed(i18n.FailedSync, fmt.Errorf("syncing the fleet repository: %w", err), "", detail)
		}
	case errors.Is(err, ops.ErrSettingsChanged), errors.Is(err, errSettingsMoved):
		return failed(i18n.FailedSettingsStale, err, "", detail)
	case err != nil:
		return failed(i18n.FailedSettings, fmt.Errorf("committing the settings: %w", err), "", detail)
	default:
		tk.lineFor(say(i18n.SettingsSaved), say(i18n.SettingsCommitted, names(ui.ShortSHA(sha))...))
	}

	return s.deployAt(ctx, tk, t, sha, detail)
}

// settingsEdit applies the plan in the clone. It changes nothing when the
// branch already holds the settings, and refuses changes other than the
// ones the commit message describes.
func (s *Server) settingsEdit(t target, plan ops.SettingsPlan) gitrepo.Edit {
	return func(dir string) ([]string, error) {
		applied, files, err := s.deps.Settings.ApplySettings(dir, t.env, t.site, plan.Assignments(), plan.Hash)
		if err != nil || !applied.Changed() {
			return nil, err // no files: the branch already has these settings
		}

		if !applied.SameChanges(plan) {
			return nil, fmt.Errorf("%w: %s", errSettingsMoved, strings.Join(applied.Summary(), "; "))
		}

		return files, nil
	}
}

// settingsAgain renders the settings page as the site is now, changed by
// change, with status.
func (s *Server) settingsAgain(c *echo.Context, t target, status int, change func(*ui.SettingsView)) error {
	view, err := s.settingsView(c, t.env, t.site)
	if err != nil {
		return err
	}

	change(&view)

	return s.renderSettings(c, status, view)
}

// settingsView builds the settings page of site in env from its settings as
// they are now.
func (s *Server) settingsView(c *echo.Context, env, site string) (ui.SettingsView, error) {
	current, err := s.deps.Settings.ReadSettings(env, site)
	if err != nil {
		return ui.SettingsView{}, err
	}

	environment, _, err := s.environment(env)
	if err != nil {
		return ui.SettingsView{}, err
	}

	sess := sessionOf(c)
	l := s.lang(c)
	view := ui.SettingsView{
		Env: env, Site: site, EnvLabel: environment.In(l), Live: environment.Live, CSRF: sess.CSRF,
		Hash: current.Hash, Engineering: s.allows(sess, env, site, access.Deploy),
		Groups: make([]ui.SettingsGroup, 0, len(settings.Groups())), Error: "", Notice: "",
	}

	for _, g := range settings.Groups() {
		group := ui.SettingsGroup{Title: l.T(groupTitle(g)), Fields: nil}

		for _, f := range current.Fields {
			if f.Group == g && (view.Engineering || !f.RunsCode) {
				group.Fields = append(group.Fields, settingsField(l, f))
			}
		}

		if len(group.Fields) > 0 {
			view.Groups = append(view.Groups, group)
		}
	}

	return view, nil
}

// renderSettings writes the settings page.
func (s *Server) renderSettings(c *echo.Context, status int, view ui.SettingsView) error {
	l := s.lang(c)

	return render(c, status, ui.SettingsPage(s.page(c, l.T(i18n.SettingsTitle, view.Site)), view))
}

// settingsInput reads the allowed settings the form sent; anything else in
// the form is ignored, and so are the settings that run code unless code is
// true: the person may deploy code, so the page showed them.
func settingsInput(c *echo.Context, code bool) map[string]string {
	r := c.Request()
	_ = r.ParseForm() // a body the form cannot parse sends no settings

	input := map[string]string{}

	for _, k := range settings.Keys() {
		if k.RunsCode && !code {
			continue
		}

		if v, ok := r.PostForm[k.Path]; ok && len(v) > 0 {
			input[k.Path] = v[0]
		}
	}

	return input
}

// keepTyped puts what the person typed back in the form, and the refusal of
// each value under its field.
func keepTyped(v *ui.SettingsView, input map[string]string, refused []*settings.FieldError, l i18n.Lang) {
	for gi := range v.Groups {
		for fi := range v.Groups[gi].Fields {
			f := &v.Groups[gi].Fields[fi]

			if typed, ok := input[f.Path]; ok {
				f.Value = typed
			}

			i := slices.IndexFunc(refused, func(e *settings.FieldError) bool { return e.Path == f.Path })
			if i >= 0 {
				f.Error = settingError(l, f.Min, f.Max, f.Least, refused[i].Err)
			}
		}
	}
}

// paths are the settings refused.
func paths(refused []*settings.FieldError) []string {
	out := make([]string, 0, len(refused))
	for _, e := range refused {
		out = append(out, e.Path)
	}

	return out
}

// settingsField is one setting as the page shows it.
func settingsField(l i18n.Lang, f ops.SettingField) ui.SettingsField {
	label, help := settingTexts(f.Path)
	field := ui.SettingsField{
		Path: f.Path, Label: l.T(label), Help: l.T(help), Input: ui.InputText, Value: f.Value.String(),
		Min: f.Min, Max: f.Max, Least: f.Least(), Inherited: !f.InFile, Ignored: f.Ignored, Error: "",
	}

	switch f.Kind {
	case settings.Bool:
		field.Input = ui.InputSwitch
	case settings.Int:
		field.Input = ui.InputNumber
	case settings.Hosts, settings.HostPatterns:
		field.Input, field.Value = ui.InputList, strings.Join(f.Value.List(), "\n")
	case settings.PHPIni, settings.PHPCode:
		field.Input = ui.InputCode
	case settings.CPU, settings.Memory, settings.PHPSize:
	}

	return field
}

// settingError says in l why a value was refused; lowest and highest bound a
// number, least a quantity, and a refused line of php.ini is named.
func settingError(l i18n.Lang, lowest, highest int, least string, err error) string {
	if le, ok := errors.AsType[*settings.LineError](err); ok {
		line := l.Int(le.Line)

		switch {
		case errors.Is(le, settings.ErrManagedDirective):
			return l.T(i18n.SettingErrManagedDirective, le.Directive, line)
		case errors.Is(le, settings.ErrDeniedDirective):
			return l.T(i18n.SettingErrDeniedDirective, le.Directive, line)
		default:
			return l.T(i18n.SettingErrNotIni, line)
		}
	}

	if errors.Is(err, settings.ErrTooLong) {
		return l.T(i18n.SettingErrTooLong, l.Int(settings.MaxTextBytes))
	}

	texts := []struct {
		err error
		key i18n.Key
	}{
		{settings.ErrNotBool, i18n.SettingErrBool},
		{settings.ErrNotInt, i18n.SettingErrInt},
		{settings.ErrBadHost, i18n.SettingErrHost},
		{settings.ErrTooMany, i18n.SettingErrTooMany},
		{settings.ErrBadCPU, i18n.SettingErrCPU},
		{settings.ErrBadMemory, i18n.SettingErrMemory},
		{settings.ErrBadPHPSize, i18n.SettingErrPHPSize},
		{settings.ErrNeedsSharedStorage, i18n.SettingErrSharedStorage},
		{settings.ErrLimitBelowRequest, i18n.SettingErrLimit},
		{settings.ErrNoDomain, i18n.SettingErrNoDomain},
		{settings.ErrScheduleSet, i18n.SettingErrScheduleSet},
		{settings.ErrNoBackupStorage, i18n.SettingErrNoBackupStorage},
		{settings.ErrHostChange, i18n.SettingErrHostChange},
		{settings.ErrControlChar, i18n.SettingErrControlChar},
		{settings.ErrPHPTag, i18n.SettingErrPHPTag},
		{settings.ErrFileLayout, i18n.SettingErrFileLayout},
	}

	if errors.Is(err, settings.ErrOutOfRange) {
		return l.T(i18n.SettingErrRange, l.Int(lowest), l.Int(highest))
	}

	if errors.Is(err, settings.ErrTooSmall) {
		return l.T(i18n.SettingErrTooSmall, least)
	}

	for _, t := range texts {
		if errors.Is(err, t.err) {
			return l.T(t.key)
		}
	}

	return l.T(i18n.SettingErrInvalid)
}

// groupTitle heads a group of settings.
func groupTitle(g settings.Group) i18n.Key {
	switch g {
	case settings.GroupAddress:
		return i18n.SettingsGroupAddress
	case settings.GroupCapacity:
		return i18n.SettingsGroupCapacity
	case settings.GroupPHP:
		return i18n.SettingsGroupPHP
	case settings.GroupWordPress:
		return i18n.SettingsGroupWordPress
	case settings.GroupBackup:
		return i18n.SettingsGroupBackup
	case settings.GroupAdvanced:
		return i18n.SettingsGroupAdvanced
	default:
		return i18n.SettingsGroupWordPress
	}
}

// settingTexts are the label and the help of a setting.
func settingTexts(path string) (i18n.Key, i18n.Key) {
	texts := []struct {
		path        string
		label, help i18n.Key
	}{
		{settings.PathDomains, i18n.SettingDomains, i18n.SettingDomainsHelp},
		{settings.PathIngressEnabled, i18n.SettingIngress, i18n.SettingIngressHelp},
		{settings.PathReplicas, i18n.SettingReplicas, i18n.SettingReplicasHelp},
		{settings.PathCPURequest, i18n.SettingCPURequest, i18n.SettingCPURequestHelp},
		{settings.PathMemoryRequest, i18n.SettingMemoryRequest, i18n.SettingMemoryRequestHelp},
		{settings.PathMemoryLimit, i18n.SettingMemoryLimit, i18n.SettingMemoryLimitHelp},
		{settings.PathPHPMemoryLimit, i18n.SettingPHPMemory, i18n.SettingPHPMemoryHelp},
		{settings.PathPHPUploadMax, i18n.SettingPHPUpload, i18n.SettingPHPUploadHelp},
		{settings.PathPHPMaxExecution, i18n.SettingPHPTime, i18n.SettingPHPTimeHelp},
		{settings.PathDebug, i18n.SettingDebug, i18n.SettingDebugHelp},
		{settings.PathBlockExternalHTTP, i18n.SettingBlockHTTP, i18n.SettingBlockHTTPHelp},
		{settings.PathAccessibleHosts, i18n.SettingAccessibleHosts, i18n.SettingAccessibleHostsHelp},
		{settings.PathBackupEnabled, i18n.SettingBackup, i18n.SettingBackupHelp},
		{settings.PathBackupHour, i18n.SettingBackupHour, i18n.SettingBackupHourHelp},
		{settings.PathBackupKeepDays, i18n.SettingKeepDays, i18n.SettingKeepDaysHelp},
		{settings.PathPHPExtraIni, i18n.SettingPHPExtraIni, i18n.SettingPHPExtraIniHelp},
		{settings.PathConfigExtra, i18n.SettingConfigExtra, i18n.SettingConfigExtraHelp},
	}

	for _, t := range texts {
		if t.path == path {
			return t.label, t.help
		}
	}

	return i18n.SettingErrInvalid, i18n.SettingErrInvalid
}
