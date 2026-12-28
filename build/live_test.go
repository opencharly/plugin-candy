package build_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	row "github.com/opencharly/plugin-candy/build"
	"github.com/opencharly/sdk/buildkitdrive"
	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/sdk/storekit"
	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// core stands in for core: it has the nodes of a load and a real store.
type core struct {
	pb.UnimplementedCharlyServer
	store *storekit.Store
	place buildkitdrive.Place
	node  map[string]string
	key   string // of the artifact that is put
}

func (c *core) Project(_ context.Context, in *pb.ProjectInput) (*pb.ProjectOutput, error) {
	var asked struct{ Identity string }
	if err := json.Unmarshal(in.GetProject(), &asked); err != nil {
		return nil, err
	}
	body, ok := c.node[asked.Identity]
	if !ok {
		return nil, callerror.Errorf("invalid", "no node is named %q", asked.Identity)
	}
	return &pb.ProjectOutput{Project: fmt.Appendf(nil, `{"kind":"candy","digest":"sha256:%064d","value":%s}`, 1, body)}, nil
}

func (c *core) Get(_ context.Context, in *pb.GetInput) (*pb.GetOutput, error) {
	var key spec.StoreKeyWire
	var value spec.StoreValueWire
	if err := json.Unmarshal(in.GetGet(), &key); err != nil {
		return nil, err
	}
	switch {
	case key.HostPath != "":
		value.HostPath = spec.Directory(map[spec.HostPath]string{"~/": c.place.Home, "$CHARLY_CACHE_HOME": c.place.Cache, "$CHARLY_RUNTIME_DIR": c.place.Runtime}[key.HostPath])
	case key.Config != nil:
		value.Config = &spec.Opaque{"action_concurrency": 4}
	case key.Artifact != "":
		view, err := c.view(string(key.Artifact))
		if err != nil {
			return nil, callerror.Errorf("not_found", "%s", err)
		}
		value.Artifact = spec.Directory(view)
	case key.Content != "":
		data, err := c.store.ReadBlob(string(key.Content))
		if err != nil {
			return nil, callerror.Errorf("not_found", "%s", err)
		}
		text := spec.Base64(base64.StdEncoding.EncodeToString(data))
		value.Content = &text
	}
	out, err := json.Marshal(value)
	return &pb.GetOutput{Get: out}, err
}

func (c *core) Put(_ context.Context, in *pb.PutInput) (*pb.PutOutput, error) {
	var value spec.PutInputWire
	if err := json.Unmarshal(in.GetPut(), &value); err != nil {
		return nil, err
	}
	if err := c.store.PutArtifact(c.key, string(value.Artifact)); err != nil {
		return nil, err
	}
	return &pb.PutOutput{Put: fmt.Appendf(nil, `{"digest":%q}`, c.key)}, nil
}

func (c *core) view(key string) (string, error) {
	entry, ok, err := c.store.LookupEntry(key)
	if err != nil || !ok {
		return "", fmt.Errorf("the store has no artifact %s: %v", key, err)
	}
	view := filepath.Join(c.place.Cache, "view", strings.TrimPrefix(key, "sha256:"))
	return view, c.store.ViewTree(entry.Tree, view)
}

// bounded ends before the test is killed: a download can take longer than that, and only a test that ends stops its
// daemon.
func bounded(t *testing.T) context.Context {
	last, ok := t.Deadline()
	if !ok {
		return t.Context()
	}
	ctx, cancel := context.WithDeadline(t.Context(), last.Add(-20*time.Second))
	t.Cleanup(cancel)
	return ctx
}

// solve runs a Containerfile on the image of the directory start, and writes output, which is what it is for.
func (c *core) solve(t *testing.T, text, start, digest, output string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "Containerfile")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := bounded(t)
	daemon, err := c.place.Ensure(ctx, buildkitdrive.DaemonOptions{MaxParallelism: 4})
	if err != nil {
		t.Fatal(err)
	}
	b := buildkitdrive.Build{Containerfile: file, Context: dir, Addr: daemon.Addr()}
	if start != "" {
		b.OCILayouts = []buildkitdrive.OCILayout{{ID: "start", Dir: start, Digest: digest}}
	}
	args, err := b.DirArgs("unused")
	if err != nil {
		t.Fatal(err)
	}
	args[len(args)-1] = output
	if _, err := c.place.Run(ctx, "buildctl", args...); err != nil {
		t.Fatal(err)
	}
}

const (
	startKey = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	madeKey  = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// live starts the plugin with a core that has a private build daemon and the image from as its start artifact.
func live(t *testing.T, from string, node map[string]string) (*core, pb.CharlyClient) {
	t.Helper()
	for _, program := range []string{"rootlesskit", "buildkitd", "buildctl"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skipf("no %s on this host, so nothing is built: %v", program, err)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	base, err := os.MkdirTemp("/var/tmp", "cb") // a short path on a disk: it has a socket and an overlay
	if err != nil {
		t.Fatal(err)
	}
	c := &core{node: node, key: startKey, store: storekit.OpenStoreDir(filepath.Join(base, "store")),
		place: buildkitdrive.Place{Home: home, Cache: filepath.Join(base, "c"), Runtime: filepath.Join(base, "r")}}
	t.Cleanup(func() { c.end(t, base) })
	image := filepath.Join(base, "start")
	c.solve(t, "FROM "+from+"\n", "", "", "type=oci,tar=false,dest="+image)
	if err := c.store.PutArtifact(startKey, image); err != nil {
		t.Fatal(err)
	}
	c.key = madeKey
	return c, plugintest.Start(t, "../cmd/serve", c)
}

// end stops the private daemon and removes what it leaves, files of other accounts of its user namespace too.
func (c *core) end(t *testing.T, base string) {
	pid, err := os.ReadFile(filepath.Join(c.place.Runtime, "rootlesskit-state", "child_pid"))
	if err != nil {
		t.Errorf("the daemon to stop: %v", err)
		return
	}
	child, err := strconv.Atoi(strings.TrimSpace(string(pid)))
	if err != nil {
		t.Error(err)
		return
	}
	if err := syscall.Kill(child, syscall.SIGTERM); err != nil {
		t.Error(err)
	}
	for last := time.Now().Add(time.Minute); syscall.Kill(child, 0) == nil; { // it writes until it ends
		if time.Now().After(last) {
			t.Errorf("the daemon %d has not ended, and %s is left", child, base)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	if out, err := c.place.Run(context.Background(), "rootlesskit", "rm", "-rf", base); err != nil {
		t.Errorf("%v: %s", err, out)
	}
}

func build(t *testing.T, plugin pb.CharlyClient, identity, form string, ir string) (spec.BuildOutput, string) {
	t.Helper()
	request := fmt.Sprintf(`{"identity":%q,"start":{"form":"image","digest":%q},"form":%q,"ir":%s}`, identity, startKey, form, ir)
	header := fmt.Sprintf(`{"call_id":%q,"key":"kind:candy","project":"sha256:%064d","deadline":"60m"}`, strings.Repeat("0", 32), 1)
	reply, err := plugin.Build(bounded(t), &pb.BuildInput{Build: []byte(request), HeaderJson: []byte(header)})
	if err := callerror.Received(err, nil); err != nil {
		return spec.BuildOutput{}, err.Error()
	}
	var out spec.BuildOutput
	if err := json.Unmarshal(reply.GetBuild(), &out); err != nil {
		t.Fatal(err)
	}
	return out, ""
}

var debian = map[string]string{
	"box":             `{"description":"d","from":"deb.base"}`,
	"deb.base":        `{"description":"d","from":"image"}`,
	"deb.image":       `{"description":"d","oci":"debian","os":"debian"}`,
	"deb.debian":      `{"description":"d","family":"debian","package_manager":"apt","base_user":"ada","init":{"container":"supervisord","system":"systemd"}}`,
	"deb.supervisord": `{"description":"d","format":"supervisord","unit_dir":"/etc/supervisor/conf.d","entrypoint":["/usr/bin/supervisord","-n"]}`,
}

// TestAnImageHasTheEffectOfEachAction builds each action on Debian, and asks the image it made.
func TestAnImageHasTheEffectOfEachAction(t *testing.T) {
	c, plugin := live(t, "docker.io/library/debian:trixie-slim", debian)
	copied, err := c.store.PutBlob([]byte("#!/bin/sh\necho $HOME\n"))
	if err != nil {
		t.Fatal(err)
	}
	ir, err := os.ReadFile("testdata/every-action.json")
	if err != nil {
		t.Fatal(err)
	}
	ir = bytes.ReplaceAll(ir, []byte("DIGEST"), []byte(copied))
	made, failed := build(t, plugin, "box", "image", string(ir))
	if failed != "" {
		t.Fatal(failed)
	}
	if made.Artifact.Digest != madeKey || made.Artifact.Form != "image" {
		t.Fatalf("the artifact is %+v", made.Artifact)
	}
	image, err := c.view(madeKey)
	if err != nil {
		t.Fatal(err)
	}
	digest, config := configOf(t, image)
	probe, err := os.ReadFile("testdata/probe.sh")
	if err != nil {
		t.Fatal(err)
	}
	command, err := json.Marshal([]string{"/bin/sh", "-c", string(probe)})
	if err != nil {
		t.Fatal(err)
	}
	seen := t.TempDir()
	c.solve(t, "FROM start\nUSER root\nRUN "+string(command)+"\nFROM scratch\nCOPY --from=0 /seen /seen\n", image, digest, "type=local,dest="+seen)
	got, err := os.ReadFile(filepath.Join(seen, "seen"))
	if err != nil {
		t.Fatal(err)
	}
	row.Golden(t, "testdata/effect.txt", string(got)+config)
}

func configOf(t *testing.T, image string) (digest, runs string) {
	t.Helper()
	read := func(digest string, into any) {
		data, err := os.ReadFile(filepath.Join(image, "blobs", "sha256", strings.TrimPrefix(digest, "sha256:")))
		if err == nil {
			err = json.Unmarshal(data, into)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	var index struct{ Manifests []struct{ Digest string } }
	var manifest struct{ Config struct{ Digest string } }
	var config struct {
		Config struct {
			User            string
			Env, Entrypoint []string
		}
	}
	data, err := os.ReadFile(filepath.Join(image, "index.json"))
	if err == nil {
		err = json.Unmarshal(data, &index)
	}
	if err != nil {
		t.Fatal(err)
	}
	read(index.Manifests[0].Digest, &manifest)
	read(manifest.Config.Digest, &config)
	return index.Manifests[0].Digest, fmt.Sprintf("user %s\nentrypoint %q\nenv %q\n", config.Config.User, config.Config.Entrypoint, config.Config.Env)
}
