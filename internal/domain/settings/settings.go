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
	// Memory is a Kubernetes memory quantity, such as 256Mi or 1Gi.
	Memory Kind = "memory"
	// PHPSize is a size in PHP's shorthand, such as 64M; -1 when
	// Key.Unlimited allows it.
	PHPSize Kind = "php-size"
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
)

// Groups lists the groups in the order the UI shows them.
func Groups() []Group {
	return []Group{GroupAddress, GroupCapacity, GroupPHP, GroupWordPress, GroupBackup}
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
)

// Values the constraints read that are not settings themselves.
const (
	pathAccessMode  = "uploads.accessMode"
	pathAutoscaling = "autoscaling.enabled"
	readWriteMany   = "ReadWriteMany"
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
	// ErrNeedsSharedStorage is more than one replica, or autoscaling, on an
	// uploads volume only one pod can mount; the chart refuses to render it.
	ErrNeedsSharedStorage = errors.New("more than one replica needs uploads.accessMode ReadWriteMany")
	// ErrLimitBelowRequest is a memory limit lower than the memory request,
	// which Kubernetes refuses.
	ErrLimitBelowRequest = errors.New("the memory limit is lower than the memory request")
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
}

// Keys is the allow-list, in the order the UI shows it. It holds only values
// that are safe to change from a form: no secret (database.password, the
// salts), nothing that names another object in the cluster (the database
// host, the storage class, the TLS secret), and nothing that runs code
// (configExtra, htaccess, php.extraIni).
func Keys() []Key {
	return []Key{
		{Path: PathDomains, Kind: Hosts, Group: GroupAddress, Min: 0, Max: 0, Unlimited: false},
		{Path: PathIngressEnabled, Kind: Bool, Group: GroupAddress, Min: 0, Max: 0, Unlimited: false},
		{Path: PathReplicas, Kind: Int, Group: GroupCapacity, Min: 1, Max: maxReplicas, Unlimited: false},
		{Path: PathCPURequest, Kind: CPU, Group: GroupCapacity, Min: 0, Max: 0, Unlimited: false},
		{Path: PathMemoryRequest, Kind: Memory, Group: GroupCapacity, Min: 0, Max: 0, Unlimited: false},
		{Path: PathMemoryLimit, Kind: Memory, Group: GroupCapacity, Min: 0, Max: 0, Unlimited: false},
		{Path: PathPHPMemoryLimit, Kind: PHPSize, Group: GroupPHP, Min: 0, Max: 0, Unlimited: true},
		{Path: PathPHPUploadMax, Kind: PHPSize, Group: GroupPHP, Min: 0, Max: 0, Unlimited: false},
		{Path: PathPHPMaxExecution, Kind: Int, Group: GroupPHP, Min: 1, Max: maxExecution, Unlimited: false},
		{Path: PathDebug, Kind: Bool, Group: GroupWordPress, Min: 0, Max: 0, Unlimited: false},
		{Path: PathBlockExternalHTTP, Kind: Bool, Group: GroupWordPress, Min: 0, Max: 0, Unlimited: false},
		{Path: PathAccessibleHosts, Kind: HostPatterns, Group: GroupWordPress, Min: 0, Max: 0, Unlimited: false},
		{Path: PathBackupEnabled, Kind: Bool, Group: GroupBackup, Min: 0, Max: 0, Unlimited: false},
		{Path: PathBackupHour, Kind: Int, Group: GroupBackup, Min: 0, Max: lastHour, Unlimited: false},
		{Path: PathBackupKeepDays, Kind: Int, Group: GroupBackup, Min: 1, Max: maxKeepDays, Unlimited: false},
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
	case CPU, Memory, PHPSize:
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
	memoryPattern  = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(Ki|Mi|Gi|Ti|k|M|G|T)?$`)
	phpSizePattern = regexp.MustCompile(`^[1-9][0-9]*[KMG]?$`)
	labelPattern   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)
)

// Parse reads text as a value of the setting, checking its type, format and
// bounds. A list is separated by commas, spaces or line breaks, and empty
// items are dropped; host names are lowercased. A refusal is a *FieldError.
func (k Key) Parse(text string) (Value, error) {
	text = strings.TrimSpace(text)
	v := Value{kind: k.Kind, text: "", num: 0, flag: false, list: nil}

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

// parseHosts reads a list of host names; with patterns, the first label may
// be "*".
func parseHosts(text string, patterns bool) ([]string, error) {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})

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
// patterns its first label may be "*".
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

	return true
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
}

// Current reads the setting from a site's values, without checking it: a
// value the file holds that the form would refuse is still shown as it is.
// lists reads a list setting, which Reader does not.
func (k Key) Current(r Reader, lists func(path string) []string) Value {
	v := Value{kind: k.Kind, text: "", num: 0, flag: false, list: nil}

	switch k.Kind {
	case Bool:
		v.flag = r.Bool(k.Path)
	case Int:
		v.num, _ = strconv.Atoi(r.String(k.Path))
	case Hosts, HostPatterns:
		v.list = slices.Clone(lists(k.Path))
	case CPU, Memory, PHPSize:
		v.text = r.String(k.Path)
	}

	return v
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
		if memoryBytes(text) <= 0 {
			return "", ErrBadMemory
		}
	case k.Unlimited && text == unlimitedPHPMem:
	default:
		if !phpSizePattern.MatchString(text) {
			return "", ErrBadPHPSize
		}
	}

	return text, nil
}

// Check applies the chart's rules between settings to a site's values with
// the changes applied: more than one replica, or autoscaling, needs a
// ReadWriteMany uploads volume, and the memory limit may not be lower than
// the memory request. It returns every refusal as a *FieldError, joined.
func Check(r Reader) error {
	var errs []error

	replicas, _ := strconv.Atoi(r.String(PathReplicas))
	if r.String(pathAccessMode) != readWriteMany && (replicas > 1 || r.Bool(pathAutoscaling)) {
		errs = append(errs, &FieldError{Path: PathReplicas, Err: ErrNeedsSharedStorage})
	}

	request, limit := r.String(PathMemoryRequest), r.String(PathMemoryLimit)
	if request != "" && limit != "" && memoryBytes(limit) > 0 && memoryBytes(limit) < memoryBytes(request) {
		errs = append(errs, &FieldError{Path: PathMemoryLimit, Err: ErrLimitBelowRequest})
	}

	return errors.Join(errs...)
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
