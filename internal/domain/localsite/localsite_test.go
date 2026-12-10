package localsite_test

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/rahacloud/wpfleet/internal/domain/localsite"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// prefix is the test sites' table prefix.
const prefix = "wp_"

// salts are eight test salts.
func salts() []string {
	// Characters that YAML reads as syntax at the start of a plain scalar.
	return []string{"*&a1", "b2", "c3", "d4", "e5", "f6", "g7", "!{|h8"}
}

func spec() localsite.Spec {
	return localsite.Spec{
		Site:             "blog",
		Env:              "staging",
		Image:            "registry.example.com/sites/blog:20261201-101500",
		Source:           "",
		DatabaseImage:    "docker.io/library/mariadb:11.8",
		Port:             8080,
		TablePrefix:      prefix,
		DatabasePassword: "Localpassword123",
		Salts:            salts(),
		Anonymized:       true,
		Uploads:          true,
	}
}

// compose is the part of compose.yaml the tests read.
type compose struct {
	Services map[string]struct {
		Image       string            `yaml:"image"`
		Entrypoint  []string          `yaml:"entrypoint"`
		Environment map[string]string `yaml:"environment"`
		Volumes     []string          `yaml:"volumes"`
		Ports       []string          `yaml:"ports"`
		DependsOn   map[string]struct {
			Condition string `yaml:"condition"`
		} `yaml:"depends_on"`
	} `yaml:"services"`
	Volumes map[string]struct{} `yaml:"volumes"`
}

func parse(t *testing.T, data []byte) compose {
	t.Helper()

	var c compose

	testutil.NoError(t, yaml.Unmarshal(data, &c))

	return c
}

func TestCompose(t *testing.T) {
	t.Parallel()

	data, err := localsite.Compose(spec())
	testutil.NoError(t, err)

	c := parse(t, data)

	db := c.Services["db"]
	testutil.Equal(t, "db image", db.Image, "docker.io/library/mariadb:11.8")
	testutil.DeepEqual(t, "db volumes", db.Volumes,
		[]string{"./database.sql:/wpfleet/database.sql:ro", "db:/var/lib/mysql"})
	testutil.Equal(t, "db password", db.Environment["MARIADB_PASSWORD"], "Localpassword123")
	testutil.Contains(t, "seed", strings.Join(db.Entrypoint, " "),
		"cp /wpfleet/database.sql /docker-entrypoint-initdb.d/", "exec docker-entrypoint.sh mariadbd")

	wp := c.Services["wordpress"]
	testutil.Equal(t, "site image", wp.Image, spec().Image)
	testutil.DeepEqual(t, "only on loopback", wp.Ports, []string{"127.0.0.1:8080:80"})
	testutil.DeepEqual(t, "uploads only", wp.Volumes, []string{"./uploads:/var/www/html/wp-content/uploads"})
	testutil.Equal(t, "waits for the database", wp.DependsOn["db"].Condition, "service_healthy")
	testutil.Equal(t, "prefix", wp.Environment["WORDPRESS_TABLE_PREFIX"], prefix)
	testutil.Equal(t, "db host", wp.Environment["WORDPRESS_DB_HOST"], "db")
	testutil.Equal(t, "first salt", wp.Environment["WORDPRESS_AUTH_KEY"], "*&a1")
	testutil.Equal(t, "last salt", wp.Environment["WORDPRESS_NONCE_SALT"], "!{|h8")
	testutil.Contains(t, "config extra", wp.Environment["WORDPRESS_CONFIG_EXTRA"],
		"define('WP_HOME', 'http://localhost:8080');", "define('WP_ENVIRONMENT_TYPE', 'local');")

	_, ok := c.Volumes["db"]
	testutil.True(t, "named volume", ok)
}

// With a code tree, the tree is mounted at the document root, and a $ in
// its path is not read by Compose as a variable.
func TestComposeSource(t *testing.T) {
	t.Parallel()

	s := spec()
	s.Source = "/home/dev/sites/blog $HOME"
	s.Image = "docker.io/library/wordpress:7.2.0-php8.5-apache"
	s.Port = 9000

	data, err := localsite.Compose(s)
	testutil.NoError(t, err)
	testutil.Contains(t, "dollar doubled", string(data), `- /home/dev/sites/blog $$HOME:/var/www/html`)

	wp := parse(t, data).Services["wordpress"]
	testutil.DeepEqual(t, "volumes", wp.Volumes, []string{
		"/home/dev/sites/blog $$HOME:/var/www/html", "./uploads:/var/www/html/wp-content/uploads",
	})
	testutil.DeepEqual(t, "port", wp.Ports, []string{"127.0.0.1:9000:80"})
}

func TestComposeRefuses(t *testing.T) {
	t.Parallel()

	for name, edit := range map[string]func(*localsite.Spec){
		"port 0":             func(s *localsite.Spec) { s.Port = 0 },
		"port too high":      func(s *localsite.Spec) { s.Port = 70000 },
		"seven salts":        func(s *localsite.Spec) { s.Salts = s.Salts[1:] },
		"password quote":     func(s *localsite.Spec) { s.DatabasePassword = "pass'word" },
		"no image":           func(s *localsite.Spec) { s.Image = "" },
		"source with colon":  func(s *localsite.Spec) { s.Source = "/srv/a:b" },
		"source with a line": func(s *localsite.Spec) { s.Source = "/srv/a\nb" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := spec()
			edit(&s)

			_, err := localsite.Compose(s)
			testutil.ErrorIs(t, err, localsite.ErrInvalidSpec)
		})
	}
}

func TestValidatePort(t *testing.T) {
	t.Parallel()

	testutil.NoError(t, localsite.ValidatePort(1))
	testutil.NoError(t, localsite.ValidatePort(localsite.MaxPort))
	testutil.ErrorIs(t, localsite.ValidatePort(0), localsite.ErrInvalidPort)
	testutil.ErrorIs(t, localsite.ValidatePort(localsite.MaxPort+1), localsite.ErrInvalidPort)
}

func TestReadme(t *testing.T) {
	t.Parallel()

	s := spec()
	readme := string(localsite.Readme(s))
	testutil.Contains(t, "readme", readme, "# blog from staging", "http://localhost:8080", "Personal data was replaced")
	testutil.NotContains(t, "no password", readme, s.DatabasePassword)
	testutil.NotContains(t, "no salt", readme, "WORDPRESS_AUTH_KEY")

	s.Anonymized, s.Uploads = false, false
	readme = string(localsite.Readme(s))
	testutil.Contains(t, "kept", readme, "holds the personal data", "uploads were not copied")
}

func TestCLIConfig(t *testing.T) {
	t.Parallel()

	php, err := localsite.CLIConfig("wpfleet-db", "Temppassword42", "shop_")
	testutil.NoError(t, err)
	testutil.Contains(t, "config", string(php),
		"define('DB_HOST', 'wpfleet-db');", "define('DB_PASSWORD', 'Temppassword42');", "$table_prefix = 'shop_';",
		"require_once ABSPATH . 'wp-settings.php';")

	for name, args := range map[string][3]string{
		"password quote": {"db", "a'b", prefix},
		"prefix quote":   {"db", "pw", "wp'"},
		"host space":     {"d b", "pw", prefix},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := localsite.CLIConfig(args[0], args[1], args[2])
			testutil.ErrorIs(t, err, localsite.ErrInvalidSpec)
		})
	}
}
