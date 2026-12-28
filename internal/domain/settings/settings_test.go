package settings_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rahacloud/wpfleet/internal/domain/settings"
)

// Values the tests use more than once.
const (
	yes        = "true"
	halfGi     = "512Mi"
	rwo        = "ReadWriteOnce"
	shopHost   = "shop.example.com"
	leastMi    = "64Mi"
	accessMode = "uploads.accessMode"
)

// mapReader is a flat test double for settings.Reader.
type mapReader map[string]string

func (m mapReader) String(path string) string { return m[path] }

func (m mapReader) Bool(path string) bool { return m[path] == yes }

func (m mapReader) StringSlice(path string) []string {
	if m[path] == "" {
		return nil
	}

	return strings.Split(m[path], ",")
}

// withDomain adds a domain to m, so Check has no reason to refuse the site
// for lacking one.
func withDomain(m mapReader) mapReader {
	m[settings.PathDomains] = shopHost

	return m
}

func TestKeysHoldNoSecret(t *testing.T) {
	t.Parallel()

	for _, k := range settings.Keys() {
		if settings.IsSecret(k.Path) || strings.HasPrefix(k.Path, "database.") || strings.HasPrefix(k.Path, "salts.") {
			t.Errorf("%s is on the allow-list but holds a secret", k.Path)
		}
	}
}

func TestKeysHaveKnownGroups(t *testing.T) {
	t.Parallel()

	groups := map[settings.Group]bool{}
	for _, g := range settings.Groups() {
		groups[g] = true
	}

	for _, k := range settings.Keys() {
		if !groups[k.Group] {
			t.Errorf("%s is in unknown group %q", k.Path, k.Group)
		}
	}
}

func TestFind(t *testing.T) {
	t.Parallel()

	tests := map[string]error{
		"php.memoryLimit":     nil,
		"database.password":   settings.ErrSecret,
		"salts.authKey":       settings.ErrSecret,
		"salts":               settings.ErrSecret,
		"database":            settings.ErrSecret,
		"wordpress.htaccess":  settings.ErrUnknownKey,
		"database.host":       settings.ErrUnknownKey,
		"php.memoryLimitness": settings.ErrUnknownKey,
	}

	for path, want := range tests {
		_, err := settings.Find(path)
		if !errors.Is(err, want) {
			t.Errorf("Find(%q) = %v, want %v", path, err, want)
		}
	}
}

// parseCase is a setting's text and what Parse makes of it.
type parseCase struct {
	path, text, want string
	err              error
}

// parseCases are the cases of TestParse.
func parseCases() []parseCase {
	return []parseCase{
		{settings.PathDebug, "on", yes, nil},
		{settings.PathDebug, " FALSE ", "false", nil},
		{settings.PathDebug, "maybe", "", settings.ErrNotBool},
		{settings.PathReplicas, "2", "2", nil},
		{settings.PathReplicas, "0", "", settings.ErrOutOfRange},
		{settings.PathReplicas, "two", "", settings.ErrNotInt},
		{settings.PathBackupHour, "23", "23", nil},
		{settings.PathBackupHour, "24", "", settings.ErrOutOfRange},
		{
			settings.PathDomains, "Shop.Example.com\nwww.shop.example.com, shop.example.com",
			"shop.example.com,www.shop.example.com", nil,
		},
		{settings.PathDomains, "", "", nil},
		{settings.PathDomains, "localhost", "", settings.ErrBadHost},
		{settings.PathDomains, "*.example.com", "", settings.ErrBadHost},
		{settings.PathDomains, "-bad.example.com", "", settings.ErrBadHost},
		{settings.PathDomains, "10.0.0.1", "", settings.ErrBadHost},
		{settings.PathDomains, "example.123", "", settings.ErrBadHost},
		{settings.PathDomains, "123.example.com", "123.example.com", nil},
		{settings.PathAccessibleHosts, "*.example.com api.example.org", "*.example.com,api.example.org", nil},
		{settings.PathAccessibleHosts, "a.*.example.com", "", settings.ErrBadHost},
		{settings.PathCPURequest, "250m", "250m", nil},
		{settings.PathCPURequest, "0.5", "0.5", nil},
		{settings.PathCPURequest, "0", "", settings.ErrBadCPU},
		{settings.PathCPURequest, "1 core", "", settings.ErrBadCPU},
		{settings.PathMemoryLimit, halfGi, halfGi, nil},
		{settings.PathMemoryLimit, "1G", "1G", nil},
		{settings.PathMemoryLimit, "512MB", "", settings.ErrBadMemory},
		{settings.PathMemoryLimit, "512", "", settings.ErrBadMemory},
		{settings.PathMemoryLimit, "32Mi", "", settings.ErrTooSmall},
		{settings.PathMemoryRequest, leastMi, leastMi, nil},
		{settings.PathPHPMemoryLimit, "-1", "-1", nil},
		{settings.PathPHPMemoryLimit, "256M", "256M", nil},
		{settings.PathPHPMemoryLimit, "256", "", settings.ErrBadPHPSize},
		{settings.PathPHPMemoryLimit, "16M", "", settings.ErrTooSmall},
		{settings.PathPHPMemoryLimit, "1g", "1g", nil},
		{settings.PathPHPUploadMax, "1M", "1M", nil},
		{settings.PathPHPUploadMax, "512K", "", settings.ErrTooSmall},
		{settings.PathPHPUploadMax, "-1", "", settings.ErrBadPHPSize},
		{settings.PathPHPUploadMax, "64MB", "", settings.ErrBadPHPSize},
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := parseCases()

	for _, tt := range tests {
		k, err := settings.Find(tt.path)
		if err != nil {
			t.Fatal(err)
		}

		v, err := k.Parse(tt.text)

		switch {
		case tt.err != nil:
			fe, ok := errors.AsType[*settings.FieldError](err)
			if !errors.Is(err, tt.err) || !ok || fe.Path != tt.path {
				t.Errorf("%s=%q: err = %v, want %v on the field", tt.path, tt.text, err, tt.err)
			}
		case err != nil:
			t.Errorf("%s=%q: %v", tt.path, tt.text, err)
		case v.String() != tt.want:
			t.Errorf("%s=%q = %q, want %q", tt.path, tt.text, v.String(), tt.want)
		}
	}
}

func TestCurrentAndEqual(t *testing.T) {
	t.Parallel()

	r := mapReader{settings.PathReplicas: "1", settings.PathDebug: yes, settings.PathDomains: shopHost}

	for _, tt := range []struct{ path, text string }{
		{settings.PathReplicas, "1"},
		{settings.PathDebug, yes},
		{settings.PathDomains, shopHost},
	} {
		k, _ := settings.Find(tt.path)

		parsed, err := k.Parse(tt.text)
		if err != nil {
			t.Fatal(err)
		}

		if !k.Current(r).Equal(parsed) {
			t.Errorf("%s: Current = %q, want %q", tt.path, k.Current(r), parsed)
		}
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		values mapReader
		want   []error
	}{
		"one replica": {
			values: withDomain(mapReader{settings.PathReplicas: "1", accessMode: rwo}),
			want:   nil,
		},
		"two replicas on ReadWriteOnce": {
			values: withDomain(mapReader{settings.PathReplicas: "2", accessMode: rwo}),
			want:   []error{settings.ErrNeedsSharedStorage},
		},
		"autoscaling on ReadWriteOnce": {
			values: withDomain(mapReader{settings.PathReplicas: "1", "autoscaling.enabled": yes, accessMode: rwo}),
			want:   []error{settings.ErrNeedsSharedStorage},
		},
		"two replicas on ReadWriteMany": {
			values: withDomain(mapReader{settings.PathReplicas: "2", accessMode: "ReadWriteMany"}),
			want:   nil,
		},
		"limit below request": {
			values: withDomain(mapReader{
				settings.PathReplicas: "1", settings.PathMemoryRequest: "1Gi", settings.PathMemoryLimit: halfGi,
			}),
			want: []error{settings.ErrLimitBelowRequest},
		},
		"limit equal to request in other units": {
			values: withDomain(mapReader{
				settings.PathReplicas: "1", settings.PathMemoryRequest: "1024Mi", settings.PathMemoryLimit: "1Gi",
			}),
			want: nil,
		},
		"both": {
			values: withDomain(mapReader{
				settings.PathReplicas: "3", settings.PathMemoryRequest: "2G", settings.PathMemoryLimit: "1G",
			}),
			want: []error{settings.ErrNeedsSharedStorage, settings.ErrLimitBelowRequest},
		},
	}

	for name, tt := range tests {
		got := settings.FieldErrors(settings.Check(tt.values))
		if len(got) != len(tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)

			continue
		}

		for i, want := range tt.want {
			if !errors.Is(got[i], want) {
				t.Errorf("%s: error %d = %v, want %v", name, i, got[i], want)
			}
		}
	}
}

func TestUntouched(t *testing.T) {
	t.Parallel()

	r := mapReader{settings.PathDomains: "Shop.example.com,www.example.com", settings.PathMemoryLimit: "512"}

	tests := []struct {
		path, text string
		want       bool
	}{
		{settings.PathDomains, "Shop.example.com\nwww.example.com", true},
		{settings.PathDomains, "Shop.example.com, www.example.com\n", true},
		{settings.PathDomains, "shop.example.com\nwww.example.com", false},
		{settings.PathMemoryLimit, " 512 ", true},
		{settings.PathMemoryLimit, "512Mi", false},
	}

	for _, tt := range tests {
		k, _ := settings.Find(tt.path)
		if got := k.Untouched(k.Current(r), tt.text); got != tt.want {
			t.Errorf("%s=%q: Untouched = %v, want %v", tt.path, tt.text, got, tt.want)
		}
	}
}

func TestIgnored(t *testing.T) {
	t.Parallel()

	hour, _ := settings.Find(settings.PathBackupHour)
	keep, _ := settings.Find(settings.PathBackupEnabled)

	scheduled := mapReader{"backup.schedule": "0 3 * * *"}
	if !hour.Ignored(scheduled) {
		t.Error("the backup hour is not ignored while backup.schedule is set")
	}

	if hour.Ignored(mapReader{}) || keep.Ignored(scheduled) {
		t.Error("a setting is ignored without a reason")
	}
}

func TestLeast(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]string{
		settings.PathMemoryLimit:    leastMi,
		settings.PathPHPMemoryLimit: "32M",
		settings.PathPHPUploadMax:   "1M",
		settings.PathReplicas:       "",
	} {
		k, _ := settings.Find(path)
		if got := k.Least(); got != want {
			t.Errorf("%s: Least = %q, want %q", path, got, want)
		}
	}
}

func TestCheckNeedsADomainOrASuffix(t *testing.T) {
	t.Parallel()

	got := settings.FieldErrors(settings.Check(mapReader{settings.PathReplicas: "1"}))
	if len(got) != 1 || !errors.Is(got[0], settings.ErrNoDomain) || got[0].Path != settings.PathDomains {
		t.Errorf("no domain and no suffix: got %v, want %v", got, settings.ErrNoDomain)
	}

	err := settings.Check(mapReader{settings.PathReplicas: "1", "domainSuffix": "example.com"})
	if err != nil {
		t.Errorf("no domain but a suffix: %v", err)
	}
}

func TestCheckRefusesABackupWithoutStorage(t *testing.T) {
	t.Parallel()

	const bucket, endpoint = "backup.s3.bucket", "backup.s3.endpoint"

	for name, tc := range map[string]struct {
		values  mapReader
		refused bool
	}{
		"off, no storage": {mapReader{settings.PathBackupEnabled: "false"}, false},
		"on, no storage":  {mapReader{settings.PathBackupEnabled: yes}, true},
		"on, no endpoint": {mapReader{settings.PathBackupEnabled: yes, bucket: "backups"}, true},
		"on, no bucket":   {mapReader{settings.PathBackupEnabled: yes, endpoint: "https://s3.example.com"}, true},
		"on, both": {
			mapReader{settings.PathBackupEnabled: yes, bucket: "backups", endpoint: "https://s3.example.com"}, false,
		},
	} {
		tc.values["domainSuffix"] = "example.com"

		got := settings.FieldErrors(settings.Check(tc.values))
		if !tc.refused {
			if len(got) != 0 {
				t.Errorf("%s: got %v, want no refusal", name, got)
			}

			continue
		}

		if len(got) != 1 || !errors.Is(got[0], settings.ErrNoBackupStorage) || got[0].Path != settings.PathBackupEnabled {
			t.Errorf("%s: got %v, want %v", name, got, settings.ErrNoBackupStorage)
		}
	}
}

func TestCheckHostKeepsTheMainHost(t *testing.T) {
	t.Parallel()

	site := func(domains, suffix string) mapReader {
		return mapReader{"site": "shop", settings.PathDomains: domains, "domainSuffix": suffix}
	}
	before := site("shop.example.com,www.shop.example.com", "")

	for name, after := range map[string]mapReader{
		"another domain added": site("shop.example.com,www.shop.example.com,shop.example.org", ""),
		"another domain gone":  site("shop.example.com", ""),
		"the same in capitals": site("Shop.Example.com,www.shop.example.com", ""),
		"no host left":         site("", ""),
	} {
		err := settings.CheckHost(before, after)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	for name, after := range map[string]mapReader{
		"reordered":            site("www.shop.example.com,shop.example.com", ""),
		"first replaced":       site("shop.example.org,www.shop.example.com", ""),
		"emptied for a suffix": site("", "staging.example.com"),
	} {
		got := settings.FieldErrors(settings.CheckHost(before, after))
		if len(got) != 1 || !errors.Is(got[0], settings.ErrHostChange) || got[0].Path != settings.PathDomains {
			t.Errorf("%s: got %v, want %v", name, got, settings.ErrHostChange)
		}
	}

	suffixed := site("", "staging.example.com")

	err := settings.CheckHost(suffixed, site("shop.staging.example.com,shop.example.com", ""))
	if err != nil {
		t.Errorf("the environment's host kept first: %v", err)
	}

	if !errors.Is(settings.CheckHost(suffixed, site("shop.example.com", "staging.example.com")), settings.ErrHostChange) {
		t.Error("a first domain in place of the environment's host is not refused")
	}
}

// textCases are the cases of TestParseText.
func textCases() []parseCase {
	long := strings.Repeat("; a comment that fills the field\n", 300)

	return []parseCase{
		{settings.PathPHPExtraIni, "", "", nil},
		{settings.PathPHPExtraIni, " \r\n\r\n", "", nil},
		{settings.PathPHPExtraIni, "\r\nmax_input_vars = 5000  \r\n; why\r\n\r\n", "max_input_vars = 5000\n; why\n", nil},
		{settings.PathPHPExtraIni, "session.cookie_secure=On", "session.cookie_secure=On\n", nil},
		{settings.PathPHPExtraIni, "disable_functions = exec,system", "disable_functions = exec,system\n", nil},
		{settings.PathPHPExtraIni, "opcache.jit = tracing\nfoo[0] = 1", "opcache.jit = tracing\nfoo[0] = 1\n", nil},
		{settings.PathPHPExtraIni, "max_input_vars 5000", "", settings.ErrNotIni},
		{settings.PathPHPExtraIni, "# not a php comment", "", settings.ErrNotIni},
		{settings.PathPHPExtraIni, "[PATH=/var/www/html]", "", settings.ErrNotIni},
		{settings.PathPHPExtraIni, "= 1", "", settings.ErrNotIni},
		{settings.PathPHPExtraIni, "memory_limit = 1G", "", settings.ErrManagedDirective},
		{settings.PathPHPExtraIni, "Post_Max_Size = 1G", "", settings.ErrManagedDirective},
		{settings.PathPHPExtraIni, "date.timezone = Asia/Tehran", "", settings.ErrManagedDirective},
		{settings.PathPHPExtraIni, "extension = /tmp/evil.so", "", settings.ErrDeniedDirective},
		{settings.PathPHPExtraIni, "zend_extension=xdebug", "", settings.ErrDeniedDirective},
		{settings.PathPHPExtraIni, "auto_prepend_file = /var/www/html/x.php", "", settings.ErrDeniedDirective},
		{settings.PathPHPExtraIni, "opcache.preload = /tmp/uploads/x.php", "", settings.ErrDeniedDirective},
		{settings.PathPHPExtraIni, "opcache.preload_user = root", "", settings.ErrDeniedDirective},
		{settings.PathPHPExtraIni, "Error_Log = /var/www/html/log.php", "", settings.ErrDeniedDirective},
		{settings.PathPHPExtraIni, "a = 1\x00", "", settings.ErrControlChar},
		{settings.PathPHPExtraIni, "a = 1\u2028b = 2", "", settings.ErrControlChar},
		{settings.PathPHPExtraIni, "a = 1\u2029b = 2", "", settings.ErrControlChar},
		{settings.PathPHPExtraIni, "a = 1\u0085b = 2", "", settings.ErrControlChar},
		{settings.PathPHPExtraIni, "\ufeffa = 1", "", settings.ErrControlChar},
		{settings.PathPHPExtraIni, long, "", settings.ErrTooLong},
		{settings.PathConfigExtra, "define('WP_CACHE', true);", "define('WP_CACHE', true);\n", nil},
		{settings.PathConfigExtra, "if (true) {\n\tdefine('A', 1);\n}\n", "if (true) {\n\tdefine('A', 1);\n}\n", nil},
		{settings.PathConfigExtra, "<?php\ndefine('A', 1);", "", settings.ErrPHPTag},
		{settings.PathConfigExtra, "define('A', 1); ?>", "", settings.ErrPHPTag},
		{settings.PathConfigExtra, "<?= 'hi' ?>", "", settings.ErrPHPTag},
		{settings.PathConfigExtra, "\x1b[31m", "", settings.ErrControlChar},
		{settings.PathConfigExtra, "define('A', 1); // \u202edisabled", "", settings.ErrControlChar},
		{settings.PathConfigExtra, "define('A',\u200b 1);", "", settings.ErrControlChar},
		{settings.PathConfigExtra, "define('A', 1);\u2066x\u2069", "", settings.ErrControlChar},
		{settings.PathConfigExtra, "<? define('A', 1);", "", settings.ErrPHPTag},
		{settings.PathConfigExtra, "  <?\ndefine('A', 1);", "", settings.ErrPHPTag},
		{settings.PathConfigExtra, "<?PHP define('A', 1);", "", settings.ErrPHPTag},
		{settings.PathConfigExtra, "$a = '<b>';\n$b = 1 <=> 2;", "$a = '<b>';\n$b = 1 <=> 2;\n", nil},
		{settings.PathConfigExtra, "define('A', 'é ü');", "define('A', 'é ü');\n", nil},
	}
}

func TestParseText(t *testing.T) {
	t.Parallel()

	tests := textCases()

	for _, tt := range tests {
		k, err := settings.Find(tt.path)
		if err != nil {
			t.Fatal(err)
		}

		v, err := k.Parse(tt.text)

		switch {
		case tt.err != nil:
			if !errors.Is(err, tt.err) {
				t.Errorf("%s=%q: err = %v, want %v", tt.path, tt.text, err, tt.err)
			}
		case err != nil:
			t.Errorf("%s=%q: %v", tt.path, tt.text, err)
		case v.String() != tt.want:
			t.Errorf("%s=%q = %q, want %q", tt.path, tt.text, v.String(), tt.want)
		}
	}
}

func TestTextKeysRunCode(t *testing.T) {
	t.Parallel()

	for _, k := range settings.Keys() {
		if k.Kind.IsText() != k.RunsCode {
			t.Errorf("%s: free text %v, runs code %v", k.Path, k.Kind.IsText(), k.RunsCode)
		}
	}
}

func TestUntouchedText(t *testing.T) {
	t.Parallel()

	k, _ := settings.Find(settings.PathConfigExtra)
	current := k.Current(mapReader{settings.PathConfigExtra: "define('A', 1);\ndefine('B', 2);\n"})

	if !k.Untouched(current, "define('A', 1);\r\ndefine('B', 2);") {
		t.Error("the text a browser sends back as it was shown counts as changed")
	}

	if k.Untouched(current, "define('A', 1);") {
		t.Error("a changed text counts as untouched")
	}
}
