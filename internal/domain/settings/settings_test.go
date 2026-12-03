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
	accessMode = "uploads.accessMode"
)

// mapReader is a flat test double for settings.Reader.
type mapReader map[string]string

func (m mapReader) String(path string) string { return m[path] }

func (m mapReader) Bool(path string) bool { return m[path] == yes }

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

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path, text, want string
		err              error
	}{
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
		{settings.PathAccessibleHosts, "*.example.com api.example.org", "*.example.com,api.example.org", nil},
		{settings.PathAccessibleHosts, "a.*.example.com", "", settings.ErrBadHost},
		{settings.PathCPURequest, "250m", "250m", nil},
		{settings.PathCPURequest, "0.5", "0.5", nil},
		{settings.PathCPURequest, "0", "", settings.ErrBadCPU},
		{settings.PathCPURequest, "1 core", "", settings.ErrBadCPU},
		{settings.PathMemoryLimit, halfGi, halfGi, nil},
		{settings.PathMemoryLimit, "1G", "1G", nil},
		{settings.PathMemoryLimit, "512MB", "", settings.ErrBadMemory},
		{settings.PathPHPMemoryLimit, "-1", "-1", nil},
		{settings.PathPHPMemoryLimit, "256M", "256M", nil},
		{settings.PathPHPUploadMax, "-1", "", settings.ErrBadPHPSize},
		{settings.PathPHPUploadMax, "64MB", "", settings.ErrBadPHPSize},
	}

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

	r := mapReader{settings.PathReplicas: "1", settings.PathDebug: yes}
	lists := func(string) []string { return []string{"shop.example.com"} }

	for _, tt := range []struct{ path, text string }{
		{settings.PathReplicas, "1"},
		{settings.PathDebug, yes},
		{settings.PathDomains, "shop.example.com"},
	} {
		k, _ := settings.Find(tt.path)

		parsed, err := k.Parse(tt.text)
		if err != nil {
			t.Fatal(err)
		}

		if !k.Current(r, lists).Equal(parsed) {
			t.Errorf("%s: Current = %q, want %q", tt.path, k.Current(r, lists), parsed)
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
			values: mapReader{settings.PathReplicas: "1", accessMode: rwo},
			want:   nil,
		},
		"two replicas on ReadWriteOnce": {
			values: mapReader{settings.PathReplicas: "2", accessMode: rwo},
			want:   []error{settings.ErrNeedsSharedStorage},
		},
		"autoscaling on ReadWriteOnce": {
			values: mapReader{settings.PathReplicas: "1", "autoscaling.enabled": yes, accessMode: rwo},
			want:   []error{settings.ErrNeedsSharedStorage},
		},
		"two replicas on ReadWriteMany": {
			values: mapReader{settings.PathReplicas: "2", accessMode: "ReadWriteMany"},
			want:   nil,
		},
		"limit below request": {
			values: mapReader{settings.PathReplicas: "1", settings.PathMemoryRequest: "1Gi", settings.PathMemoryLimit: halfGi},
			want:   []error{settings.ErrLimitBelowRequest},
		},
		"limit equal to request in other units": {
			values: mapReader{settings.PathReplicas: "1", settings.PathMemoryRequest: "1024Mi", settings.PathMemoryLimit: "1Gi"},
			want:   nil,
		},
		"both": {
			values: mapReader{settings.PathReplicas: "3", settings.PathMemoryRequest: "2G", settings.PathMemoryLimit: "1G"},
			want:   []error{settings.ErrNeedsSharedStorage, settings.ErrLimitBelowRequest},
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
