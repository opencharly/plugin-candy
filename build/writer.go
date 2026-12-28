package build

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/opencharly/sdk/ospackage"
	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// writer writes the IR as a Containerfile, and the files it names into the build context. Each command is one
// argument of the shell, so the Containerfile substitutes nothing in it.
type writer struct {
	system
	dir     string // the build context
	content func(context.Context, spec.Digest) ([]byte, error)
	key     func(context.Context, string) ([]byte, error)

	text    bytes.Buffer
	account string // whom the commands run as now
	files   int
	level   map[string]int // how many services each one comes after
}

const root = "root"

// write writes the whole image: `FROM start`, the actions in their order, and how a container of it runs.
func (w *writer) write(ctx context.Context, ir []spec.Action) error {
	w.text.WriteString("FROM start\n")
	w.level = levels(ir)
	started := false
	for i := 0; i < len(ir); {
		word, end := wordOf(ir[i]), i+1
		for word == "package" && end < len(ir) && wordOf(ir[end]) == word { // one call of the package manager for all
			end++
		}
		if err := w.action(ctx, word, ir[i:end]); err != nil {
			return fmt.Errorf("action %d, %s: %w", i+1, word, err)
		}
		started = started || word == "service"
		i = end
	}
	switch {
	case len(w.entrypoint) > 0:
		w.line("ENTRYPOINT", w.entrypoint)
	case started && len(w.initStart) > 0:
		w.line("ENTRYPOINT", w.initStart)
	}
	w.as(cmp.Or(w.user, root)) // the workload of a box runs as the box's user (D-HW-10)
	return nil
}

func wordOf(action spec.Action) string {
	for word := range action {
		if word != "scope" {
			return word
		}
	}
	return ""
}

func (w *writer) action(ctx context.Context, word string, actions []spec.Action) error {
	switch word {
	case "package":
		return w.packages(actions)
	case "package_repo":
		return w.repository(ctx, actions[0])
	case "file":
		return w.file(ctx, actions[0])
	case "service":
		return w.service(actions[0])
	case "user":
		return w.addUser(actions[0])
	case "env":
		return w.env(actions[0])
	case "command":
		return w.command(actions[0])
	}
	return callerror.Errorf("invalid", "no such action")
}

// line writes an instruction whose argument is a list.
func (w *writer) line(instruction string, args []string) {
	var list bytes.Buffer
	out := json.NewEncoder(&list)
	out.SetEscapeHTML(false)
	_ = out.Encode(args) // a list of texts
	w.text.WriteString(instruction + " " + list.String())
}

// as makes the commands after it run as the account.
func (w *writer) as(account string) {
	if w.account != account {
		w.account = account
		w.text.WriteString("USER " + account + "\n")
	}
}

func (w *writer) run(account, script string) {
	w.as(account)
	w.line("RUN", []string{"/bin/sh", "-c", script})
}

// quoted is a text as one word of the shell.
func quoted(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

func quotedAll(texts []string) string {
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = quoted(text)
	}
	return strings.Join(out, " ")
}

// literal is a text the Containerfile takes as it is, where it would substitute variables and drop quotes.
var literal = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `'`, `\'`, `$`, `\$`)

// installs has the call of each package manager. It fails when a repository cannot be read, where apt and dnf would go on
// and install what the others have. What it downloads does not stay in the image.
var installs = map[spec.PackageManager][2]string{
	"apt":    {"export DEBIAN_FRONTEND=noninteractive; apt-get -o APT::Update::Error-Mode=any update && apt-get install -y --no-install-recommends", "rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*.deb"},
	"dnf":    {"dnf install -y --setopt=install_weak_deps=False --setopt=skip_if_unavailable=False", "dnf clean all"},
	"pacman": {"pacman -Syu --noconfirm --needed", "rm -rf /var/cache/pacman/pkg/*"},
	"zypper": {"zypper --non-interactive install --no-recommends", "zypper clean --all"},
}

func (w *writer) packages(actions []spec.Action) error {
	var names []string
	for _, action := range actions {
		var one struct{ Name string }
		if err := decode(action["package"], &one); err != nil {
			return err
		}
		if manager, _, ok := strings.Cut(one.Name, ":"); ok {
			return callerror.Errorf("unavailable", "%s: a package of the build-time manager %s cannot be built yet", one.Name, manager)
		}
		names = append(names, one.Name)
	}
	call, ok := installs[w.manager]
	if !ok {
		return callerror.Errorf("invalid", "the package manager %q is not known", w.manager)
	}
	w.run(root, call[0]+" "+quotedAll(names)+" && "+call[1])
	return nil
}

func (w *writer) repository(ctx context.Context, action spec.Action) error {
	var repo spec.ActionPackageRepo
	if err := decode(action["package_repo"], &repo); err != nil {
		return err
	}
	var key []byte
	if repo.Gpgkey != "" {
		var err error
		if key, err = w.key(ctx, string(repo.Gpgkey)); err != nil {
			return err
		}
	}
	actions, err := ospackage.Repository(w.manager, repo, key)
	if err != nil {
		return err
	}
	for _, one := range actions {
		if err := w.action(ctx, wordOf(one), []spec.Action{one}); err != nil {
			return err
		}
	}
	return nil
}

// fileAction is an action `file`: exactly one of its effects is set (D-IR-4, D-IR-9).
type fileAction struct {
	Path     string
	Content  *string
	Copy     spec.Digest
	Dir      bool
	Link     string
	Download *download
	Extract  *download

	Mode             string
	Scope            string
	Owner            string
	Linux_capability []string
}

type download struct{ Url, Sha256 string }

func (w *writer) file(ctx context.Context, action spec.Action) error {
	var f fileAction
	if err := decode(action["file"], &f); err != nil {
		return err
	}
	scope, _ := action["scope"].(string)
	if f.Scope != "" {
		scope = f.Scope
	}
	owner, above := root, root // whose the file is, and whose each directory that is created for it (D-IR-8)
	switch {
	case f.Owner != "":
		owner = f.Owner
	case scope == "user":
		user, err := w.boxUser()
		if err != nil {
			return err
		}
		owner, above = user, user
	}
	copied := []string{"--chown=" + owner}
	if owner == root {
		copied[0] = "--chown=0:0"
	}
	mode := f.Mode
	if mode == "" {
		mode = "0644"
	}
	if owner != above || f.Download != nil { // COPY gives them to the owner of the file, and --chmod would give them its mode
		w.run(root, directory(path.Dir(f.Path), above))
	}
	at := literal.Replace(f.Path)
	switch {
	case f.Content != nil || f.Copy != "":
		var data []byte
		if f.Content != nil {
			data = []byte(*f.Content)
		} else {
			var err error
			if data, err = w.content(ctx, f.Copy); err != nil {
				return err
			}
		}
		name, err := w.keep(data, mode)
		if err != nil {
			return err
		}
		w.line("COPY "+copied[0], []string{name, at})
	case f.Download != nil:
		copied = append(copied, "--chmod="+mode)
		w.line("ADD "+strings.Join(append(copied, f.Download.checksum()...), " "), []string{literal.Replace(f.Download.Url), at})
	case f.Extract != nil:
		copied = append(copied, "--unpack=true")
		w.line("ADD "+strings.Join(append(copied, f.Extract.checksum()...), " "), []string{literal.Replace(f.Extract.Url), strings.TrimSuffix(at, "/") + "/"})
		if f.Mode != "" {
			w.run(root, "chmod "+f.Mode+" "+quoted(f.Path))
		}
	case f.Dir:
		script := directory(f.Path, above) + " && chown " + owner + ": " + quoted(f.Path)
		if f.Mode != "" {
			script += " && chmod " + f.Mode + " " + quoted(f.Path)
		}
		w.run(root, script)
	case f.Link != "":
		w.run(root, directory(path.Dir(f.Path), above)+" && ln -sfT "+quoted(f.Link)+" "+quoted(f.Path)+" && chown -h "+owner+": "+quoted(f.Path))
	default:
		return callerror.Errorf("invalid", "%s has no effect", f.Path)
	}
	if len(f.Linux_capability) > 0 {
		names := slices.Clone(f.Linux_capability)
		for i, name := range names {
			names[i] = "cap_" + strings.ReplaceAll(name, "-", "_")
		}
		w.run(root, "setcap "+strings.Join(names, ",")+"+ep "+quoted(f.Path))
	}
	return nil
}

func (d *download) checksum() []string {
	if d.Sha256 == "" {
		return nil
	}
	return []string{"--checksum=sha256:" + strings.TrimPrefix(d.Sha256, "sha256:")}
}

// directory makes a directory and each one above it that is missing, which it gives to owner.
func directory(at, owner string) string {
	return `make() { [ -d "$1" ] || { make "$(dirname "$1")" && mkdir "$1" && chown ` + owner + `: "$1"; }; }; make ` + quoted(at)
}

// keep puts a file into the build context, with the mode it has in the image, and names it.
func (w *writer) keep(data []byte, mode string) (string, error) {
	w.files++
	name := fmt.Sprintf("file-%d", w.files)
	at := filepath.Join(w.dir, name)
	bits, err := strconv.ParseUint(mode, 8, 32)
	if err == nil {
		err = os.WriteFile(at, data, 0o600)
	}
	if err == nil {
		err = os.Chmod(at, os.FileMode(bits)) // whatever the umask is
	}
	return name, err
}

func (w *writer) boxUser() (string, error) {
	if w.user == "" {
		return "", callerror.Errorf("invalid", "the scope `user` needs the box's user, and its `os` names no `base_user` (D-IR-8)")
	}
	return w.user, nil
}

func (w *writer) addUser(action spec.Action) error {
	var user spec.ActionUser
	if err := decode(action["user"], &user); err != nil {
		return err
	}
	var script, options string
	for _, group := range user.Group {
		script += "{ getent group " + string(group) + " >/dev/null || groupadd " + string(group) + "; } && "
	}
	if user.Uid != 0 {
		options += fmt.Sprintf(" -u %d", user.Uid)
	}
	if user.Shell != "" {
		options += " -s " + quoted(string(user.Shell))
	}
	change := options
	if len(user.Group) > 0 {
		groups := " -G " + strings.Join(texts(user.Group), ",")
		options, change = options+groups, change+" -a"+groups
	}
	name := string(user.Name)
	if change == "" {
		change = ":"
	} else {
		change = "usermod" + change + " " + name
	}
	w.run(root, script+"if getent passwd "+name+" >/dev/null; then "+change+"; else useradd -m"+options+" "+name+"; fi")
	return nil
}

func texts(names spec.NameSet) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = string(name)
	}
	return out
}

func (w *writer) env(action spec.Action) error {
	var env spec.ActionEnv
	if err := decode(action["env"], &env); err != nil {
		return err
	}
	if strings.ContainsAny(string(env.Value), "\r\n") {
		return callerror.Errorf("invalid", "%s: the value of a variable of an image is one line", env.Name)
	}
	value := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(string(env.Value))
	if env.Append {
		value = "${" + string(env.Name) + ":+${" + string(env.Name) + "}:}" + value
	}
	fmt.Fprintf(&w.text, "ENV %s=\"%s\"\n", env.Name, value)
	return nil
}

func (w *writer) command(action spec.Action) error {
	var c struct {
		Command string
		Guard   struct{ Creates, Unless string }
		Run_as  string
	}
	if err := decode(action["command"], &c); err != nil {
		return err
	}
	account := root
	switch {
	case c.Run_as != "": // it goes before the scope (D-IR-8)
		account = c.Run_as
	case action["scope"] == "user":
		var err error
		if account, err = w.boxUser(); err != nil {
			return err
		}
	}
	guard := "[ -e " + quoted(c.Guard.Creates) + " ]"
	if c.Guard.Unless != "" {
		guard = "/bin/sh -c " + quoted(c.Guard.Unless)
	}
	w.run(account, "if "+guard+"; then exit 0; fi\n"+c.Command)
	return nil
}
