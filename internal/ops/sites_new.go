package ops

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"

	"github.com/rahacloud/wpfleet/internal/domain/fleet"
	"github.com/rahacloud/wpfleet/internal/infra/helm"
)

// ErrSiteExists is returned when a new site's name is already a site of
// the environment.
var ErrSiteExists = errors.New("the environment already has a site by that name")

// ErrNoRegistry is returned when a new site names an image tag but
// wpfleet.yaml names no registry to find the image in.
var ErrNoRegistry = errors.New("wpfleet.yaml has no registry, so a new site cannot name an image tag")

// siteFileMode keeps a new site file, which holds secrets, to its owner.
const siteFileMode = 0o600

// valuesDirMode is the mode of an environment's values directory made for
// its first site.
const valuesDirMode = 0o755

// NewSiteOptions are the options of NewSite.
type NewSiteOptions struct {
	// Domains are the site's public host names, canonical first; none
	// serves it on the host the environment derives from its name.
	Domains []string
	// Tag is the tag of the site's image in the fleet's registry, built and
	// pushed before; empty leaves the image to the chart and _shared.yaml.
	Tag string
	// Random is the source of the password and the salts; nil is
	// crypto/rand.
	Random io.Reader
}

// NewSiteResult is a site file NewSite wrote.
type NewSiteResult struct {
	// Site is the site's name.
	Site string `json:"site"`
	// Env is the environment.
	Env string `json:"env"`
	// File is the site file, the secrets inside it never printed.
	File string `json:"file"`
	// Domains are the site's public host names.
	Domains []string `json:"domains"`
	// Image is the site's image; empty when the site file names none.
	Image string `json:"image,omitempty"`
}

// NewSite adds the site name to the environment env: it writes the site
// file with its domains, its image when opts names a tag, a fresh database
// password and fresh salts, and nothing else, so the rest comes from
// _shared.yaml and the chart. It makes the values directory when the
// environment has none yet, and refuses a name the environment already has
// (ErrSiteExists) rather than replace the secrets of a running site, and a
// host another site of the fleet serves in any environment
// (*HostTakenError). It does not deploy.
func NewSite(f *Fleet, env, name string, opts NewSiteOptions) (NewSiteResult, error) {
	var none NewSiteResult

	e, err := f.Fleet.Environment(env)
	if err != nil {
		return none, err
	}

	site, err := newSiteSpec(f, name, opts)
	if err != nil {
		return none, err
	}

	err = os.MkdirAll(e.ValuesDir, valuesDirMode) //nolint:gosec // only the directory is open; its files are 0600
	if err != nil {
		return none, fmt.Errorf("environment %s: making the values directory: %w", env, err)
	}

	sites, err := f.Sites(e)
	if err != nil {
		return none, err
	}

	if slices.ContainsFunc(sites, func(s fleet.Site) bool { return s.Name == name }) {
		return none, fmt.Errorf("%s in %s: %w", name, env, ErrSiteExists)
	}

	err = CheckNewSiteHosts(f, env, name, opts.Domains)
	if err != nil {
		return none, err
	}

	path, err := writeSiteFile(e, site, opts.Random)
	if err != nil {
		return none, err
	}

	slog.Debug("added a site", "site", name, "env", env, "file", path)

	image := ""
	if !site.Image.IsZero() {
		image = site.Image.String()
	}

	return NewSiteResult{Site: name, Env: env, File: path, Domains: slices.Clone(opts.Domains), Image: image}, nil
}

// newSiteSpec is the new site name with the options, its image in the
// fleet's registry when opts names a tag, once it is valid.
func newSiteSpec(f *Fleet, name string, opts NewSiteOptions) (fleet.NewSite, error) {
	site := fleet.NewSite{
		Name: name, Domains: opts.Domains, Image: fleet.ImageRef{Repository: "", Tag: "", Digest: ""},
	}

	if opts.Tag != "" {
		if f.Fleet.Registry == "" {
			return site, ErrNoRegistry
		}

		site.Image = f.Fleet.Image(name, opts.Tag)
	}

	return site, site.Validate()
}

// writeSiteFile makes the secrets of site from random and writes its site
// file in e, refusing one that exists; it returns the file's path.
func writeSiteFile(e fleet.Environment, site fleet.NewSite, random io.Reader) (string, error) {
	secrets, err := NewSiteSecrets(random)
	if err != nil {
		return "", err
	}

	content, err := fleet.SiteFile(site, secrets)
	if err != nil {
		return "", err
	}

	path := fleet.SiteFilePath(e, site.Name)

	err = createFile(path, content)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%s in %s: %w", site.Name, e.Name, ErrSiteExists)
	}

	return path, err
}

// createFile writes a new file and refuses one that exists, even when it
// appeared since the sites were listed.
func createFile(path string, content []byte) error {
	//nolint:gosec // the path is the fleet's values directory and a site name that passed ValidateSiteName
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, siteFileMode)
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	_, err = file.Write(content)

	return errors.Join(wrapWrite(path, err), wrapWrite(path, file.Close()))
}

// wrapWrite names the file a write error is about.
func wrapWrite(path string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("writing %s: %w", path, err)
}

// NewSiteSecrets makes a database password and eight salts from random, as
// a new site file holds them; nil is crypto/rand. wpfleet clone makes the
// local copy's secrets with it too, so they never come from an environment.
func NewSiteSecrets(random io.Reader) (fleet.SiteSecrets, error) {
	if random == nil {
		random = rand.Reader
	}

	password, err := RandomString(random, fleet.PasswordAlphabet, fleet.PasswordLength)
	if err != nil {
		return fleet.SiteSecrets{}, err
	}

	salts := make([]string, 0, len(fleet.SaltKeys()))

	for range fleet.SaltKeys() {
		salt, err := RandomString(random, fleet.SaltAlphabet, fleet.SaltLength)
		if err != nil {
			return fleet.SiteSecrets{}, err
		}

		salts = append(salts, salt)
	}

	return fleet.SiteSecrets{Password: password, Salts: salts}, nil
}

// byteValues is how many values a byte takes.
const byteValues = 256

// RandomString draws n characters of alphabet from random, each equally
// likely: a byte that would favour the first characters is drawn again.
func RandomString(random io.Reader, alphabet string, n int) (string, error) {
	limit := byteValues - byteValues%len(alphabet)
	out := make([]byte, 0, n)
	buf := make([]byte, n)

	for len(out) < n {
		_, err := io.ReadFull(random, buf)
		if err != nil {
			return "", fmt.Errorf("reading random bytes: %w", err)
		}

		for _, b := range buf {
			if int(b) < limit && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}

	return string(out), nil
}

// ErrPartlyUninstalled is returned when a site's release is gone but some
// of its resources may be left in the cluster, such as a kind the
// environment's credentials may not read. It is helm.ErrPartlyUninstalled.
var ErrPartlyUninstalled = helm.ErrPartlyUninstalled

// Uninstaller removes a site's release. *helm.Client implements it.
type Uninstaller interface {
	// Uninstall removes the release of site and its history; false when
	// there was none, and true with ErrPartlyUninstalled when it is gone
	// but resources may be left.
	Uninstall(site, namespace string) (bool, error)
}

// UninstallOptions are the options of Uninstall.
type UninstallOptions struct {
	// Releases uninstalls; nil uses the environment's Helm client.
	Releases Uninstaller
}

// Uninstall removes the release of site from the environment's cluster,
// with every resource it made except the uploads claim, which the chart
// keeps. The database and the backups in the bucket stay too. It returns
// false when the site had no release, so a removal that stopped halfway
// can run again, and true with ErrPartlyUninstalled when the release is
// gone but some of its resources may be left, which a second run cannot
// see.
func Uninstall(ctx context.Context, env *Env, site fleet.Site, opts UninstallOptions) (bool, error) {
	releases := opts.Releases
	if releases == nil {
		h, err := env.Helm()
		if err != nil {
			return false, err
		}

		releases = h
	}

	removed, err := releases.Uninstall(site.Name, env.Env.Namespace)
	if err != nil {
		return removed, err
	}

	slog.DebugContext(ctx, "uninstalled", "site", site.Name, "env", env.Env.Name, "removed", removed)

	return removed, nil
}

// DeleteSiteFile deletes the site file of name from the environment env
// and returns its path; a site the environment does not have is
// fleet.ErrUnknownSite. Run it after Uninstall: without its file, the site
// can no longer be named to uninstall it.
func DeleteSiteFile(f *Fleet, env, name string) (string, error) {
	e, err := f.Fleet.Environment(env)
	if err != nil {
		return "", err
	}

	selected, err := selectSites(f, e, []string{name})
	if err != nil {
		return "", err
	}

	path := selected[0].File()

	err = os.Remove(path)
	if err != nil {
		return "", fmt.Errorf("deleting %s: %w", path, err)
	}

	return path, nil
}
