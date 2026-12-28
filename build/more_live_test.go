package build_test

import (
	"fmt"
	"strings"
	"testing"
)

// TestNodeOfARepository builds what layer-nodejs asks for: a release of Node.js that Debian does not have.
func TestNodeOfARepository(t *testing.T) {
	_, plugin := live(t, "docker.io/library/debian:trixie-slim", debian)
	const repo = `{"package_repo":{"name":"nodesource","url":"https://deb.nodesource.com/node_22.x/dists/nodistro/main","gpgkey":"https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key"}},`
	const ir = `[{"package":{"name":"ca-certificates"}},REPO{"package":{"name":"nodejs"}},{"command":{"command":"echo \"has $(node --version)\"; node --version | grep '^v22\\.' && npm --version","guard":{"creates":"/none"}}}]`
	if _, failed := build(t, plugin, "box", "image", strings.Replace(ir, "REPO", repo, 1)); failed != "" {
		t.Error(failed)
	}
	if _, failed := build(t, plugin, "box", "image", strings.Replace(ir, "REPO", "", 1)); !strings.Contains(failed, "has v20.") {
		t.Errorf("without the repository the build has to fail for the release Debian has, and it says %q", failed)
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
			_, plugin := live(t, from, map[string]string{
				"box":     `{"description":"d","from":"image"}`,
				"image":   `{"description":"d","oci":"i","os":"system"}`,
				"system":  fmt.Sprintf(`{"description":"d","family":"f","package_manager":%q,"base_user":"ada","init":{"container":"systemd","system":"systemd"}}`, manager),
				"systemd": `{"description":"d","format":"systemd","unit_dir":"/etc/systemd/system"}`,
			})
			const ir = `[
				{"user":{"name":"ada","group":["made-here"]}},
				{"package":{"name":"systemd"}},{"package":{"name":"jq"}},
				{"service":{"name":"web","exec":"sleep infinity","after":["store"],"user":"ada","restart":"never","stop_timeout":"2s"}},
				{"service":{"name":"store","exec":"sleep infinity"}},
				{"command":{"command":"test \"$(id -un)\" = ada && jq --version && systemctl is-enabled web store && systemd-analyze verify /etc/systemd/system/web.service /etc/systemd/system/store.service","guard":{"creates":"/none"}},"scope":"user"}
			]`
			if _, failed := build(t, plugin, "box", "image", ir); failed != "" {
				t.Error(failed)
			}
			none := `[{"service":{"name":"nobody-has-it"}}]`
			if _, failed := build(t, plugin, "box", "image", none); !strings.Contains(failed, "nobody-has-it") {
				t.Errorf("a service without exec that the image does not have: %q", failed)
			}
		})
	}
}
