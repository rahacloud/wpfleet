<h1><img src="docs/images/banner.svg" alt="wpfleet: WordPress sites on Kubernetes, run from one Git repository" width="100%"></h1>

<p align="center">
  <a href="https://github.com/rahacloud/wpfleet/actions/workflows/ci.yml"><img src="https://github.com/rahacloud/wpfleet/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/rahacloud/wpfleet"><img src="https://pkg.go.dev/badge/github.com/rahacloud/wpfleet.svg" alt="Go Reference"></a>
  <a href="https://goreportcard.com/report/github.com/rahacloud/wpfleet"><img src="https://goreportcard.com/badge/github.com/rahacloud/wpfleet" alt="Go Report Card"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/rahacloud/wpfleet"><img src="https://api.scorecard.dev/projects/github.com/rahacloud/wpfleet/badge" alt="OpenSSF Scorecard"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/rahacloud/wpfleet" alt="License: Apache-2.0"></a>
</p>

wpfleet runs many WordPress sites on Kubernetes from one Git repository. Every site is a release of one shared Helm chart, its code is an immutable image, and every change goes through Git, so you always know what runs where and who changed it.

> [!NOTE]
> wpfleet is new and has no release yet. It works end to end on a test cluster, and its first runs on a real fleet are under way. Expect rough edges.

## What it does

- **One chart for every site.** A site is a small values file. `wpfleet diff` shows what a deploy would change before it changes anything.
- **Promote, do not edit live.** Plugins, themes and core ship in the site's image. You build it once and promote the same image from development to staging to production.
- **Roll back through Git.** `wpfleet rollback` and a button in the site's history put a site's file back as an earlier commit held it, keeping its database settings and salts, as a new commit you then deploy.
- **Admin without a password.** `wpfleet admin` gives a one-time link into a site's dashboard. Nobody shares or resets a password.
- **Backups to S3.** Nightly backups of the database and the uploads, a restore with one command, and a copy of a site from one environment to another.
- **A site on your laptop.** `wpfleet clone` copies a site onto a developer's machine and writes a Docker Compose file that runs it on localhost, with its users' and customers' personal data replaced by default.
- **A web UI for content teams.** Editors sign in with the company account, see only their own sites, open the admin, and publish or restore with one click. The platform team can add a site to a non-live environment, or remove one, without touching Git; the server commits for them. Every action is in an audit log.
- **Logs for operators.** `wpfleet logs` and a page in the web UI show a site's web server and PHP log, followed live, with a filter for errors only. Only people given the `logs` permission see them.
- **Why a site is down, and the common fix.** `wpfleet status` and a section on each site's page in the web UI say in plain words what every pod is doing (crashing, out of memory, waiting for room, its image missing), its CPU and memory against what it asked for, and the cluster's recent warnings. `wpfleet restart` and a button for people with the `maintain` permission restart the site and wait until it answers again.
- **Maintenance without a shell.** `wpfleet maint` and the web UI show when a site's database needs WordPress's update and run it after a safety backup, clear the cache and rewrite rules, turn installed plugins on or off, switch maintenance mode and the site's visibility to search engines, and list WP-Cron's scheduled events, mark the overdue ones and run the due ones, all with wp-cli in the site's pod.
- **Who did what, in one place.** An activity page in the web UI lists the actions running and recently ended on the server and the latest changes in Git, with who made them and which sites they touched, only for the sites each person may see. `wpfleet activity` prints the Git part.
- **New builds go out by themselves.** When each site's code lives in a GitLab project of its own, the server shows each site's last pipeline and puts every new successful build of its default branch on one environment you choose, usually development, as a commit in Git and a deploy, without anyone pressing a button.
- **Settings without a values file.** Operators change a site's domains, PHP limits, resources, debug mode and backup schedule on a form in the web UI, or with `wpfleet sites set`. Each value is checked against the chart before it is saved; the server commits the change under the operator's name and deploys the site.

## A quick look

```bash
wpfleet sites list                        # every site, its address, image and status
wpfleet sites new news -e development --domain news.example.com   # a new site file with fresh secrets
wpfleet diff blog -e development           # what a deploy would change
wpfleet deploy blog -e development
wpfleet promote blog --to staging && wpfleet deploy blog -e staging
wpfleet admin blog -e staging --open      # one-time login link
wpfleet backup run blog -e production
wpfleet logs blog -e production --follow --errors
wpfleet status blog -e production         # pods, memory against limits, recent warnings
wpfleet restart blog -e production        # restart it and wait until it answers
wpfleet copy blog --from production --to staging
wpfleet clone blog -e staging --dir ~/sites/blog   # a local copy to run with docker compose
wpfleet activity --site blog                # who changed blog, from the fleet's Git history
```

![wpfleet lists a fleet, promotes a site from development to staging, deploys it and makes a login link](docs/images/demo.gif)

`wpfleet admin` opens the dashboard with a link that works once, for 60 seconds:

![The WordPress login page asks for a password; wpfleet admin prints a one-time link instead, and the link opens the dashboard](docs/images/admin-login.gif)

## The web UI

`wpfleet serve` runs inside your cluster, behind single sign-on with any OIDC provider. Each person sees only the sites that their team looks after, in plain words, with no image tags or commits. Engineers also see the technical details. A publish from the UI is a Git commit with the person as its author.

![An editor signs in, sees their site, presses "Open admin" and lands in the WordPress dashboard](docs/images/server-open-admin.gif)

![The home page of an editor: one site card with "Live site" and "Preview", each online, each with "Open admin"](docs/images/server-home.png)

The UI carries your organization's name, logo and colour. It is in English and Persian, and it works on a phone.

<p>
  <img src="docs/images/server-home-fa.png" width="62%" alt="The same page in Persian, right to left">
  <img src="docs/images/server-home-phone.png" width="18%" alt="The same page on a phone">
</p>

The screenshots come from a demo with invented sites, users and brand.

## Install

```bash
go install github.com/rahacloud/wpfleet/cmd/wpfleet@latest
```

Releases will also have signed binaries for Linux, macOS and Windows, a server image at `ghcr.io/rahacloud/wpfleet`, and the charts at `oci://ghcr.io/rahacloud/charts`. Then continue with [Getting started](docs/getting-started.md).

## Documentation

- [Getting started](docs/getting-started.md): make a fleet repository, deploy a first site, open its admin and back it up.
- [Configuration](docs/configuration.md): every key of `wpfleet.yaml` and of the server.
- [The WordPress chart](docs/chart.md): every value of the chart.
- [For content teams](docs/for-content-teams.md): the web UI in plain words, for editors.
- [Example fleet](examples/fleet): a small fleet with two environments and one site.
- [Design](docs/design.md): how wpfleet works inside.
- [Roadmap](docs/ROADMAP.md): what comes next.

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md), and report a vulnerability privately as [SECURITY.md](SECURITY.md) says.

wpfleet is made by [RahaCloud](https://rahacloud.com) and is licensed under [Apache-2.0](LICENSE).
