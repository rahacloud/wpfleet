// Package settings is the allow-list of a site's values that people may
// change without editing a values file: which keys, of what type, within
// which bounds, and the chart's own rules between them. It is pure: the
// infra values package writes what it accepts into a site file, and the
// server and the CLI read it to build a form or parse key=value.
package settings

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
)

// Kind is the type of a setting, which decides how its text is parsed and
// how the UI asks for it.
type Kind string

// The kinds of settings.
const (
	// Bool is true or false.
	Bool Kind = "bool"
	// Int is a whole number within Key.Min and Key.Max.
	Int Kind = "int"
	// Hosts is a list of host names, such as a site's domains.
	Hosts Kind = "hosts"
	// HostPatterns is a list of host names whose first label may be "*".
	HostPatterns Kind = "host-patterns"
	// CPU is a Kubernetes CPU quantity: cores (0.5) or millicores (250m).
	CPU Kind = "cpu"
	// Memory is a Kubernetes memory quantity with a unit, such as 256Mi or
	// 1Gi, at least Key.Least.
	Memory Kind = "memory"
	// PHPSize is a size in PHP's shorthand with a unit, such as 64M, at
	// least Key.Least; -1 when Key.Unlimited allows it.
	PHPSize Kind = "php-size"
	// PHPIni is lines added to php.ini: key = value, comments and blank
	// lines.
	PHPIni Kind = "php-ini"
	// PHPCode is PHP added to wp-config.php, without the opening <?php.
	PHPCode Kind = "php-code"
)

// Group gathers the settings the UI shows together.
type Group string

// The groups, in the order the UI shows them.
const (
	// GroupAddress is how visitors reach the site.
	GroupAddress Group = "address"
	// GroupCapacity is how many pods run and what they may use.
	GroupCapacity Group = "capacity"
	// GroupPHP is PHP's limits.
	GroupPHP Group = "php"
	// GroupWordPress is WordPress's own switches.
	GroupWordPress Group = "wordpress"
	// GroupBackup is the nightly backup.
	GroupBackup Group = "backup"
	// GroupAdvanced is free text added to PHP's and WordPress's
	// configuration, which runs as code.
	GroupAdvanced Group = "advanced"
)

// Groups lists the groups in the order the UI shows them.
func Groups() []Group {
	return []Group{GroupAddress, GroupCapacity, GroupPHP, GroupWordPress, GroupBackup, GroupAdvanced}
}

// The paths of the allowed settings, as dot-separated keys of the chart's
// values.
const (
	PathDomains           = "domains"
	PathIngressEnabled    = "ingress.enabled"
	PathReplicas          = "replicas"
	PathCPURequest        = "resources.requests.cpu"
	PathMemoryRequest     = "resources.requests.memory"
	PathMemoryLimit       = "resources.limits.memory"
	PathPHPMemoryLimit    = "php.memoryLimit"
	PathPHPUploadMax      = "php.uploadMaxFilesize"
	PathPHPMaxExecution   = "php.maxExecutionTime"
	PathDebug             = "wordpress.debug"
	PathBlockExternalHTTP = "wordpress.blockExternalHttp"
	PathAccessibleHosts   = "wordpress.accessibleHosts"
	PathBackupEnabled     = "backup.enabled"
	PathBackupHour        = "backup.hour"
	PathBackupKeepDays    = "backup.keepDays"
	PathPHPExtraIni       = "php.extraIni"
	PathConfigExtra       = "wordpress.configExtra"
)

// Values the constraints read that are not settings themselves.
const (
	pathAccessMode     = "uploads.accessMode"
	pathAutoscaling    = "autoscaling.enabled"
	pathDomainSuffix   = "domainSuffix"
	pathBackupSchedule = "backup.schedule"
	pathBackupBucket   = "backup.s3.bucket"
	pathBackupEndpoint = "backup.s3.endpoint"
	readWriteMany      = "ReadWriteMany"
)

// Bounds of the numeric settings.
const (
	maxReplicas     = 10
	maxExecution    = 3600
	lastHour        = 23
	maxKeepDays     = 365
	maxHostLength   = 253
	maxLabelLength  = 63
	maxListLength   = 20
	millisPerCore   = 1000
	binaryStep      = 1024
	decimalStep     = 1000
	unlimitedPHPMem = "-1"
)

// MaxTextBytes caps a PHPIni or PHPCode value: a few dozen lines is what a
// site needs, and more is code that belongs in the site's repository.
const MaxTextBytes = 8192

// The least amounts the quantities accept: below them the pod or PHP cannot
// run WordPress at all, so a value under them is a typo such as 512 for
// 512Mi, not a choice.
const (
	leastMemory    = "64Mi"
	leastPHPMemory = "32M"
	leastPHPSize   = "1M"
)

// The errors a setting's text or the settings together can be refused with.
// Each one is wrapped in a *FieldError that names the setting.
var (
	// ErrUnknownKey is a key that is not on the allow-list.
	ErrUnknownKey = errors.New("not a setting that can be changed here")
	// ErrSecret is a key that holds a secret, which is never shown or
	// changed this way.
	ErrSecret = errors.New("holds a secret and cannot be changed here")
	// ErrNotBool is a boolean setting given something other than true or
	// false.
	ErrNotBool = errors.New("must be true or false")
	// ErrNotInt is a numeric setting given something other than a whole
	// number.
	ErrNotInt = errors.New("must be a whole number")
	// ErrOutOfRange is a number outside the setting's bounds.
	ErrOutOfRange = errors.New("is out of range")
	// ErrBadHost is a list item that is not a host name.
	ErrBadHost = errors.New("is not a valid host name")
	// ErrTooMany is a list longer than a site needs.
	ErrTooMany = errors.New("has too many entries")
	// ErrBadCPU is not a CPU quantity.
	ErrBadCPU = errors.New("must be cores or millicores, such as 0.5 or 250m")
	// ErrBadMemory is not a memory quantity.
	ErrBadMemory = errors.New("must be an amount of memory, such as 256Mi or 1Gi")
	// ErrBadPHPSize is not a size in PHP's shorthand.
	ErrBadPHPSize = errors.New("must be a size such as 64M or 1G")
	// ErrTooSmall is a memory amount or a PHP size below Key.Least.
	ErrTooSmall = errors.New("is below the least the site can run with")
	// ErrNoDomain is an empty list of domains in an environment without a
	// domainSuffix, which leaves the site no host; the chart refuses to
	// render it.
	ErrNoDomain = errors.New("needs at least one domain, since the environment has no domainSuffix")
	// ErrHostChange is a change of domains that changes the site's main
	// host: the first domain, or the environment's host when there is none.
	// The chart builds the site's URL from it, so the posts, the page
	// builder's data and the caches that name the old host need a
	// search-replace and a fix-up that a save does not run.
	ErrHostChange = errors.New("changes the site's main host, which needs its content moved to the new host")
	// ErrScheduleSet is a backup hour changed where backup.schedule is set,
	// which the chart uses instead of the hour.
	ErrScheduleSet = errors.New("has no effect while backup.schedule is set")
	// ErrNoBackupStorage is the backup turned on where the values name no
	// bucket or no endpoint to copy it to; the chart refuses to render it,
	// so the site could not be deployed at all.
	ErrNoBackupStorage = errors.New("needs backup.s3.bucket and backup.s3.endpoint, which are not set")
	// ErrNeedsSharedStorage is more than one replica, or autoscaling, on an
	// uploads volume only one pod can mount; the chart refuses to render it.
	ErrNeedsSharedStorage = errors.New("more than one replica needs uploads.accessMode ReadWriteMany")
	// ErrLimitBelowRequest is a memory limit lower than the memory request,
	// which Kubernetes refuses.
	ErrLimitBelowRequest = errors.New("the memory limit is lower than the memory request")
	// ErrTooLong is a PHPIni or PHPCode value longer than MaxTextBytes.
	ErrTooLong = errors.New("is too long")
	// ErrControlChar is text with a character that changes how a line reads
	// or where it ends without showing itself: a control character other
	// than a tab or a line break, U+2028 or U+2029, or a format character
	// such as a bidi override, U+FEFF or a zero-width one. No php.ini or PHP
	// line needs one, and each hides what a line does from the person who
	// reads it.
	ErrControlChar = errors.New("holds a control character")
	// ErrNotIni is a php.ini line that is not "key = value", a comment
	// starting with ; or blank. A section header such as [PATH=/x] is refused
	// too: it would change the scope of every line after it.
	ErrNotIni = errors.New("must be key = value lines, comments starting with ; or blank lines")
	// ErrManagedDirective is a php.ini directive that another setting or
	// the chart sets: the line would override it after it, and the form
	// would show a value the site does not run with.
	ErrManagedDirective = errors.New("is set by its own setting or by the platform")
	// ErrDeniedDirective is a php.ini directive that can run code: an
	// extension is native code outside the image's review, a prepended,
	// appended or preloaded file runs on every request or when PHP starts,
	// which would turn an uploaded file into code, opcache.preload_user
	// names the user that preloaded file runs as, and error_log writes text
	// a visitor controls to any path, a .php file among them.
	ErrDeniedDirective = errors.New("can run code and cannot be set here")
	// ErrPHPTag is PHP code with an opening or a closing tag: the chart's
	// file already starts with <?php, a second one, short or long, is a
	// syntax error, and a ?> would send whatever follows it to every
	// visitor.
	ErrPHPTag = errors.New("must leave out <?php, <? and ?>")
	// ErrFileLayout is a valid value that the site file cannot take in
	// place, because its key is written there in a way the editor leaves
	// alone, such as with an anchor or in a flow mapping. The site file's
	// layout has to change in Git first.
	ErrFileLayout = errors.New("is written in the site file in a way this cannot change; change the file in Git")
)

// FieldError is a refusal of one setting.
type FieldError struct {
	// Path is the setting refused.
	Path string
	// Err says why; one of the errors above.
	Err error
}

// Error says which setting was refused and why.
func (e *FieldError) Error() string {
	return e.Path + ": " + e.Err.Error()
}

// Unwrap gives the reason, so errors.Is finds it.
func (e *FieldError) Unwrap() error {
	return e.Err
}

// Key is one setting on the allow-list.
type Key struct {
	// Path is the dot-separated key in the chart's values.
	Path string
	// Kind is its type.
	Kind Kind
	// Group is where the UI shows it.
	Group Group
	// Min and Max bound an Int.
	Min, Max int
	// Unlimited lets a PHPSize be -1.
	Unlimited bool
	// RunsCode says the value runs as code on the site: PHP, or php.ini
	// lines that change how PHP runs it. Only people who may deploy code see
	// and change it.
	RunsCode bool
}

// Keys is the allow-list, in the order the UI shows it. It holds only values
// that are safe to change from a form: no secret (database.password, the
// salts) and nothing that names another object in the cluster (the database
// host, the storage class, the TLS secret). The two that run code
// (php.extraIni and wordpress.configExtra) have RunsCode set, so only people
// who may deploy code change them; htaccess, which can rewrite every request,
// stays off the list.
func Keys() []Key {
	return []Key{
		{Path: PathDomains, Kind: Hosts, Group: GroupAddress, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathIngressEnabled, Kind: Bool, Group: GroupAddress, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathReplicas, Kind: Int, Group: GroupCapacity, Min: 1, Max: maxReplicas, Unlimited: false, RunsCode: false},
		{Path: PathCPURequest, Kind: CPU, Group: GroupCapacity, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathMemoryRequest, Kind: Memory, Group: GroupCapacity, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathMemoryLimit, Kind: Memory, Group: GroupCapacity, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathPHPMemoryLimit, Kind: PHPSize, Group: GroupPHP, Min: 0, Max: 0, Unlimited: true, RunsCode: false},
		{Path: PathPHPUploadMax, Kind: PHPSize, Group: GroupPHP, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathPHPMaxExecution, Kind: Int, Group: GroupPHP, Min: 1, Max: maxExecution, Unlimited: false, RunsCode: false},
		{Path: PathDebug, Kind: Bool, Group: GroupWordPress, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathBlockExternalHTTP, Kind: Bool, Group: GroupWordPress, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{
			Path: PathAccessibleHosts, Kind: HostPatterns, Group: GroupWordPress, Min: 0, Max: 0,
			Unlimited: false, RunsCode: false,
		},
		{Path: PathBackupEnabled, Kind: Bool, Group: GroupBackup, Min: 0, Max: 0, Unlimited: false, RunsCode: false},
		{Path: PathBackupHour, Kind: Int, Group: GroupBackup, Min: 0, Max: lastHour, Unlimited: false, RunsCode: false},
		{
			Path: PathBackupKeepDays, Kind: Int, Group: GroupBackup, Min: 1, Max: maxKeepDays,
			Unlimited: false, RunsCode: false,
		},
		{Path: PathPHPExtraIni, Kind: PHPIni, Group: GroupAdvanced, Min: 0, Max: 0, Unlimited: false, RunsCode: true},
		{Path: PathConfigExtra, Kind: PHPCode, Group: GroupAdvanced, Min: 0, Max: 0, Unlimited: false, RunsCode: true},
	}
}

// IsSecret reports whether path holds a secret of the chart: the database
// password or a salt, or a mapping that holds them.
func IsSecret(path string) bool {
	for _, prefix := range []string{"database.password", "salts"} {
		if path == prefix || strings.HasPrefix(path, prefix+".") {
			return true
		}
	}

	return path == "database"
}

// Find returns the setting at path, refusing a secret with ErrSecret and
// anything else off the allow-list with ErrUnknownKey, each in a
// *FieldError.
func Find(path string) (Key, error) {
	if IsSecret(path) {
		return Key{}, &FieldError{Path: path, Err: ErrSecret}
	}

	keys := Keys()

	i := slices.IndexFunc(keys, func(k Key) bool { return k.Path == path })
	if i < 0 {
		return Key{}, &FieldError{Path: path, Err: ErrUnknownKey}
	}

	return keys[i], nil
}

// Value is a parsed setting.
type Value struct {
	kind Kind
	text string
	num  int
	flag bool
	list []string
}

// Kind is the value's type.
func (v Value) Kind() Kind {
	return v.kind
}

// Bool is a Bool value.
func (v Value) Bool() bool {
	return v.flag
}

// Int is an Int value.
func (v Value) Int() int {
	return v.num
}

// List is a Hosts or HostPatterns value.
func (v Value) List() []string {
	return slices.Clone(v.list)
}

// IsText reports whether the value is free text of several lines.
func (v Value) IsText() bool {
	return v.kind.IsText()
}

// IsText reports whether the kind is free text of several lines: a PHPIni
// or a PHPCode.
func (k Kind) IsText() bool {
	return k == PHPIni || k == PHPCode
}

// IsList reports whether the value is a list.
func (v Value) IsList() bool {
	return v.kind == Hosts || v.kind == HostPatterns
}

// String is the value as text, as key=value takes it back: a list is joined
// with commas.
func (v Value) String() string {
	switch v.kind {
	case Bool:
		return strconv.FormatBool(v.flag)
	case Int:
		return strconv.Itoa(v.num)
	case Hosts, HostPatterns:
		return strings.Join(v.list, ",")
	case CPU, Memory, PHPSize, PHPIni, PHPCode:
		return v.text
	default:
		return v.text
	}
}

// Equal reports whether two values are the same setting.
func (v Value) Equal(o Value) bool {
	return v.kind == o.kind && v.text == o.text && v.num == o.num && v.flag == o.flag && slices.Equal(v.list, o.list)
}

// The formats of the quantities.
var (
	cpuPattern     = regexp.MustCompile(`^(?:[1-9][0-9]*m|[0-9]+(?:\.[0-9]{1,3})?)$`)
	memoryPattern  = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(Ki|Mi|Gi|Ti|k|M|G|T)$`)
	phpSizePattern = regexp.MustCompile(`^[1-9][0-9]*[KMGkmg]$`)
	labelPattern   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)
)

// Parse reads text as a value of the setting, checking its type, format and
// bounds. A list is separated by commas, spaces or line breaks, and empty
// items are dropped; host names are lowercased. Free text is normalised
// (NormalizeText) and checked line by line; empty, it is the value that
// removes the setting from the site file. A refusal is a *FieldError.
func (k Key) Parse(text string) (Value, error) {
	v := Value{kind: k.Kind, text: "", num: 0, flag: false, list: nil}

	if k.Kind.IsText() {
		var err error

		v.text, err = parseText(k.Kind, text)
		if err != nil {
			return Value{}, &FieldError{Path: k.Path, Err: err}
		}

		return v, nil
	}

	text = strings.TrimSpace(text)

	var err error

	switch k.Kind {
	case Bool:
		v.flag, err = parseBool(text)
	case Int:
		v.num, err = k.parseInt(text)
	case Hosts, HostPatterns:
		v.list, err = parseHosts(text, k.Kind == HostPatterns)
	case CPU, Memory, PHPSize:
		v.text, err = k.parseQuantity(text)
	case PHPIni, PHPCode:
	}

	if err != nil {
		return Value{}, &FieldError{Path: k.Path, Err: err}
	}

	return v, nil
}

// parseBool reads true or false, and the words people use for them.
func parseBool(text string) (bool, error) {
	switch strings.ToLower(text) {
	case "true", "on", "yes":
		return true, nil
	case "false", "off", "no":
		return false, nil
	default:
		return false, ErrNotBool
	}
}

// listItems splits the text of a list at commas, spaces and line breaks,
// dropping empty items.
func listItems(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})
}

// parseHosts reads a list of host names; with patterns, the first label may
// be "*".
func parseHosts(text string, patterns bool) ([]string, error) {
	fields := listItems(text)

	list := make([]string, 0, len(fields))

	for _, f := range fields {
		host := strings.ToLower(f)
		if !validHost(host, patterns) {
			return nil, fmt.Errorf("%w: %q", ErrBadHost, f)
		}

		if !slices.Contains(list, host) {
			list = append(list, host)
		}
	}

	if len(list) > maxListLength {
		return nil, fmt.Errorf("%w: at most %d", ErrTooMany, maxListLength)
	}

	return list, nil
}

// validHost reports whether host is a DNS name of at least two labels; with
// patterns its first label may be "*". A site's host may not end in a label
// of digits only, so an IP address, which an Ingress refuses as a host, is
// refused before it is committed.
func validHost(host string, patterns bool) bool {
	if len(host) > maxHostLength {
		return false
	}

	labels := strings.Split(host, ".")
	if len(labels) < 2 { //nolint:mnd // a name and a top-level domain
		return false
	}

	for i, label := range labels {
		if patterns && i == 0 && label == "*" {
			continue
		}

		if len(label) > maxLabelLength || !labelPattern.MatchString(label) {
			return false
		}
	}

	return patterns || !allDigits(labels[len(labels)-1])
}

// allDigits reports whether label is digits only.
func allDigits(label string) bool {
	return strings.Trim(label, "0123456789") == ""
}

// cpuMillis is a CPU quantity in millicores.
func cpuMillis(text string) float64 {
	if n, ok := strings.CutSuffix(text, "m"); ok {
		f, _ := strconv.ParseFloat(n, 64)

		return f
	}

	f, _ := strconv.ParseFloat(text, 64)

	return f * millisPerCore
}

// phpBytes is a size in PHP's shorthand in bytes, a K, M or G being a power
// of 1024 in either case; 0 for text that is not one.
func phpBytes(text string) float64 {
	if !phpSizePattern.MatchString(text) {
		return 0
	}

	n, _ := strconv.ParseFloat(text[:len(text)-1], 64)
	i := strings.Index("kmg", strings.ToLower(text[len(text)-1:]))

	return n * math.Pow(binaryStep, float64(i+1))
}

// memoryBytes is a memory quantity in bytes; 0 for text that is not one.
func memoryBytes(text string) float64 {
	m := memoryPattern.FindStringSubmatch(text)
	if m == nil {
		return 0
	}

	n, _ := strconv.ParseFloat(m[1], 64)

	// A binary suffix is a power of 1024, a decimal one a power of 1000.
	binary := []string{"", "Ki", "Mi", "Gi", "Ti"}
	decimal := []string{"", "k", "M", "G", "T"}

	if i := slices.Index(binary, m[2]); i > 0 {
		return n * math.Pow(binaryStep, float64(i))
	}

	return n * math.Pow(decimalStep, float64(slices.Index(decimal, m[2])))
}

// Reader is what the constraints read from a site's values over the chart's
// defaults, with the changes applied. The infra values package implements
// it; paths are dot-separated.
type Reader interface {
	// String returns the scalar at path as text, or "" when it is missing.
	String(path string) string
	// Bool returns the boolean at path, or false.
	Bool(path string) bool
	// StringSlice returns the list at path with every item as text, or nil.
	StringSlice(path string) []string
}

// Current reads the setting from a site's values, without checking it: a
// value the file holds that the form would refuse is still shown as it is.
func (k Key) Current(r Reader) Value {
	v := Value{kind: k.Kind, text: "", num: 0, flag: false, list: nil}

	switch k.Kind {
	case Bool:
		v.flag = r.Bool(k.Path)
	case Int:
		v.num, _ = strconv.Atoi(r.String(k.Path))
	case Hosts, HostPatterns:
		v.list = slices.Clone(r.StringSlice(k.Path))
	case CPU, Memory, PHPSize:
		v.text = r.String(k.Path)
	case PHPIni, PHPCode:
		v.text = NormalizeText(r.String(k.Path))
	}

	return v
}

// Untouched reports whether text is current as a form shows it, so a field
// the person left alone is not parsed again: a value the file holds that
// Parse would refuse or rewrite, such as a mixed-case host, stays as it is.
// A list matches item by item, whatever separates the items.
func (k Key) Untouched(current Value, text string) bool {
	if current.IsList() {
		return slices.Equal(listItems(text), current.list)
	}

	if current.IsText() {
		return NormalizeText(text) == current.text
	}

	return strings.TrimSpace(text) == current.String()
}

// Ignored reports whether the chart ignores the setting given the rest of r:
// the backup hour while backup.schedule is set. A form shows such a setting
// read-only, and a change to it is refused with ErrScheduleSet.
func (k Key) Ignored(r Reader) bool {
	return k.Path == PathBackupHour && r.String(pathBackupSchedule) != ""
}

// Least is the smallest value a memory amount or a PHP size accepts, as
// text; "" for the other kinds.
func (k Key) Least() string {
	switch {
	case k.Kind == Memory:
		return leastMemory
	case k.Path == PathPHPMemoryLimit:
		return leastPHPMemory
	case k.Kind == PHPSize:
		return leastPHPSize
	default:
		return ""
	}
}

// parseInt reads a whole number within the key's bounds.
func (k Key) parseInt(text string) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, ErrNotInt
	}

	if n < k.Min || n > k.Max {
		return 0, fmt.Errorf("%w: %d to %d", ErrOutOfRange, k.Min, k.Max)
	}

	return n, nil
}

// parseQuantity reads a CPU, memory or PHP size quantity.
func (k Key) parseQuantity(text string) (string, error) {
	switch {
	case k.Kind == CPU:
		if !cpuPattern.MatchString(text) || cpuMillis(text) <= 0 {
			return "", ErrBadCPU
		}
	case k.Kind == Memory:
		return k.atLeast(text, memoryPattern, memoryBytes, ErrBadMemory)
	case k.Unlimited && text == unlimitedPHPMem:
	default:
		return k.atLeast(text, phpSizePattern, phpBytes, ErrBadPHPSize)
	}

	return text, nil
}

// atLeast reads an amount in the format of pattern, refusing one that does
// not match with bad and one below Key.Least, measured by size, with
// ErrTooSmall.
func (k Key) atLeast(text string, pattern *regexp.Regexp, size func(string) float64, bad error) (string, error) {
	if !pattern.MatchString(text) {
		return "", bad
	}

	if size(text) < size(k.Least()) {
		return "", fmt.Errorf("%w: at least %s", ErrTooSmall, k.Least())
	}

	return text, nil
}

// Check applies the chart's rules between settings to a site's values with
// the changes applied: a site needs domains or the environment's
// domainSuffix, more than one replica, or autoscaling, needs a ReadWriteMany
// uploads volume, the memory limit may not be lower than the memory request,
// and the backup needs a bucket and its endpoint. It returns every refusal as
// a *FieldError, joined.
func Check(r Reader) error {
	var errs []error

	if len(r.StringSlice(PathDomains)) == 0 && r.String(pathDomainSuffix) == "" {
		errs = append(errs, &FieldError{Path: PathDomains, Err: ErrNoDomain})
	}

	replicas, _ := strconv.Atoi(r.String(PathReplicas))
	if r.String(pathAccessMode) != readWriteMany && (replicas > 1 || r.Bool(pathAutoscaling)) {
		errs = append(errs, &FieldError{Path: PathReplicas, Err: ErrNeedsSharedStorage})
	}

	request, limit := r.String(PathMemoryRequest), r.String(PathMemoryLimit)
	if request != "" && limit != "" && memoryBytes(limit) > 0 && memoryBytes(limit) < memoryBytes(request) {
		errs = append(errs, &FieldError{Path: PathMemoryLimit, Err: ErrLimitBelowRequest})
	}

	errs = append(errs, checkBackup(r))

	return errors.Join(errs...)
}

// checkBackup refuses a backup turned on without a bucket or its endpoint.
func checkBackup(r Reader) error {
	if r.Bool(PathBackupEnabled) && (r.String(pathBackupBucket) == "" || r.String(pathBackupEndpoint) == "") {
		return &FieldError{Path: PathBackupEnabled, Err: ErrNoBackupStorage}
	}

	return nil
}

// CheckHost refuses, with ErrHostChange, values after a change whose main
// host differs from the one before: the first of domains, else the host the
// chart makes from the environment's domainSuffix (fleet.Host). Adding,
// removing or reordering the other domains keeps the main host and passes.
// Values without a host on either side pass, since Check refuses those.
func CheckHost(before, after Reader) error {
	old, err := fleet.Host(before)
	if err != nil {
		return nil //nolint:nilerr // values without a host are Check's to refuse
	}

	host, err := fleet.Host(after)
	if err != nil || strings.EqualFold(host, old) {
		return nil //nolint:nilerr // values without a host are Check's to refuse
	}

	return &FieldError{Path: PathDomains, Err: fmt.Errorf("%w: %s to %s", ErrHostChange, old, host)}
}

// FieldErrors lists the *FieldError values in err, which may join several
// (errors.Join) at any depth.
func FieldErrors(err error) []*FieldError {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		errs := joined.Unwrap()
		out := make([]*FieldError, 0, len(errs))

		for _, e := range errs {
			out = append(out, FieldErrors(e)...)
		}

		return out
	}

	if fe, ok := errors.AsType[*FieldError](err); ok {
		return []*FieldError{fe}
	}

	return nil
}
