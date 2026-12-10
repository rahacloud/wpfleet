package config_test

import (
	"testing"
	"time"

	"github.com/rahacloud/wpfleet/internal/domain/code"
	"github.com/rahacloud/wpfleet/internal/infra/config"
	"github.com/rahacloud/wpfleet/internal/testutil"
)

// codeFleet is a fleet with development, staging and a live production,
// followed by the given code section.
const codeFleet = `registry: registry.example.com/sites
environments:
  - {name: development, namespace: wp-development}
  - {name: staging, namespace: wp-staging, promoteFrom: development}
  - {name: production, namespace: wp-production, promoteFrom: staging, live: true}
`

func TestCodeDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(writeFleet(t, codeFleet), noEnv)
	testutil.NoError(t, err)
	testutil.True(t, "off without a section", !cfg.Code.Enabled())

	cfg, err = config.Load(writeFleet(t, codeFleet+`code:
  gitlab:
    url: https://git.example.com
    group: web/sites
  deploy: development
`), noEnv)
	testutil.NoError(t, err)
	testutil.True(t, "on", cfg.Code.Enabled())
	testutil.Equal(t, "group", cfg.Code.GitLab.Group, "web/sites")
	testutil.Equal(t, "deploy", cfg.Code.Deploy, "development")
	testutil.Equal(t, "interval", cfg.Code.Interval, time.Minute)
	testutil.Equal(t, "tag length", cfg.Code.TagLength, code.DefaultTagLength)

	cfg, err = config.Load(writeFleet(t, codeFleet+`code:
  gitlab: {url: https://git.example.com, group: web/sites}
  interval: 5m
  tagLength: 12
`), noEnv)
	testutil.NoError(t, err)
	testutil.Equal(t, "no deploy", cfg.Code.Deploy, "")
	testutil.Equal(t, "interval", cfg.Code.Interval, 5*time.Minute)
	testutil.Equal(t, "tag length", cfg.Code.TagLength, 12)
}

// The token is never read from a file or a configuration variable.
func TestCodeTokenIsNotConfiguration(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(writeFleet(t, codeFleet), func() []string {
		return []string{"WPFLEET_GITLAB_TOKEN=glpat-never"}
	})
	testutil.NoError(t, err)
	testutil.True(t, "reserved", config.ReservedEnv(config.EnvGitLabToken))
	testutil.Equal(t, "nothing set", cfg.Code, config.DefaultCode())
}

func TestCodeValidate(t *testing.T) {
	t.Parallel()

	gitlab := "  gitlab: {url: https://git.example.com, group: web/sites}\n"

	tests := map[string]string{
		"the live environment":                 gitlab + "  deploy: production\n",
		"unknown environment \"preview\"":      gitlab + "  deploy: preview\n",
		"code.gitlab.url is empty":             "  gitlab: {group: web/sites}\n  deploy: development\n",
		"code.gitlab.url must be an absolute":  "  gitlab: {url: git.example.com, group: web/sites}\n",
		"without a user, query or fragment":    "  gitlab: {url: \"https://git.example.com/?a=b\", group: web/sites}\n",
		"code.gitlab.group must be a group":    "  gitlab: {url: https://git.example.com}\n",
		"code.interval must be positive":       gitlab + "  interval: 0s\n",
		"code.tagLength must be from 1 to 64":  gitlab + "  tagLength: 0\n",
		"code.tagLength must be from 1 to 64,": gitlab + "  tagLength: 65\n",
	}

	for want, section := range tests {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			_, err := config.Load(writeFleet(t, codeFleet+"code:\n"+section), noEnv)
			testutil.ErrorIs(t, err, config.ErrInvalid)
			testutil.Contains(t, "error", err.Error(), want)
		})
	}

	_, err := config.Load(writeFleet(t, `environments:
  - {name: development, namespace: wp-development}
code:
`+gitlab), noEnv)
	testutil.ErrorIs(t, err, config.ErrInvalid)
	testutil.Contains(t, "no registry", err.Error(), "code needs a registry")
}
