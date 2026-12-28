package build

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"time"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// scriptDir has the start script of each service. A script says the command, its environment and its directory in the
// one language every init can start, so no unit file has to quote them (D-CANDY-3).
const scriptDir = "/usr/libexec/charly/service/"

// unit is what a service file says beside its script.
type unit struct {
	name, script, user, restart string
	after                       []string
	level                       int
	stop                        time.Duration
}

// formats has the writer of each format of a service file, and what switches a service on.
var formats = map[string]struct {
	file func(unit) string
	name func(string) string
	// on is a command that switches the service on, and ends with an error where the image has none of this name.
	on func(name, dir string) string
	// alone says that a file switches its service on without the command.
	alone bool
}{
	"systemd": {systemdUnit, func(name string) string { return name + ".service" },
		func(name, _ string) string { return "systemctl enable " + name + ".service" }, false},
	"supervisord": {supervisordProgram, func(name string) string { return name + ".conf" },
		func(name, dir string) string {
			at := quoted(path.Join(dir, name+".conf"))
			return "[ -e " + at + " ] || { echo " + quoted("the service "+name+" has no exec, and the image has no definition of it") + " >&2; exit 1; }"
		}, true},
}

func (w *writer) service(action spec.Action) error {
	var s spec.ActionService
	if err := decode(action["service"], &s); err != nil {
		return err
	}
	format, ok := formats[w.format]
	switch {
	case !ok:
		return callerror.Errorf("invalid", "%s: the init %s has the format %q, which is not known", s.Name, w.init, w.format)
	case w.unitDir == "":
		return callerror.Errorf("invalid", "%s: the init %s names no `unit_dir`, so there is no place for the service", s.Name, w.init)
	}
	name := string(s.Name)
	if s.Exec == "" {
		w.run(root, format.on(name, w.unitDir))
		return nil
	}
	u := unit{name: name, script: scriptDir + name, user: string(s.User), restart: s.Restart, after: texts(s.After), level: w.level[name]}
	if u.user == "" && s.Scope == "user" {
		var err error
		if u.user, err = w.boxUser(); err != nil {
			return err
		}
	}
	if s.StopTimeout != "" {
		var err error
		if u.stop, err = time.ParseDuration(string(s.StopTimeout)); err != nil {
			return err
		}
	}
	if err := w.put(u.script, script(s), "0755"); err != nil {
		return err
	}
	if err := w.put(path.Join(w.unitDir, format.name(name)), format.file(u), "0644"); err != nil {
		return err
	}
	if !format.alone {
		w.run(root, format.on(name, w.unitDir))
	}
	return nil
}

func (w *writer) put(at, text, mode string) error {
	name, err := w.keep([]byte(text), mode)
	if err == nil {
		w.line("COPY --chown=0:0", []string{name, literal.Replace(at)})
	}
	return err
}

func script(s spec.ActionService) string {
	text := "#!/bin/sh\n"
	for _, name := range slices.Sorted(maps.Keys(s.Env)) {
		text += "export " + name + "=" + quoted(s.Env[name]) + "\n"
	}
	if s.WorkingDir != "" {
		text += "cd " + quoted(string(s.WorkingDir)) + " || exit\n"
	}
	return text + string(s.Exec) + "\n"
}

func systemdUnit(u unit) string {
	text := "[Unit]\nDescription=" + u.name + "\n"
	for _, name := range u.after {
		text += "After=" + name + ".service\n"
	}
	text += "\n[Service]\nExecStart=" + u.script + "\nRestart=" + map[string]string{"always": "always", "on_failure": "on-failure", "never": "no"}[u.restart] + "\n"
	if u.user != "" {
		text += "User=" + u.user + "\n"
	}
	if u.stop > 0 {
		text += fmt.Sprintf("TimeoutStopSec=%dms\n", u.stop.Milliseconds())
	}
	return text + "\n[Install]\nWantedBy=multi-user.target\n"
}

func supervisordProgram(u unit) string {
	text := fmt.Sprintf("[program:%s]\ncommand=%s\nautostart=true\nautorestart=%s\npriority=%d\nstopasgroup=true\nkillasgroup=true\n",
		u.name, u.script, map[string]string{"always": "true", "on_failure": "unexpected", "never": "false"}[u.restart], 100+u.level)
	if u.user != "" {
		text += "user=" + u.user + "\n"
	}
	if u.stop > 0 {
		text += fmt.Sprintf("stopwaitsecs=%d\n", max(1, int(u.stop.Round(time.Second).Seconds())))
	}
	return text + "stdout_logfile=/dev/stdout\nstdout_logfile_maxbytes=0\nstderr_logfile=/dev/stderr\nstderr_logfile_maxbytes=0\n"
}

// levels says of each service how long the longest line of services before it is. supervisord starts them in that
// order; it knows no other relation of two services.
func levels(ir []spec.Action) map[string]int {
	after := map[string][]string{}
	for _, action := range ir {
		var s spec.ActionService
		if action["service"] != nil && decode(action["service"], &s) == nil {
			after[string(s.Name)] = texts(s.After)
		}
	}
	level := map[string]int{}
	for range after { // a longer line would be a circle
		for name, before := range after {
			for _, one := range before {
				if level[name] < level[one]+1 && level[one] < len(after) {
					level[name] = level[one] + 1
				}
			}
		}
	}
	return level
}
