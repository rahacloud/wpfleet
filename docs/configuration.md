# Configuration

`wpfleet.yaml` sits at the root of a fleet repository and describes the fleet: the chart, the registry, the environments and the backup bucket. This page lists every key. The values of each site (its host, image, database, backups and the rest) are not here; they live in the environment's values files and are described in [chart.md](chart.md).

## How configuration loads

wpfleet builds its configuration in this order, each layer over the one before:

1. the defaults in the tables below;
2. `wpfleet.yaml` in the fleet directory (`--fleet`, default `.`);
3. environment variables that start with `WPFLEET_`, with `__` between levels: `WPFLEET_REGISTRY` sets `registry`, and `WPFLEET_BACKUP__S3__BUCKET` sets `backup.s3.bucket`;
4. command-line flags.

A missing `wpfleet.yaml` is an error that names the directory, so a command run from the wrong place says so. After loading, wpfleet checks that every environment has a name and a namespace and labels of at most 40 characters on one line, that no name appears twice, and that every `promoteFrom` names another environment that exists.

A few `WPFLEET_` variables are never configuration keys, because they belong to a flag or hold a secret:

| Variable | Meaning |
| --- | --- |
| `WPFLEET_FLEET` | The fleet directory, like `--fleet`. |
| `WPFLEET_ENV` | The environment, like `--env`. |
| `WPFLEET_OUTPUT` | The output format, like `--output`: `table` or `json`. |
| `WPFLEET_VERBOSE` | Debug logs on stderr, like `--verbose`. |
| `WPFLEET_CONFIG` | The server's own `wpfleet.yaml`, like `wpfleet serve --config`. |
| `WPFLEET_DATA` | The directory for the server's clone of the fleet repository, like `wpfleet serve --data` (default `/var/lib/wpfleet`). |
| `WPFLEET_S3_ACCESS_KEY_ID` | The access key of the backup bucket, for `backup list`, `backup restore` and `copy`. |
| `WPFLEET_S3_SECRET_ACCESS_KEY` | The secret key of the backup bucket. |
| `WPFLEET_GITLAB_TOKEN` | A GitLab token with `read_api` on the group of the sites' code, for the `code` section below. |

Secrets never go in `wpfleet.yaml`. The S3 keys come only from the two variables above, the GitLab token only from `WPFLEET_GITLAB_TOKEN`, and the server reads its own secrets from variables as well (see the `server` section below).

## Top level

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `chart` | string | `""` | The WordPress chart every release uses: a chart directory or a packaged archive, relative to the fleet directory unless absolute. Empty uses the chart embedded in the wpfleet binary, which is what [chart.md](chart.md) describes. Set it only when you maintain a chart of your own. |
| `registry` | string | `""` | Where `wpfleet build` pushes site images, as `<registry>/<site>:<tag>`, for example `registry.example.com/sites`. Only `build` and the `code` section need it; the latter expects each site's pipeline to push there. |
| `build` | map | | Image builds; see below. |
| `wpcli` | map | | Where wpfleet gets wp-cli; see below. |
| `clone` | map | | Local copies made by `wpfleet clone`; see below. |
| `environments` | list | none | The fleet's environments, in order; see below. |
| `backup` | map | | The backup bucket; see below. |
| `code` | map | | Where each site's code lives, and the environment that gets its new builds; see below. |

## build

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `build.base` | string | `docker.io/library/wordpress:7.2.0-php8.5-apache` | The image every site image is built on. `wpfleet build` copies the site's code tree into `/var/www/html` on top of it. |

## wpcli

`admin` and `copy` run wp-cli inside a site's pod, and `clone` runs it on your machine beside its temporary database. wpfleet downloads the phar once to your machine (into `wpfleet/` under your user cache directory), checks its SHA-512, and copies it into the pod, so the pods need no internet access.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `wpcli.url` | string | the wp-cli 2.12.0 release on GitHub | The download URL of `wp-cli.phar`. |
| `wpcli.sha512` | string | the published SHA-512 of the default phar | The phar's SHA-512 in hex. A phar that does not match is refused. Change it together with `url`. |
| `wpcli.allowUnverified` | bool | `false` | Lets an empty `sha512` run the phar unchecked. Leave it off unless you have no published sum to check against. |

## clone

`wpfleet clone` copies a site onto your machine and runs it there with Docker Compose. It cleans the database in a temporary MariaDB container, and the copy's `compose.yaml` runs the same image as its database. The WordPress side uses the site's own image, or `build.base` with `--source`, and wp-cli runs on `build.base`.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `clone.database` | string | `docker.io/library/mariadb:11.8` | The MariaDB image of the temporary database and of the copy's `db` service. Name a mirror of Docker Hub here when Docker Hub is out of reach, for example `mirror.example.com/library/mariadb:11.8`. It must be a MariaDB image of the official image's layout: clone runs its `healthcheck.sh`, `mariadb` and `mariadb-dump`, and the copy loads its dump through `/docker-entrypoint-initdb.d`. |

## environments

Each entry is one environment, usually `development`, `staging` and `production`. Each environment's sites run in one namespace, and every site is one Helm release named after the site.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `name` | string | required | The environment's name, as `--env` takes it. Unique. |
| `namespace` | string | required | The Kubernetes namespace of the environment's sites. wpfleet does not create it. |
| `kubeconfig` | string | `""` | A kubeconfig file, relative to the fleet directory unless absolute. Empty follows the usual rules: `KUBECONFIG`, then `~/.kube/config`. Inside the cluster, the server uses its ServiceAccount when this is empty. |
| `context` | string | `""` | A context in that kubeconfig. Empty uses the current context. |
| `values` | string | `environments/<name>` | The directory of the environment's values files, relative to the fleet directory. It holds `_shared.yaml` and one `<site>.yaml` per site; every `*.yaml` file other than `_shared.yaml` is a site, named by the file name, which must be a DNS label. |
| `promoteFrom` | string | `""` | The environment that `wpfleet promote --to <name>` copies images from. Empty means nothing promotes into this environment. It must name another environment. |
| `label.en`, `label.fa` | string | `""` | How the web UI names the environment to people in English and in Persian, for example `Live site` and `سایت اصلی` for `production`. At most 40 characters, on one line. A language without a label shows the name. Paths, the audit log and the CLI always use the name. |
| `live` | bool | `false` | Marks the environment that visitors see, usually `production`. The web UI shows it with a **Live** badge and warns before a publish into it. Unset everywhere, no environment is marked: wpfleet does not guess it from the end of the `promoteFrom` chain, which is often a staging environment before production exists. |

## backup

The nightly backups themselves are made by a CronJob in each site's release, configured with the chart's `backup` values (see [chart.md](chart.md)). This section tells the commands that read the bucket from your machine (`backup list`, `backup restore` and `copy`) where it is.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `backup.s3.endpoint` | string | `""` | The URL of the S3-compatible service as your machine reaches it, for example `https://s3.example.com`. A restore Job uses the site's own `backup.s3.endpoint` value when it is set, because the cluster may reach the service by another address, and this one otherwise. |
| `backup.s3.bucket` | string | `""` | The bucket's name. It must be the bucket the sites' CronJobs write to. |
| `backup.s3.region` | string | `""` | The bucket's region; most S3-compatible services do not need one. |

## code

When each site's code lives in a GitLab project of its own, whose pipeline builds the image `<registry>/<site>:<tag>` on its default branch, this section tells wpfleet where. `wpfleet sites show` then prints the site's project and its last successful build, the server's site page shows its builds, and the server puts every new successful build on one environment by itself. Leave the section out, or leave `gitlab.url`, `gitlab.group` and `deploy` empty, and it is off. The token comes only from `WPFLEET_GITLAB_TOKEN` (a token with `read_api`); without it, the CLI says so in the code line and the server shows no code and updates nothing.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `code.gitlab.url` | string | `""` | The GitLab instance, for example `https://git.example.com`, with no path to the API. `http` is refused except to a loopback host, since the token would travel in clear. |
| `code.gitlab.group` | string | `""` | The group that holds one project per site, for example `web/sites`: the project of `blog` is `web/sites/blog`. |
| `code.deploy` | string | `""` | The environment that gets every new successful build of a site's default branch, usually `development`. Empty: none, and the builds only show. It must name an environment of the fleet, and not the one with `live: true`. |
| `code.interval` | duration | `1m` | How often the server looks for new builds. |
| `code.tagLength` | int | `8` | An image tag is the first `tagLength` characters of the build's commit, from 1 to 64. The site's pipeline must tag its image the same way. |

The section needs `registry`: the image of a site is `<registry>/<site>`. In the `deploy` environment, the server writes the newest successful build's `image.repository` and `image.tag` into the site file, commits it as `wpfleet` with the pipeline's address in the message, and deploys it. A site waits, and its page says why, while it has no release, its release is failed or pending, it has no successful build, or its file names an image from another repository. The newest build wins: a tag written into the file by hand, or a rollback to an earlier version, is replaced by the newest build at the next look. To keep a site on a version, take its environment out of `deploy` or give the site another `image.repository`. A build whose update failed is not tried again; the next new build is. The server reaches the GitLab host over HTTPS, so a network policy around it must allow that. [design.md](design.md) has the details, in "Automatic updates from the site's code".

## server

`wpfleet serve` runs a web UI over the same operations for people who sign in with single sign-on. It reads this section from its own `wpfleet.yaml`, the file given with `--config` (or `WPFLEET_CONFIG`). That file cannot live in the fleet repository, because it names the repository; it holds the `server` section and the environments, which the access rules are checked against. The fleet itself (environments, kubeconfigs, chart, registry, bucket) is read from the server's clone of the repository, so a push changes what the server does without a restart. The CLI ignores this section, but every command still checks it, so a broken rule shows up in any fleet that has one.

The server refuses to start without `publicURL`, `git.url`, `git.committer`, `oidc.issuer`, `oidc.clientID`, at least one access rule, and `WPFLEET_SESSION_KEY`; with an access rule that names an unknown permission or an environment the fleet in the repository does not have; and with a logo or favicon that is missing from the repository or is not what its name says.

| `server.listen` | string | `:8080` | The address the web UI listens on. |
| `server.metricsListen` | string | `:9090` | The address of `/metrics`, kept off the UI's listener. Empty turns it off. |
| `server.publicURL` | string | | The URL people open, for example `https://wpfleet.example.com`. The single sign-on redirect is `<publicURL>/auth/callback`. |
| `server.git.url` | string | | The fleet repository the server clones, for example `git@github.com:example/fleet.git`. |
| `server.git.branch` | string | `main` | The branch the server deploys from and pushes promotions to. |
| `server.git.pollInterval` | duration | `1m` | How often the server fetches the branch. A push webhook at `POST /hooks/git` makes it fetch at once. |
| `server.git.committer.name` | string | `wpfleet` | The committer name of the server's commits; the signed-in person is the author. |
| `server.git.committer.email` | string | | The committer email of the server's commits. |
| `server.oidc.issuer` | string | | The OpenID Connect issuer, for example `https://sso.example.com/realms/main`. Any provider that publishes discovery works: Keycloak, Dex, Azure AD, Google, and GitHub through Dex. |
| `server.oidc.clientID` | string | | The OIDC client ID. |
| `server.oidc.groupsClaim` | string | `groups` | The ID token claim that holds the person's groups, which the access rules match. |
| `server.oidc.scopes` | list of strings | `openid`, `email`, `profile`, and `groups` when the provider lists it | The scopes the sign-in asks for. Dex puts the groups claim in the ID token only when `groups` is asked for. |
| `server.oidc.assumeEmailVerified` | bool | `false` | Keeps an email claim that comes without `email_verified`, for a provider whose emails people cannot change. Off, such an email is dropped and never matches a WordPress user. |
| `server.session.maxAge` | duration | `8h` | How long a sign-in lasts. Groups are read again at the next sign-in. |
| `server.admin.matchEmail` | bool | `true` | "Open admin" logs in as the WordPress administrator whose email is the signed-in person's, when there is one, so the site's own records name the right person. |
| `server.access` | list | none | The access rules. Access is denied unless a rule allows it. |
| `server.branding` | map | | The name, logo and color the UI shows; see below. |

Each rule in `server.access` has these keys:

| Key | Type | Meaning |
| --- | --- | --- |
| `group` | string | The group, from the groups claim, that the rule applies to. |
| `environments` | list of strings | The environments the rule covers, by name, or `*` for all. |
| `sites` | list of strings | The sites the rule covers, by name, or `*` for all. |
| `allow` | list of strings | The permissions it gives: `view` (see the site, its details and health, history and backups), `deploy` (promote into the environment, deploy there, and roll a site back to an earlier version of its file), `login` (the one-time admin login), `backup` (run a backup now), `restore` (restore a backup over the site), `logs` (read the site's web server and PHP log), `maintain` (the maintenance actions run with wp-cli in the site's pod: see whether the database needs an update and run it, flush the cache and rewrite rules, turn installed plugins on or off, and restart the site's pods; a database update takes a safety backup first when asked, without `backup`, but only when the database needs the update), `configure` (change the site's settings from the UI, which commits the site file and deploys the site), `create` (add a site to the environment from the UI: a new site file in Git, then a deploy) and `remove` (remove a site from the environment from the UI: its release uninstalled and its site file deleted). Every permission includes `view`. Give `logs` to the people who run the platform, not to editors: the lines can hold visitors' addresses, search terms and other personal data. The server never adds or removes a site in the environment with `live: true`, whatever the rules allow. A rule with `create` on `*` lets the group add a site of any name; one that names sites lets it add only those. |

A person's permissions are the union of every rule that matches one of their groups. For example:

```yaml
server:
  publicURL: https://wpfleet.example.com
  git:
    url: git@github.com:example/fleet.git
    branch: main
    committer: {name: wpfleet, email: wpfleet@example.com}
  oidc:
    issuer: https://sso.example.com/realms/main
    clientID: wpfleet
  access:
    - group: platform
      environments: ["*"]
      sites: ["*"]
      allow: [view, deploy, login, backup, restore, logs, maintain, configure]
    - group: shop-team
      environments: [development, staging]
      sites: [shop]
      allow: [view, login]
    - group: platform
      environments: [development, staging]
      sites: ["*"]
      allow: [create, remove]
  branding:
    name: Northwind Media
    logo: brand/logo.svg
    primaryColor: "#0e7c66"
    supportEmail: web-help@example.com
    welcome:
      en: Open your site's dashboard from here.
      fa: داشبورد سایت خود را از اینجا باز کنید.
```

### server.branding

The UI is meant for the people who run the sites' content, so it carries your organization's name, logo and color rather than wpfleet's. The image files live in the fleet repository, next to the sites, so changing the logo is a commit like any other: the server reads them again after each push.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `server.branding.name` | string | `wpfleet` | The name in the header, the browser's title and the sign-in page ("Welcome to <name>"). It cannot be blank. |
| `server.branding.logo` | string | `""` | The logo in the header and on the sign-in page: a PNG, SVG or WebP file of at most 512 KiB, as a relative path inside the fleet repository (`brand/logo.svg`). Empty shows the name alone. |
| `server.branding.logoIncludesName` | bool | `false` | Set it when the logo is a wordmark that already shows the name: the header then shows the logo alone, on every page the sign-in page included, instead of printing the name a second time beside it. Screen readers still read the name, and the browser's title and the sign-in heading keep it. It needs a logo; when the logo cannot be shown after a push, the name shows again. |
| `server.branding.favicon` | string | `""` | The browser tab's icon, with the logo's rules. Empty uses wpfleet's own. |
| `server.branding.primaryColor` | string | `#1f5fbf` | The color of buttons and links, as `#rgb` or `#rrggbb`. The text on a button is black or white, whichever reads better, and a color too light or too dark for the light or the dark theme is adjusted just enough to stay readable (WCAG AA). |
| `server.branding.supportURL` | string | `""` | Where "Need help?" in the header leads, and the support link on the empty home page, on refusals, on error pages and under a failed action. An absolute `http` or `https` URL. |
| `server.branding.supportEmail` | string | `""` | A plain address (`help@example.com`) for the same links when `supportURL` is empty; with both, the pages show the address beside the link. With neither, the pages tell people to ask whoever set up the tool. |
| `server.branding.welcome.en` | string | `""` | A short text under the heading of the home page, at most 500 characters. |
| `server.branding.welcome.fa` | string | `""` | The same in Persian. A Persian page with no Persian text shows the English one. |

The footer is not part of the branding. Every page ends with "Powered by wpfleet <version> · Apache-2.0 license · github.com/rahacloud/wpfleet", and no setting changes or hides it.

A logo or favicon that is missing, too large, a symbolic link out of the repository, or not what its extension says stops the server at start. After a push, a broken file is left out with a warning in the log (the name shows alone, or wpfleet's favicon), so a bad commit never takes the pages down.

The server's secrets come from environment variables, never from `wpfleet.yaml`:

| Variable | Meaning |
| --- | --- |
| `WPFLEET_OIDC_CLIENT_SECRET` | The OIDC client secret. |
| `WPFLEET_SESSION_KEY` | 32 random bytes in base64, which encrypt the session cookie. |
| `WPFLEET_GIT_SSH_KEY` | The path of an SSH deploy key for the fleet repository. |
| `WPFLEET_GIT_TOKEN` | An HTTPS token for the fleet repository, instead of an SSH key. |
| `WPFLEET_GIT_WEBHOOK_SECRET` | The secret that signs push webhooks (HMAC-SHA256, in the GitHub and Gitea format). |
| `WPFLEET_GITLAB_TOKEN` | A GitLab token with `read_api`, when the fleet has a `code` section; see `code` above. |

## A complete example

[examples/fleet/wpfleet.yaml](../examples/fleet/wpfleet.yaml) is a working file with two environments, and [design.md](design.md) shows one with every key, `production` included.
