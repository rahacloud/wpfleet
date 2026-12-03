package fleet

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// PasswordAlphabet is what a new site's database password is made of. The
// chart wants letters and digits only, because the password passes through
// YAML, shell, SQL and PHP on the way.
const PasswordAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// SaltAlphabet is what a new site's salts are made of: the printable ASCII
// characters without quotes, the backslash and the dollar sign, so nothing
// on the way to wp-config.php has to escape them.
const SaltAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789" +
	"!#%&()*+,-./:;<=>?@[]^_{|}~"

// PasswordLength and SaltLength are the lengths of a new site's secrets.
const (
	PasswordLength = 32
	SaltLength     = 64
)

// MaxNewSiteName is the longest name a new site may have. The chart names
// the site's database user wp_<site>, which MariaDB and the chart allow 32
// characters, and a new site file never names the user itself.
const MaxNewSiteName = 29

// ErrSiteNameTooLong is returned for a new site whose name would make a
// database user the chart refuses.
var ErrSiteNameTooLong = errors.New("a new site's name must be at most 29 characters, " +
	"so that its database user wp_<site> fits in 32")

// minPassword is the shortest database password the chart accepts.
const minPassword = 16

// maxDomain is the longest host name.
const maxDomain = 253

// domainName is a lowercase host name of DNS labels, with at least one dot.
var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// ErrInvalidDomain is returned for a domain that is not a lowercase host
// name.
var ErrInvalidDomain = errors.New("domain must be a lowercase host name such as www.example.com")

// ErrInvalidImageTag is returned for an image tag that a registry would
// refuse.
var ErrInvalidImageTag = errors.New("image tag must be letters, digits, underscores, dots and hyphens, " +
	"at most 128, not starting with a dot or a hyphen")

// imageTag is a tag as the OCI distribution spec allows it.
var imageTag = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// imageRepository is a repository with its registry, as the chart's
// image.repository takes it: no tag, no digest, nothing to quote.
var imageRepository = regexp.MustCompile(`^[a-z0-9]([a-z0-9._:/-]*[a-z0-9])?$`)

// ErrInvalidSecrets is returned for a password or salts that the chart
// would refuse or that would need escaping.
var ErrInvalidSecrets = errors.New("invalid site secrets")

// SaltKeys are the eight WordPress salts of a site, as the chart names them
// under salts.
func SaltKeys() []string {
	return []string{
		"authKey", "secureAuthKey", "loggedInKey", "nonceKey",
		"authSalt", "secureAuthSalt", "loggedInSalt", "nonceSalt",
	}
}

// SiteSecrets are the generated secrets a new site file holds.
type SiteSecrets struct {
	// Password is the site's database password.
	Password string
	// Salts are the eight salts, in the order of SaltKeys.
	Salts []string
}

// validate refuses secrets the chart would refuse or that would need
// escaping in the file.
func (s SiteSecrets) validate() error {
	if len(s.Password) < minPassword || strings.Trim(s.Password, PasswordAlphabet) != "" {
		return fmt.Errorf("%w: the password must be at least %d letters and digits", ErrInvalidSecrets, minPassword)
	}

	if len(s.Salts) != len(SaltKeys()) {
		return fmt.Errorf("%w: %d salts, want %d", ErrInvalidSecrets, len(s.Salts), len(SaltKeys()))
	}

	for i, salt := range s.Salts {
		if salt == "" || strings.Trim(salt, SaltAlphabet) != "" {
			return fmt.Errorf("%w: salt %s is empty or has a character outside the salt alphabet",
				ErrInvalidSecrets, SaltKeys()[i])
		}
	}

	return nil
}

// ValidateDomain reports whether d can be one of a site's domains: a
// lowercase host name with at least one dot, as the ingress takes it.
func ValidateDomain(d string) error {
	if len(d) > maxDomain || !domainName.MatchString(d) {
		return fmt.Errorf("%q: %w", d, ErrInvalidDomain)
	}

	for label := range strings.SplitSeq(d, ".") {
		if len(label) > maxLabel {
			return fmt.Errorf("%q: %w", d, ErrInvalidDomain)
		}
	}

	return nil
}

// ValidateNewSiteName reports whether name can be the name of a new site:
// a lowercase DNS label of at most MaxNewSiteName characters. A site that
// exists may have a longer name when its file names its database user.
func ValidateNewSiteName(name string) error {
	err := ValidateSiteName(name)
	if err != nil {
		return err
	}

	if len(name) > MaxNewSiteName {
		return fmt.Errorf("%q: %w", name, ErrSiteNameTooLong)
	}

	return nil
}

// ValidateImageTag reports whether tag can be an image tag.
func ValidateImageTag(tag string) error {
	if !imageTag.MatchString(tag) {
		return fmt.Errorf("%q: %w", tag, ErrInvalidImageTag)
	}

	return nil
}

// NewSite is a site to add to an environment.
type NewSite struct {
	// Name is the site's name, a DNS label.
	Name string
	// Domains are its public host names, canonical first; none serves it on
	// the host the environment derives from its name.
	Domains []string
	// Image is the image the site runs, already built and pushed; the zero
	// value leaves it to the chart and _shared.yaml.
	Image ImageRef
}

// Validate checks the name, every domain and the image, and refuses a
// repeated domain. The name must be a DNS label of at most MaxNewSiteName
// characters, so the chart can derive the site's database user from it.
func (n NewSite) Validate() error {
	err := ValidateNewSiteName(n.Name)
	if err != nil {
		return err
	}

	err = n.validateImage()
	if err != nil {
		return err
	}

	seen := map[string]bool{}

	for _, d := range n.Domains {
		err := ValidateDomain(d)
		if err != nil {
			return err
		}

		if seen[d] {
			return fmt.Errorf("%q is named twice: %w", d, ErrInvalidDomain)
		}

		seen[d] = true
	}

	return nil
}

// validateImage checks the image of a new site: none, or a repository and
// a tag that need no quoting in the file, and no digest.
func (n NewSite) validateImage() error {
	if n.Image.IsZero() {
		return nil
	}

	if n.Image.Digest != "" || !imageRepository.MatchString(n.Image.Repository) {
		return fmt.Errorf("%w: %q", ErrInvalidImage, n.Image.String())
	}

	return ValidateImageTag(n.Image.Tag)
}

// SiteFilePath is where the site file of name lives in env.
func SiteFilePath(env Environment, name string) string {
	return filepath.Join(env.ValuesDir, name+valuesExt)
}

// SiteFile writes the values file of a new site in the order the fleet's
// site files keep: its name, its domains, the database password, the salts
// and, when it has one, the image block that wpfleet build would append.
// Everything else comes from the environment's _shared.yaml and the chart. The file holds secrets, and it
// says so, so that nobody regenerates it for a running site.
func SiteFile(n NewSite, secrets SiteSecrets) ([]byte, error) {
	err := n.Validate()
	if err != nil {
		return nil, err
	}

	err = secrets.validate()
	if err != nil {
		return nil, err
	}

	var b strings.Builder

	b.WriteString("# The site \"" + n.Name + "\". The file name is the site name.\n")
	b.WriteString("site: " + n.Name + "\n\n")

	if len(n.Domains) == 0 {
		b.WriteString("# Served on <site><hostLabelSuffix>.<domainSuffix> from _shared.yaml.\n")
		b.WriteString("domains: []\n")
	} else {
		b.WriteString("# Public host names, canonical first.\n")
		b.WriteString("domains:\n")

		for _, d := range n.Domains {
			b.WriteString("  - " + d + "\n")
		}
	}

	b.WriteString("\n# Generated by wpfleet. These are the site's own secrets: never regenerate\n")
	b.WriteString("# them for a running site, and keep the fleet repository private.\n")
	b.WriteString("database:\n")
	b.WriteString("  password: " + secrets.Password + "\n\n")
	b.WriteString("# Changing any of these logs every user out.\n")
	b.WriteString("salts:\n")

	for i, key := range SaltKeys() {
		// The salt alphabet has no quote or backslash, so double quotes
		// need no escape and keep YAML from reading a leading symbol.
		b.WriteString("  " + key + ": \"" + secrets.Salts[i] + "\"\n")
	}

	if !n.Image.IsZero() {
		// The tag is quoted so that one such as 1.10 stays a string.
		b.WriteString("image:\n")
		b.WriteString("  repository: " + n.Image.Repository + "\n")
		b.WriteString("  tag: \"" + n.Image.Tag + "\"\n")
	}

	return []byte(b.String()), nil
}
