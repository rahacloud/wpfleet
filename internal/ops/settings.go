package ops

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/domain/settings"
	"github.com/rahacloud/wpfleet/internal/infra/values"
)

// ErrInvalidSettings wraps the refusal of settings that break a key's type,
// format or bounds, or the chart's rules between keys; settings.FieldErrors
// lists them.
var ErrInvalidSettings = errors.New("invalid settings")

// ErrSettingsChanged is returned when a values file of the site, or the
// chart's defaults, changed since the settings were read, so a save would
// overwrite a change nobody saw or pin an inherited value that is no longer
// the one shown.
var ErrSettingsChanged = errors.New("the site's values changed since its settings were read")

// SettingField is one setting of a site as a form shows it.
type SettingField struct {
	settings.Key

	// Value is the setting as the release sees it: from the site file, else
	// _shared.yaml, else the chart's defaults.
	Value settings.Value
	// InFile says the site file sets it itself.
	InFile bool
	// Ignored says the chart ignores it given the other values, so it is
	// shown but cannot be changed; see settings.Key.Ignored.
	Ignored bool
}

// SiteSettings are the settings of one site in one environment, and the
// hash of the values they come from that a save must still match.
type SiteSettings struct {
	// Site and Env name the site.
	Site, Env string
	// File is the site file.
	File string
	// Hash covers every values file of the site, _shared.yaml with the site
	// file, and the chart's defaults, as they were read: an inherited value
	// the form showed is only current while they are.
	Hash string
	// Fields are the settings, in the order of settings.Keys.
	Fields []SettingField
}

// SettingChange is one setting a save changes.
type SettingChange struct {
	// Key is the setting's path.
	Key string `json:"key"`
	// Old is the value before, as text; New is the value after.
	Old string `json:"old"`
	New string `json:"new"`

	value settings.Value
}

// SettingsPlan is a planned save of a site's settings: what changes, and the
// edit of the site file. Nothing is written until ApplySettings.
type SettingsPlan struct {
	// Site and Env name the site.
	Site string `json:"site"`
	Env  string `json:"env"`
	// File is the site file.
	File string `json:"-"`
	// Hash is the hash of the site's values the plan was made on, as
	// SiteSettings.Hash.
	Hash string `json:"-"`
	// Changes are the settings that change, in the order of settings.Keys.
	Changes []SettingChange `json:"changes"`

	edit values.SettingsEdit
}

// Changed says whether the plan changes anything.
func (p SettingsPlan) Changed() bool {
	return len(p.Changes) > 0
}

// Summary is the changes in one line each, "key: old -> new", for a commit
// message and the audit log; the settings hold no secret.
func (p SettingsPlan) Summary() []string {
	lines := make([]string, 0, len(p.Changes))
	for _, c := range p.Changes {
		lines = append(lines, c.Key+": "+orNone(c.Old)+" -> "+orNone(c.New))
	}

	return lines
}

// orNone writes an empty value as (none).
func orNone(s string) string {
	if s == "" {
		return "(none)"
	}

	return s
}

// SameChanges reports whether two plans change the same settings to the same
// values.
func (p SettingsPlan) SameChanges(o SettingsPlan) bool {
	return slices.EqualFunc(p.Changes, o.Changes, func(a, b SettingChange) bool {
		return a.Key == b.Key && a.Old == b.Old && a.value.Equal(b.value)
	})
}

// Assignments are the changes as key=value input, which PlanSettings takes
// back.
func (p SettingsPlan) Assignments() map[string]string {
	out := make(map[string]string, len(p.Changes))
	for _, c := range p.Changes {
		out[c.Key] = c.New
	}

	return out
}

// SettingsSite finds site in the environment env of the fleet without
// making a kube client, since reading and writing settings only touches the
// site file.
func SettingsSite(f *Fleet, env, site string) (fleet.Site, error) {
	e, err := f.Fleet.Environment(env)
	if err != nil {
		return fleet.Site{}, err
	}

	sites, err := f.Sites(e)
	if err != nil {
		return fleet.Site{}, err
	}

	selected, err := fleet.Select(sites, []string{site})
	if err != nil {
		return fleet.Site{}, err
	}

	return selected[0], nil
}

// ReadSettings reads the settings of a site from its values over the chart's
// defaults, with the hash of the values they come from. Secrets are never
// among them.
func ReadSettings(f *Fleet, site fleet.Site) (SiteSettings, error) {
	digest, merged, own, err := readSite(f, site)
	if err != nil {
		return SiteSettings{}, err
	}

	keys := settings.Keys()
	out := SiteSettings{
		Site: site.Name, Env: site.Env.Name, File: site.File(), Hash: digest,
		Fields: make([]SettingField, 0, len(keys)),
	}

	for _, k := range keys {
		_, inFile := own.Lookup(k.Path)
		out.Fields = append(out.Fields, SettingField{
			Key: k, Value: k.Current(merged), InFile: inFile, Ignored: k.Ignored(merged),
		})
	}

	return out, nil
}

// SettingsOptions are the options of PlanSettings.
type SettingsOptions struct {
	// Hash, when set, must be SiteSettings.Hash of the site as it is now, or
	// the plan is refused with ErrSettingsChanged. The CLI, which reads and
	// writes in one step, leaves it empty.
	Hash string
}

// PlanSettings plans setting the site's values from input, a value as text
// by key. It refuses every key off the allow-list, a secret among them, and
// every value that breaks its key's type, format or bounds or the chart's
// rules between keys, and a change of the site's main host, which needs a
// rehost a save does not run (settings.CheckHost), all at once, wrapped in
// ErrInvalidSettings. A value
// given as the release sees it now is left alone without being parsed, and
// only values that differ are planned; the edit keeps the site file's
// comments and order. It writes nothing.
func PlanSettings(f *Fleet, site fleet.Site, input map[string]string, opts SettingsOptions) (SettingsPlan, error) {
	digest, merged, _, err := readSite(f, site)
	if err != nil {
		return SettingsPlan{}, err
	}

	if opts.Hash != "" && opts.Hash != digest {
		return SettingsPlan{}, fmt.Errorf("%s: %w", site.File(), ErrSettingsChanged)
	}

	changes, errs := parseInput(merged, input)

	after := merged.Tree()
	for _, c := range changes {
		after = values.Merge(after, nestedTree(c.Key, scalarOf(c.value)))
	}

	errs = append(errs, settings.Check(values.New(after)), settings.CheckHost(merged, values.New(after)))

	err = errors.Join(errs...)
	if err != nil {
		return SettingsPlan{}, fmt.Errorf("%w: %w", ErrInvalidSettings, err)
	}

	edits := make([]values.Setting, 0, len(changes))
	for _, c := range changes {
		edits = append(edits, values.Setting{Path: c.Key, Value: scalarOf(c.value)})
	}

	edit, err := values.PlanSettings(site.File(), edits)
	if err != nil {
		return SettingsPlan{}, err
	}

	return SettingsPlan{
		Site: site.Name, Env: site.Env.Name, File: site.File(), Hash: digest, Changes: changes, edit: edit,
	}, nil
}

// ApplySettings writes a plan. A site file that changed since the plan is
// refused with values.ErrChangedOnDisk and left alone.
func ApplySettings(p SettingsPlan) error {
	if !p.Changed() {
		return nil
	}

	return p.edit.Write()
}

// readSite reads the hash of the site's values, the site's values over the
// chart's defaults and the site file's own values.
func readSite(f *Fleet, site fleet.Site) (string, values.Values, values.Values, error) {
	var none values.Values

	defaults, err := chartDefaults(f)
	if err != nil {
		return "", none, none, err
	}

	digest, err := valuesHash(defaults, site.ValuesFiles)
	if err != nil {
		return "", none, none, err
	}

	files, err := values.Load(site.ValuesFiles...)
	if err != nil {
		return "", none, none, err
	}

	own, err := values.Load(site.File())
	if err != nil {
		return "", none, none, err
	}

	return digest, values.New(values.Merge(defaults, files.Tree())), own, nil
}

// valuesHash is the hash, as hex, of everything a site's settings come
// from: the chart's defaults and each values file's bytes, in order. File
// names are left out, so a clone of the fleet in another directory hashes
// the same.
func valuesHash(defaults values.Tree, files []string) (string, error) {
	h := sha256.New()

	encoded, err := json.Marshal(defaults)
	if err != nil {
		return "", fmt.Errorf("encoding the chart's defaults: %w", err)
	}

	writeFramed(h, encoded)

	for _, file := range files {
		data, err := os.ReadFile(file) //nolint:gosec // a values file of the fleet
		if err != nil {
			return "", fmt.Errorf("reading values file: %w", err)
		}

		writeFramed(h, data)
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// writeFramed writes data to h after its length, so two inputs cannot run
// into each other.
func writeFramed(h hash.Hash, data []byte) {
	var size [8]byte

	binary.BigEndian.PutUint64(size[:], uint64(len(data)))
	_, _ = h.Write(size[:]) // a hash.Hash never fails to write
	_, _ = h.Write(data)
}

// parseInput parses every value of input, keys off the allow-list first in
// name order, then the allowed ones in the allow-list's order, and returns
// the ones that change what merged holds. A value given as merged holds it
// is not parsed, and a change to a setting the chart ignores is refused.
func parseInput(merged values.Values, input map[string]string) ([]SettingChange, []error) {
	var errs []error

	for _, path := range slices.Sorted(maps.Keys(input)) {
		_, err := settings.Find(path)
		if err != nil {
			errs = append(errs, err)
		}
	}

	var changes []SettingChange

	for _, k := range settings.Keys() {
		text, ok := input[k.Path]
		if !ok {
			continue
		}

		current := k.Current(merged)
		if k.Untouched(current, text) {
			continue
		}

		v, err := k.Parse(text)
		if err != nil {
			errs = append(errs, err)

			continue
		}

		if current.Equal(v) {
			continue
		}

		if k.Ignored(merged) {
			errs = append(errs, &settings.FieldError{Path: k.Path, Err: settings.ErrScheduleSet})

			continue
		}

		changes = append(changes, SettingChange{Key: k.Path, Old: current.String(), New: v.String(), value: v})
	}

	return changes, errs
}

// scalarOf is a setting's value as the values package writes it.
func scalarOf(v settings.Value) values.Scalar {
	switch v.Kind() {
	case settings.Bool:
		return values.Flag(v.Bool())
	case settings.Int:
		return values.Number(v.Int())
	case settings.Hosts, settings.HostPatterns:
		return values.List(v.List())
	case settings.CPU, settings.Memory, settings.PHPSize:
		return values.Text(v.String())
	default:
		return values.Text(v.String())
	}
}

// nestedTree is a tree holding the value of s at the dot-separated path, as
// values.Load would decode it.
func nestedTree(path string, s values.Scalar) values.Tree {
	keys := strings.Split(path, ".")

	leaf := s.Decoded()
	for i := len(keys) - 1; i > 0; i-- {
		leaf = values.Tree{keys[i]: leaf}
	}

	return values.Tree{keys[0]: leaf}
}
