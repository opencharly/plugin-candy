package build_test

import (
	"fmt"
	"strings"
	"testing"
)

// unreachable has a repository nobody serves, and a package the system's own archive has too: a build that went on
// without the repository would install another release than the one that was asked for.
const unreachable = `[{"package_repo":{"name":"gone","url":"http://127.0.0.1:1/dists/gone/main"}},{"package":{"name":"jq"}}]`

// TestNodeOfARepository builds what layer-nodejs asks for: a release of Node.js that Debian does not have.
func TestNodeOfARepository(t *testing.T) {
	_, plugin := live(t, "docker.io/library/debian:trixie-slim")
	const repo = `{"package_repo":{"name":"nodesource","url":"https://deb.nodesource.com/node_22.x/dists/nodistro/main","gpgkey":"https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key"}},`
	const ir = `[{"package":{"name":"ca-certificates"}},REPO{"package":{"name":"nodejs"}},{"command":{"command":"echo \"has $(node --version)\"; node --version | grep '^v22\\.' && npm --version","guard":{"creates":"/none"}}}]`
	if _, failed := build(t, plugin, debian, strings.Replace(ir, "REPO", repo, 1)); failed != "" {
		t.Error(failed)
	}
	if _, failed := build(t, plugin, debian, strings.Replace(ir, "REPO", "", 1)); !strings.Contains(failed, "has v20.") {
		t.Errorf("without the repository the build has to fail for the release Debian has, and it says %q", failed)
	}
	for _, ir := range []string{unreachable, strings.Replace(strings.Replace(ir, `{"package":{"name":"ca-certificates"}},`, "", 1), "REPO", repo, 1)} {
		if _, failed := build(t, plugin, debian, ir); !strings.Contains(failed, "Failed to fetch") {
			t.Errorf("a repository that cannot be read, or whose certificate cannot be checked: %q", failed)
		}
	}
}

// TestEachPackageManagerInstalls builds a package, the box's user and a service on a system of each package manager.
func TestEachPackageManagerInstalls(t *testing.T) {
	for manager, from := range map[string]string{
		"dnf":    "registry.fedoraproject.org/fedora:43",
		"pacman": "docker.io/library/archlinux:latest",
		"zypper": "registry.opensuse.org/opensuse/tumbleweed:latest",
	} {
		t.Run(manager, func(t *testing.T) {
			t.Parallel()
			_, plugin := live(t, from)
			system := fmt.Sprintf(`"os":{"description":"d","family":"f","package_manager":%q,"base_user":"ada","init":{"container":"systemd","system":"systemd"}},
				"init":{"description":"d","format":"systemd","unit_dir":"/etc/systemd/system"}`, manager)
			const ir = `[
				{"user":{"name":"ada","group":["made-here"]}},
				{"package":{"name":"systemd"}},{"package":{"name":"jq"}},
				{"service":{"name":"web","exec":"sleep infinity","after":["store"],"user":"ada","restart":"never","stop_timeout":"2s"}},
				{"service":{"name":"store","exec":"sleep infinity"}},
				{"command":{"command":"test \"$(id -un)\" = ada && jq --version && systemctl is-enabled web store","guard":{"creates":"/none"}},"scope":"user"},
				{"command":{"command":"systemd-analyze verify /etc/systemd/system/web.service /etc/systemd/system/store.service","guard":{"creates":"/none"}}}
			]`
			if _, failed := build(t, plugin, system, ir); failed != "" {
				t.Error(failed)
			}
			none := `[{"service":{"name":"nobody-has-it"}}]`
			if _, failed := build(t, plugin, system, none); !strings.Contains(failed, "nobody-has-it") {
				t.Errorf("a service without exec that the image does not have: %q", failed)
			}
			if _, failed := build(t, plugin, system, unreachable); !strings.Contains(failed, "gone") {
				t.Errorf("a repository that cannot be read: %q", failed)
			}
		})
	}
}
