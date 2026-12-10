// Package localsite writes the files of a site's local copy, which wpfleet
// clone makes: the Docker Compose file that runs it on localhost, the README
// beside it, and the wp-config.php that wp-cli uses while clone cleans the
// database. It is pure: the command makes the secrets and writes the files.
package localsite

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Names and paths the local copy uses.
const (
	// DatabaseName and DatabaseUser are the local database and its user.
	DatabaseName = "wordpress"
	DatabaseUser = "wordpress"
	// DumpFile is the database dump in the copy's directory, which the
	// database service loads the first time it starts.
	DumpFile = "database.sql"
	// UploadsDir is the uploads directory in the copy's directory.
	UploadsDir = "uploads"
	// ComposeFile and ReadmeFile are the files Compose and people read.
	ComposeFile = "compose.yaml"
	ReadmeFile  = "README.md"
	// DocumentRoot is WordPress's directory in the official image.
	DocumentRoot = "/var/www/html"
	// seedDir is where the database service sees the dump before it copies
	// it into /docker-entrypoint-initdb.d.
	seedDir = "/wpfleet"
)

// MaxPort is the highest TCP port.
const MaxPort = 65535

// saltEnv are the official image's variables for the eight salts, in the
// order of fleet.SaltKeys.
func saltEnv() []string {
	return []string{
		"WORDPRESS_AUTH_KEY", "WORDPRESS_SECURE_AUTH_KEY", "WORDPRESS_LOGGED_IN_KEY", "WORDPRESS_NONCE_KEY",
		"WORDPRESS_AUTH_SALT", "WORDPRESS_SECURE_AUTH_SALT", "WORDPRESS_LOGGED_IN_SALT", "WORDPRESS_NONCE_SALT",
	}
}

// ErrInvalidPort is returned for a port outside 1 to 65535.
var ErrInvalidPort = errors.New("port must be between 1 and 65535")

// ErrInvalidSpec is returned for a local copy that lacks something its files
// need, or holds a value they cannot carry.
var ErrInvalidSpec = errors.New("invalid local copy")

// alnum is what the local database passwords are made of.
const alnum = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// ValidatePort reports whether port can be the local port.
func ValidatePort(port int) error {
	if port < 1 || port > MaxPort {
		return fmt.Errorf("%d: %w", port, ErrInvalidPort)
	}

	return nil
}

// URL is the address of a local copy on port.
func URL(port int) string {
	return "http://localhost:" + strconv.Itoa(port)
}

// Host is the host and port of a local copy, as URL has it without the
// scheme.
func Host(port int) string {
	return "localhost:" + strconv.Itoa(port)
}

// Spec is a local copy.
type Spec struct {
	// Site and Env say what the copy was made from.
	Site, Env string
	// Image is the image of the WordPress service: the site's own, or with
	// Source the base image.
	Image string
	// Source is the absolute path of the site's code tree, mounted at the
	// document root; empty runs the code of Image.
	Source string
	// DatabaseImage is the MariaDB image of the database service.
	DatabaseImage string
	// Port is the port on localhost that serves the site.
	Port int
	// TablePrefix is the site's database.tablePrefix.
	TablePrefix string
	// DatabasePassword is the local database user's password, made for the
	// copy; never the environment's.
	DatabasePassword string
	// Salts are the eight salts, in the order of fleet.SaltKeys, made for
	// the copy; never the environment's.
	Salts []string
	// Anonymized says that the personal data was replaced.
	Anonymized bool
	// Uploads says that the uploads were copied.
	Uploads bool
}

// validate refuses a spec its files cannot carry.
func (s Spec) validate() error {
	var errs []error

	if s.Site == "" || s.Image == "" || s.DatabaseImage == "" || s.TablePrefix == "" {
		errs = append(errs, fmt.Errorf("%w: the site, the images and the table prefix are required", ErrInvalidSpec))
	}

	if s.DatabasePassword == "" || strings.Trim(s.DatabasePassword, alnum) != "" {
		errs = append(errs, fmt.Errorf("%w: the database password must be letters and digits", ErrInvalidSpec))
	}

	if len(s.Salts) != len(saltEnv()) {
		errs = append(errs, fmt.Errorf("%w: %d salts, want %d", ErrInvalidSpec, len(s.Salts), len(saltEnv())))
	}

	if strings.ContainsAny(s.Source, ":\n") {
		errs = append(errs, fmt.Errorf("%w: a source path with ':' or a line end cannot be mounted", ErrInvalidSpec))
	}

	err := ValidatePort(s.Port)
	if err != nil {
		errs = append(errs, fmt.Errorf("%w: %w", ErrInvalidSpec, err))
	}

	return errors.Join(errs...)
}

// escape doubles every $ so that Compose does not read it as a variable.
func escape(s string) string {
	return strings.ReplaceAll(s, "$", "$$")
}

// seedCommand is the database service's entrypoint: it copies the dump into
// the init directory as root, readable by the mysql user the image's
// entrypoint switches to, because the bind-mounted file is the developer's
// and mode 0600.
func seedCommand() string {
	return "cp " + seedDir + "/" + DumpFile + " /docker-entrypoint-initdb.d/ && " +
		"chown mysql:mysql /docker-entrypoint-initdb.d/" + DumpFile + " && " +
		"exec docker-entrypoint.sh mariadbd"
}

// configExtra is WORDPRESS_CONFIG_EXTRA: the local address and the
// environment type, which tells plugins that this is not a public site.
func configExtra(port int) string {
	u := URL(port)

	return "define('WP_HOME', '" + u + "'); define('WP_SITEURL', '" + u + "'); " +
		"define('WP_ENVIRONMENT_TYPE', 'local');"
}

// composeFile is the part of the Compose file format the copy uses.
type composeFile struct {
	Services map[string]service  `yaml:"services"`
	Volumes  map[string]struct{} `yaml:"volumes"`
}

// service is one service of the Compose file.
type service struct {
	Image       string                `yaml:"image"`
	Entrypoint  []string              `yaml:"entrypoint,omitempty"`
	DependsOn   map[string]dependency `yaml:"depends_on,omitempty"`
	Ports       []string              `yaml:"ports,omitempty"`
	Environment map[string]string     `yaml:"environment"`
	Volumes     []string              `yaml:"volumes"`
	Healthcheck *healthcheck          `yaml:"healthcheck,omitempty"`
}

// dependency is a service another one waits for.
type dependency struct {
	Condition string `yaml:"condition"`
}

// healthcheck is a service's health check.
type healthcheck struct {
	Test     []string `yaml:"test"`
	Interval string   `yaml:"interval"`
	Timeout  string   `yaml:"timeout"`
	Retries  int      `yaml:"retries"`
}

// yamlIndent is the indentation of the Compose file.
const yamlIndent = 2

// healthRetries is how many failed checks the database may have, five
// seconds apart: loading a large dump takes a while, and the check fails
// until it is done.
const healthRetries = 720

// database is the db service: MariaDB, which loads the dump the first time
// and keeps its data in a named volume.
func database(s Spec) service {
	return service{
		Image:      escape(s.DatabaseImage),
		Entrypoint: []string{"sh", "-c", seedCommand()},
		DependsOn:  nil,
		Ports:      nil,
		Environment: map[string]string{
			"MARIADB_DATABASE":             DatabaseName,
			"MARIADB_USER":                 DatabaseUser,
			"MARIADB_PASSWORD":             s.DatabasePassword,
			"MARIADB_RANDOM_ROOT_PASSWORD": "1",
		},
		Volumes: []string{"./" + DumpFile + ":" + seedDir + "/" + DumpFile + ":ro", "db:/var/lib/mysql"},
		Healthcheck: &healthcheck{
			Test:     []string{"CMD", "healthcheck.sh", "--connect", "--innodb_initialized"},
			Interval: "5s",
			Timeout:  "5s",
			Retries:  healthRetries,
		},
	}
}

// wordpress is the wordpress service: the image, with the code tree when
// there is one, the uploads, and the local database and salts.
func wordpress(s Spec) service {
	env := map[string]string{
		"WORDPRESS_DB_HOST":      "db",
		"WORDPRESS_DB_NAME":      DatabaseName,
		"WORDPRESS_DB_USER":      DatabaseUser,
		"WORDPRESS_DB_PASSWORD":  s.DatabasePassword,
		"WORDPRESS_TABLE_PREFIX": s.TablePrefix,
		"WORDPRESS_CONFIG_EXTRA": configExtra(s.Port),
	}

	for i, name := range saltEnv() {
		env[name] = escape(s.Salts[i])
	}

	var volumes []string
	if s.Source != "" {
		volumes = append(volumes, escape(s.Source)+":"+DocumentRoot)
	}

	volumes = append(volumes, "./"+UploadsDir+":"+DocumentRoot+"/wp-content/uploads")

	return service{
		Image:       escape(s.Image),
		Entrypoint:  nil,
		DependsOn:   map[string]dependency{"db": {Condition: "service_healthy"}},
		Ports:       []string{"127.0.0.1:" + strconv.Itoa(s.Port) + ":80"},
		Environment: env,
		Volumes:     volumes,
		Healthcheck: nil,
	}
}

// Compose renders compose.yaml: a db service that loads the dump the first
// time and keeps its data in a named volume, and a wordpress service on
// 127.0.0.1:<port>, so that the copy is not reachable from the network.
func Compose(s Spec) ([]byte, error) {
	err := s.validate()
	if err != nil {
		return nil, err
	}

	var b bytes.Buffer

	b.WriteString("# A local copy of " + s.Site + " from " + s.Env + ", written by wpfleet clone.\n" +
		"# The database password and the salts were made for this copy.\n")

	enc := yaml.NewEncoder(&b)
	enc.SetIndent(yamlIndent)

	err = errors.Join(enc.Encode(composeFile{
		Services: map[string]service{"db": database(s), "wordpress": wordpress(s)},
		Volumes:  map[string]struct{}{"db": {}},
	}), enc.Close())
	if err != nil {
		return nil, fmt.Errorf("writing the Compose file: %w", err)
	}

	return b.Bytes(), nil
}

// Readme renders README.md for the copy's directory. It names no secret.
func Readme(s Spec) []byte {
	var b strings.Builder

	b.WriteString("# " + s.Site + " from " + s.Env + "\n\n")
	b.WriteString("A local copy that `wpfleet clone` made. Start it with `docker compose up` in this directory and open " +
		URL(s.Port) + ". The first start loads `" + DumpFile + "` into the database, which takes a while for a " +
		"large site; later starts use the `db` volume. `docker compose down -v` removes the copy's database, and " +
		"the next start loads the dump again.\n\n")

	if s.Source != "" {
		b.WriteString("WordPress runs the code tree `" + s.Source + "` on `" + s.Image + "`. When the tree has no " +
			"`wp-config.php`, the image writes one into it from the settings in `" + ComposeFile + "`; a " +
			"`wp-config.php` already in the tree is used as it is.\n\n")
	} else {
		b.WriteString("WordPress runs the site's image `" + s.Image + "`.\n\n")
	}

	if s.Uploads {
		b.WriteString("`" + UploadsDir + "/` holds the site's uploads.\n\n")
	} else {
		b.WriteString("The uploads were not copied, so images and other media are missing.\n\n")
	}

	if s.Anonymized {
		b.WriteString("Personal data was replaced: users' emails, names, URLs, passwords and sessions, commenters' " +
			"details, and WooCommerce's customers and order addresses. Every user's password is the one " +
			"`wpfleet clone` printed. Tables of other plugins, such as form entries, were copied as they are.\n\n")
	} else {
		b.WriteString("This copy holds the personal data of the site's users and customers, as the environment " +
			"has it. Keep it on this machine and delete it when you are done.\n\n")
	}

	b.WriteString("The database password and the salts in `" + ComposeFile + "` were made for this copy; they are " +
		"not the environment's. The site answers only on 127.0.0.1.\n")

	return []byte(b.String())
}

// CLIConfig is the wp-config.php that wp-cli loads WordPress with while
// clone cleans the database: the temporary database at host as root, and
// the site's table prefix. It is mounted beside wp-settings.php.
func CLIConfig(host, password, prefix string) ([]byte, error) {
	switch {
	case password == "" || strings.Trim(password, alnum) != "":
		return nil, fmt.Errorf("%w: the database password must be letters and digits", ErrInvalidSpec)
	case prefix == "" || strings.Trim(prefix, alnum+"_") != "":
		return nil, fmt.Errorf("%w: the table prefix must be letters, digits and underscores", ErrInvalidSpec)
	case host == "" || strings.Trim(host, alnum+".-:") != "":
		return nil, fmt.Errorf("%w: the database host must be a host name", ErrInvalidSpec)
	}

	return []byte(`<?php
// Written by wpfleet clone for wp-cli, against the temporary database.
define('DB_NAME', '` + DatabaseName + `');
define('DB_USER', 'root');
define('DB_PASSWORD', '` + password + `');
define('DB_HOST', '` + host + `');
define('DB_CHARSET', 'utf8mb4');
define('DB_COLLATE', '');
$table_prefix = '` + prefix + `';
if (!defined('ABSPATH')) {
    define('ABSPATH', __DIR__ . '/');
}
require_once ABSPATH . 'wp-settings.php';
`), nil
}
