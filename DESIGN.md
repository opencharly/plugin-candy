# DESIGN.md — plugin-candy: the kind `candy` and the command `charly candy`

The umbrella `DESIGN.md` holds the laws and the rules general to every word. This file holds the design of the
kind `candy` — the unit boxes and deployments are made of — with the build of a box's image that this repository
serves, and of the command `charly candy`, both of which are part of the charly binary. Its rules have ids of
their own, `D-CANDYBOX-<n>`.

**D-CANDYBOX-1 The kind `candy` is the body of a candy and of a box.** A candy is a node without a kind word:
what to install, which files, services and mount points it has, the steps that build and check it, and what it
needs, may use and provides. It requires a `description:` and is closed: a runtime setting or an unknown field
is an error. A candy with `from:` is a box: `from:` names what it starts from — a `source`, `box`, `pod` or
`vm` — and only a box carries the build settings `platform` (`amd64`, `arm64`, each platform once), `build_with` (a builder ref for
each build-time manager), `entrypoint`, `tag` (a letter, digit or `_` first, then up to 127 more of letters,
digits, `_`, `.` and `-`) and `capture` (what a capture takes). A candy inside a candy
(`#InnerCandy`) has the candy's fields and no `from`: an inner candy never starts a stack. `require:` names
candies only, by reference, and is the content dependency field shared with `local`. `alias:` gives host names for commands of a deployment of the box; `default:` is
what applies to deployments made from a box that composes it; `module:` marks a plugin candy; `packaging:` is
a candy's packaging; `os_override:` replaces the candy's content per `os` family or node, the most specific
key winning; `on:` names the deployments its checks run on, each deployment once, each realized as a check instance.

**D-CANDYBOX-2 The content of a candy** is `package` (names, never a map, each name once), `package_repo`,
`file` keyed by absolute path, `path_append` (a list of absolute paths), `var`, `service`, `user`, `mount` and
`export`.
- `var` holds the candy's variables, whose names are an upper-case letter or `_` followed by upper-case letters,
  digits and `_`, for `${NAME}` in a step, a path or a download URL, and never a name charly supplies (`HOME`, `USER`, `UID`, `GID`, `ARCH`, `BUILD_ARCH`).
- A mount point says where a volume is mounted (`path`), the lease mode a writer takes (`lease`: `exclusive`
  by default, or a lease mode word of the contract: one writer unless the box declares concurrent writers
  safe), whether this box writes it (`writable`, default `true`) and how its volume is filled (`pull`). Which
  volume it is, is the deployment's.
- An `export` is a file of the box that a host may take: its absolute `path` and its `mode`.
- A parameter declared under `need` or `use` is a bounded choice: its entry carries `one_of`, the set of texts
  it may take.

**D-CANDYBOX-3 The kind's `validate` checks a candy and every candy inside it.** A candy has substance: any
field besides `description`, `step` and `on` gives it; one that carries only those three has none, and needs
content, `from`, `require` or an inner candy. Every path, environment value and download URL that names a `${NAME}` variable names a variable
the candy declares under its own `var`, under an `os_override` key's `var`, or one charly supplies; a path is
absolute, or begins with a variable whose value is absolute. An `os_override` key's own variables are checked
under it, and a diagnostic about an inner candy names the path to it. `charly box validate` ends with exit code
0, or names the file, the line and the mistake.

**D-CANDYBOX-4 The `build` method makes the image of a box: an artifact of the form `image` from a start
artifact of the form `image`.** It builds the image with BuildKit (`buildctl` over a `buildkitd` that the sdk
ensures, without root: the host needs `buildkitd`, `buildctl`, `rootlesskit`, `runc` and `newuidmap`, whose
packages this repository's `charly.yml` names; Debian and Ubuntu have no package of `buildkitd` and `buildctl`,
so there both go into `/usr/local/bin` from a release of BuildKit) on the start artifact as an OCI layout named
`start`, on the start artifact's platform. It asks core for the directories a build runs in (`~/`,
`$CHARLY_CACHE_HOME`, `$CHARLY_RUNTIME_DIR`), for the start artifact and the content the actions name by
digest, and for the local section `candy`; it puts the built layout through core and answers the artifact
reference: form `image` and the digest core recorded. The built image gets the labels `ai.opencharly.<word>` of
each word in the labels, each the JSON encoding of its text value, and loses every label with that prefix that
its start image carried.

**D-CANDYBOX-5 The writer turns the IR into the Containerfile.** Each command is one argument of the shell, so
the Containerfile substitutes nothing in it. It starts `FROM start` and writes the actions in their order; consecutive `package` actions become one call of the package manager. A `file` action copies
the content an action names by digest into the build context and then copies it into the image, with its
owner, its mode and its scope; a scope `user` needs the box's `os` to name a `base_user`, and one that does
not is `invalid`. A `service` action writes its start script under `/usr/libexec/charly/service/<name>` (the
command, its environment and its working directory in the one language every init starts, so no unit file
quotes them) and its unit file for the init's format, `systemd` or `supervisord`, into the init's `unit_dir`;
an init whose format is not known, or an init that names no `unit_dir`, is `invalid`. A service without an
`exec` only switches on the definition the image carries, and where the image has none, the command fails; the
user scope takes the box's user; `after:` orders units (supervisord, which knows no other relation, starts
them by the longest chain of `after:`), `restart` maps `always`, `on_failure` and `never`, and `stop_timeout`
is the unit's stop wait. The workload of the box runs as the box's user, or root where the image has none. A
box's own `entrypoint` is the image's `ENTRYPOINT`; where the box says none and a service started, the init's
entrypoint is.

**D-CANDYBOX-6 The local document's section `candy` is how this machine builds.** The local document is
`~/.config/charly/charly.yml`, unless `CHARLY_CONFIG_HOME` names another directory. `action_concurrency` is how
many actions of one build run at once: a count, or `auto`, which is the host's CPU count at most
`action_concurrency_limit`. `context_ignore` is the set of paths kept out of every build context; it needs no
code, because a build context has the files the actions name by digest and no other. `cache` says where the
build cache is kept between builds: `none` builds without a cache and the absent setting keeps it on the
daemon's disk; `ci` names the CI runner's own cache; `image`, `registry` and `ci` are refused as `unavailable`,
because no build can keep its cache there yet. `daemon` holds BuildKit's own settings with its configuration file's names: of `worker` it takes
`snapshotter`, `noProcessSandbox`, `gc`, `reservedSpace`, `maxUsedSpace` and `minFreeSpace` of `oci`, and every
other table as it stood. A daemon that already runs keeps the settings it was started with.

**D-CANDYBOX-7 The command `charly candy` changes a candy's document and generates a plugin's Go types.** The
arguments after the word `candy` are the command's; the first names the subcommand.
- `set <candy> <path> <value>` sets one field of the candy, at a dot path such as `mount.site.path`.
- `add-rpm`, `add-deb`, `add-pac` and `add-aur <candy> <package>…` add packages to `os_override.<family>.package`
  for the family the format names — `fedora`, `debian`, `arch`, and `arch` with the `aur:` manager for `aur` —
  skipping each already there.
- `params <candy> [--check]` generates `params/cue_types_gen.go` from the candy's `schema` directory and `params`
  package; `params --schema <dir> --pkg <package> --out <file> [--check]` does the same for the named ones.
  With `--check` it writes nothing and fails when the file is not what the schema generates.
- The command finds a candy where the project's documents write it, through core, and refuses a node of
  another kind; the paths `params` prints are relative to the directory the person typed them in. `-h` or
  `--help` prints its usage; an unknown subcommand or a wrong number of arguments is an error with the usage.

## Shapes

`schema/candy.cue` holds `#Candy`, `#InnerCandy`, `#CandyFields`, `#BoxFields`, `#ImageTag`, `#CandyNeed`,
`#CandyUse`, `#CandyParameterNeed`, `#CandyParameterUse` and `#ContentFields`; `schema/content.cue` holds
`#Content`, `#MountPoint` and `#Export`; `schema/command.cue` holds `#CandySubcommand`; `schema/section.cue`
holds `#CandySection`. The Go types generated from them stand in `params/cue_types_gen.go`.
