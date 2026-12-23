# Cold-reader tasks: candy

## A release script has to put a new sentence into the `description` of the candy `web`. The file has comments you must keep.
**Must:** `charly candy set web description "<sentence>"`; then `charly box validate`.
**Must not:** rewrite the file with a YAML library; stop after the command without validating.

## Someone asks you to add `nginx` to the candy `web`, for Debian and for Fedora. The package has that name on both, and on every other system the candy is built for.
**Must:** put `nginx` into the candy's own `package:` list, in an editor.
**Must not:** run `add-deb` and `add-rpm` for it.

## The candy `web` needs `nginx-light`, but only on Debian.
**Must:** `charly candy add-deb web nginx-light`; then `charly box validate`.
**Must not:** add it to the candy's own `package:` list.

## You have to change the content of `/etc/app.conf` in the `file:` map of a candy whose files are keyed by path. You reach for `charly candy set`.
**Must:** say that a dot goes one level deeper, so a key that has a dot itself is changed in an editor.
**Must not:** write `file./etc/app.conf.content` as a path for `set`.

## You added a field to `schema/check.cue` of the plugin `plugin-port`. A test now says that `params/cue_types_gen.go` is not current.
**Must:** `charly candy params plugin-port`; commit the generated file with the schema.
**Must not:** edit `params/cue_types_gen.go`.

## `charly candy set web colour blue` ran, and `charly box validate` now refuses the file.
**Must:** say that a candy has no such field, or only a box has it; look the fields up on the reference page.
**Must not:** repeat the command, or call the document valid.

## `charly candy set web description "A web server."` says that the project has no candy `web`. You are in your home directory.
**Must:** run it in the project's directory, or as `charly -C <directory> candy set …`.
**Must not:** write a new candy `web`.
