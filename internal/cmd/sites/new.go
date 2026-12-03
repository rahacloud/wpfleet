package sites

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/rahacloud/wpfleet/internal/cmd/cmdutil"
	"github.com/rahacloud/wpfleet/internal/ops"
)

// ErrOneNewSite is returned when sites new is not given exactly one site.
var ErrOneNewSite = errors.New("sites new takes exactly one site")

// Flags of sites new.
const (
	// flagDomain names a public host name of the new site.
	flagDomain = "domain"
	// flagTag names the tag of the new site's image in the registry.
	flagTag = "tag"
)

// Headers that sites list, show and new share.
const (
	headerSite  = "site"
	headerEnv   = "env"
	headerImage = "image"
)

// NewResult is a site file sites new wrote, as it prints it.
type NewResult = ops.NewSiteResult

// newCommand builds wpfleet sites new.
func newCommand() *cli.Command {
	//nolint:exhaustruct_v5 // urfave/cli commands are configured by their set fields
	return &cli.Command{
		Name:      "new",
		Usage:     "add a site to --env: write its site file with a fresh database password and salts",
		ArgsUsage: "<site>",
		Description: "Writes environments/<env>/<site>.yaml with the site's name, its --domain host names " +
			"(canonical first; none serves it on the host _shared.yaml derives), the image <registry>/<site>:<tag> " +
			"when --tag names one, and a new database password " +
			"and salts, which it never prints. It refuses a site the environment already has, so the secrets " +
			"of a running site are never replaced, a name longer than 29 characters, and a host that a site of " +
			"any environment already serves. It neither commits nor deploys: commit the file, then run deploy.",
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name:  flagDomain,
				Usage: "a public host name of the site, canonical first; repeat it for more",
			},
			&cli.StringFlag{
				Name:  flagTag,
				Usage: "the tag of an image already pushed to the registry; empty runs the image _shared.yaml or the chart names",
			},
		},
		Action: runNew,
	}
}

// runNew writes the site file of a new site.
func runNew(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return ErrOneNewSite
	}

	env := cmd.String(cmdutil.FlagEnv)
	if env == "" {
		return cmdutil.ErrNoEnv
	}

	f, err := cmdutil.LoadFleet(cmd)
	if err != nil {
		return err
	}

	res, err := ops.NewSite(f, env, cmd.Args().First(), ops.NewSiteOptions{
		Domains: cmd.StringSlice(flagDomain), Tag: cmd.String(flagTag), Random: nil,
	})
	if err != nil {
		return err
	}

	rel, err := filepath.Rel(f.Dir, res.File)
	if err == nil {
		res.File = rel
	}

	return cmdutil.Print(cmd, []NewResult{res},
		cmdutil.Column[NewResult]{Header: headerSite, Value: func(r NewResult) string { return r.Site }},
		cmdutil.Column[NewResult]{Header: headerEnv, Value: func(r NewResult) string { return r.Env }},
		cmdutil.Column[NewResult]{
			Header: "domains", Value: func(r NewResult) string { return strings.Join(r.Domains, ", ") },
		},
		cmdutil.Column[NewResult]{Header: headerImage, Value: func(r NewResult) string { return r.Image }},
		cmdutil.Column[NewResult]{Header: "file", Value: func(r NewResult) string { return r.File }},
	)
}
