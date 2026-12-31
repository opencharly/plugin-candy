# plugin-candy — agent rules

> The org rulebook is the umbrella [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md)
> (opencharly/opencharly). It governs this repo. This file adds the rules only this repo has; read
> the org rulebook first. The D-numbers are rows of the umbrella's
> [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md), and the `candy` word's of this
> repository's [`DESIGN.md`](DESIGN.md).

## C0 for this repo

- `/charly-internals:plugin` — before any change to the kind, the command or the manifest.
- `/charly-internals:go` — before any change to Go code or to `schema/*.cue`.
- `/charly-image:layer` — before a field of a candy is added or changed.
- `/charly-candy-cli:candy` — before a subcommand is added or changed.

## The schema is the one source of a candy's body

*Enforces: C4 (D-CANDYBOX-1).* **When:** you add, change or remove a field of a candy or a
box. **Do:** edit the definition in `schema/`, as this repository's `DESIGN.md` holds the rules: `candy.cue` for the candy, the box and
the inner candy, `content.cue` for what a candy installs. Take a shape another module uses too from `spec`,
and a shape core composes, such as `#Need` or `#Step`, by its placeholder there. Add the name of a new field
to `_candyField` in `schema_test.go`, as core has it: no inner candy can be called like a field. Then write
the Go types again with `go test ./params -update`. **Done when:** the table in `schema_test.go` has a
document the change accepts and one it refuses, and `go test ./...` passes. *Detail:*
`/charly-internals:go`.

## A box is a candy with `from:`

*Enforces: C3 (D-CANDYBOX-1, D-CANDYBOX-2).* **When:** a field makes sense only for something that is built.
**Do:** put it in `#BoxFields` in `schema/candy.cue`, and its name in `_candyField` too, so that a candy
without `from:` and an inner candy refuse it. **Done when:** `schema_test.go` refuses it in both. *Detail:*
`/charly-image:layer`.

## Each action of the IR, the list of actions core makes of a stack, is written in one place

*Enforces: C8 (D-CANDYBOX-5).* **When:** the IR gets an action, or an action gets another effect. **Do:** write it in
`build/writer.go`, add it to `build/testdata/every-action.json`, and what it leaves in the image to
`build/testdata/probe.sh`. Then write both golden files again with `go test ./build -update`, on a host with
`buildkitd`, `buildctl` and `rootlesskit`, and read the difference. **Done when:** `every-action.txt` has the lines of
the Containerfile and `effect.txt` what the image holds. *Detail:* `/charly-internals:install-plan`.

## The gate

Before a push, run the commands of every class the change has, in this repository's root.

| Change class | Command |
|---|---|
| Go code or the schema | `go vet ./...`, `golangci-lint run ./...`, `go test -race -timeout 30m ./...`: the live tests install from the archives of Debian, Fedora, Arch and openSUSE, and a slow archive takes minutes |
| A `charly.yml` | `charly box validate` |

## Where things are documented

- `README.md` — what the kind and the command do.
- `build/` — how a box's image is built; its two golden files are the examples.
- `schema/` — the body of a candy and of a box, and the arguments of the command.
- `.agents/skills/candy/SKILL.md` — how the command is used.
