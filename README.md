# plugin-candy

The kind `candy`, the unit that boxes and deployments are made of, and the command `charly candy`, which
changes a candy's document.

## What it provides

- `kind:candy` — a candy: what to install, which files, services and mount points it has, the steps that
  build and check it, and what it needs, can use and provides. With `from:` it is a box, which also says for
  which platforms it is built and what is captured.
- `subcommand:candy` — the command `charly candy`:
  - `set <candy> <path> <value>` sets one field;
  - `add-rpm`, `add-deb`, `add-pac` and `add-aur` add packages for the operating systems of that package
    format;
  - `params <candy>` generates the Go types of a plugin from its CUE schema, and with `--check` only says
    whether they are current.

## Use it

The kind and the command are built into charly. A candy is the plain form of a node:

```yaml
web-server:
  description: A web server that serves the files below /srv/www.
  package: [nginx]
  mount:
    site: {path: /srv/www}
  step:
    - check: the web server is installed
      command: nginx -v

web:
  description: The web server on Fedora.
  from: fedora
  require: [web-server]
```

```sh
charly candy set web-server description "A web server for static files."
charly candy add-deb web-server nginx-light
```

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-candy/plugin-candy/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
