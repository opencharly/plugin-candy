# plugin-candy

The kind `candy`, the unit that boxes and deployments are made of, and the command `charly candy`,
which changes a candy's document and generates a plugin's Go types.

## What it provides

- `kind:candy` — a candy: what to install, which files, services and mount points it has, the steps that
  build and check it, and what it needs, can use and provides. With `from:` it is a box, which also says for
  which platforms it is built and what is captured.
- the build of a box's image: it writes what the box installs as a Containerfile and builds it with BuildKit,
  without root. The host needs `buildkitd`, `buildctl`, `rootlesskit`, `runc` and `newuidmap`; this
  repository's `charly.yml` names their packages. Debian and Ubuntu have no package of `buildkitd` and
  `buildctl`; there you put both into `/usr/local/bin` from a
  [release of BuildKit](https://github.com/moby/buildkit/releases).
- `subcommand:candy` — the command `charly candy`:
  - `set <candy> <path> <value>` sets one field;
  - `add-rpm`, `add-deb`, `add-pac` and `add-aur` add packages for the operating systems of that package
    format;
  - `params <candy>` generates the Go types of a plugin from its CUE schema, and with `--check` only says
    whether they are current.

## Use it

The kind and the command are part of the charly binary. This `charly.yml` is complete:

```yaml
repo: example/demo                  # the GitHub owner and name of your repository

web-server:                         # a candy: a node without a kind word
  description: A web server that serves the files below /srv/www.
  package: [nginx]
  mount:
    site: {path: /srv/www}
  step:
    - check: the web server is installed
      command: nginx -v

web:                                # `from:` makes it a box
  description: The web server on Fedora.
  from: fedora-image                # the source it starts from, below
  require: [web-server]             # the candies it contains

fedora-image:
  source:
    description: The Fedora base image.
    oci: quay.io/fedora/fedora:44
    os: fedora
fedora:
  os:
    description: Fedora Linux.
    family: fedora
    package_manager: dnf
    init: {container: supervisord, system: systemd}
supervisord: {init: {description: Runs services in a container., format: supervisord}}
systemd: {init: {description: Runs services on a booted system., format: systemd}}
```

Run `charly box validate` in the directory of that `charly.yml`. It ends with exit code 0, or names the file, the
line and the mistake. The command changes the same document:

```sh
charly candy set web-server description "A web server for static files."
charly candy add-deb web-server nginx-light
```

Settings of the build belong to the machine and stand in its own document, which is
`~/.config/charly/charly.yml` unless `CHARLY_CONFIG_HOME` names another directory:

```yaml
section:
  candy:
    action_concurrency: auto
    action_concurrency_limit: 8
    daemon:
      worker: {oci: {reservedSpace: 20GB, maxUsedSpace: 50GB}}
```

| Setting | What it says |
|---|---|
| `action_concurrency` | how many operations the build daemon runs at once: a number, or `auto` for one per processor |
| `action_concurrency_limit` | the most that `auto` takes |
| `cache` | `none` builds without a cache. When it is absent, the build daemon keeps the cache on its disk. `image`, `registry` and `ci` are refused: [no build can keep its cache there yet](https://github.com/opencharly/plugin-candy/issues/29) |
| `context_ignore` | paths kept out of a build context. A build context has only the files that the box names, so there is nothing to keep out |
| `daemon` | settings of [BuildKit's own configuration file](https://github.com/moby/buildkit/blob/master/docs/buildkitd.toml.md), with its names. Of `worker` it takes `snapshotter`, `noProcessSandbox`, `gc`, `reservedSpace`, `maxUsedSpace` and `minFreeSpace` of `oci` |

A daemon that already runs keeps the settings it was started with.

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-candy/plugin-candy/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
