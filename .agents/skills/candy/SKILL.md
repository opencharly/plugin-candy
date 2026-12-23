---
name: candy
description: |-
  Changing a candy's document with `charly candy set` and `charly candy add-<fmt>`, and generating a plugin's Go types from its CUE schema with `charly candy params`. Load before changing a `charly.yml` from a script and whenever a plugin's `schema/*.cue` changes.
---

# candy — change a candy, generate a plugin's types

## When to load

Before a script or an agent changes a field of a candy, and whenever a plugin's `schema/*.cue` changes.

## Rules that never bend

1. **Change a file with the command when a program does it.** It changes the one field and keeps the
   comments and the order of the rest. In an editor, change the file directly.
2. **Validate after the change.** The command writes what you name. `charly box validate` says whether a candy
   has such a field and whether a name refers to a node; it does not look a package up.
3. **Never edit `params/cue_types_gen.go`.** It is generated from `schema/*.cue`, and the next run
   overwrites it.

## The procedure

1. Set one field. The path is the field's name in the candy; a dot goes one level deeper, so a
   key that has a dot itself, such as the path of a file, is changed in an editor:

   ```sh
   charly candy set web-server description "A web server for static files."
   charly candy set web-server mount.site.path /srv/www
   ```

2. Add packages for one package format. A package that is there already is not added twice:

   | Command | For |
   |---|---|
   | `charly candy add-rpm <candy> <package>…` | Fedora |
   | `charly candy add-deb <candy> <package>…` | Debian and Ubuntu |
   | `charly candy add-pac <candy> <package>…` | Arch Linux |
   | `charly candy add-aur <candy> <package>…` | Arch Linux, from the AUR |

   A package that has the same name everywhere belongs in the candy's own `package:` list instead, which you
   change in an editor.
3. Run `charly box validate` in the project.
4. For a plugin, generate its Go types after a change to its schema, and commit them together with the
   schema. Let its test or its CI compare them:

   ```sh
   charly candy params <candy>            # writes params/cue_types_gen.go
   charly candy params <candy> --check    # writes nothing, fails when the file is not current
   charly candy params --schema <dir> --pkg <package> --out <file>    # a schema that is no candy's
   ```

## When it goes wrong

| Symptom | Cause | The ONE action |
|---|---|---|
| The candy is not found | The project in this directory has no candy of that name | Go to the project, or name it with `charly -C <directory>` |
| `box validate` refuses the field you set | A candy has no such field, or it is one only a box has | Read the candy's fields on its reference page |
| `params --check` fails | The schema changed after the types were generated | Run it without `--check`, and commit the file together with the schema |

## References

This skill has no reference files. What stands next to it:

- `/charly-image:layer` — what a candy's fields mean.
- `/charly-image:image` — boxes.
- `/charly-build:new` — starting a new candy.
