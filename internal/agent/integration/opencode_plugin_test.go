package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// nodeDir is a folder for node with the plugins of OpenCode and Kilo. With
// fake they run testdata/fakeqcrew.mjs in place of qcrew.
func nodeDir(t *testing.T, fake bool) (node, dir string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	dir = t.TempDir()
	for _, p := range []struct{ agent, name, file string }{
		{"opencode", "opencode.js", "opencode.mjs"},
		{"opencode", "opencode-tui.js", "tui.mjs"},
		{"kilo", "kilo.js", "kilo.mjs"},
	} {
		data, err := targets[slices.IndexFunc(targets, func(x target) bool { return x.id == p.agent })].
			pluginAsset(p.name)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if fake {
			text = strings.Replace(text, `from "node:child_process"`, `from "./fakeqcrew.mjs"`, 1)
		}
		write(t, filepath.Join(dir, p.file), text)
	}
	return node, dir
}

func runNode(t *testing.T, node, main string, env ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, main)
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestOpenCodeAndKiloPlugins(t *testing.T) {
	for _, file := range []string{"opencode_server.test.mjs", "opencode_tui.test.mjs"} {
		t.Run(file, func(t *testing.T) {
			node, dir := nodeDir(t, true)
			for _, name := range []string{"fakeqcrew.mjs", "harness.mjs", file} {
				write(t, filepath.Join(dir, name), read(t, filepath.Join("testdata", name)))
			}
			runNode(t, node, filepath.Join(dir, file))
		})
	}
}

// With a real process: a qcrew that says on stderr that it could not deliver
// gets the report again.
func TestOpenCodeTUIReportsAgain(t *testing.T) {
	node, dir := nodeDir(t, false)
	bin, record := reporter(t, dir, `[ -e '`+filepath.Join(dir, "seen")+`' ] || {
  : > '`+filepath.Join(dir, "seen")+`'; echo 'no server' >&2; exit 0; }`)
	write(t, filepath.Join(dir, "main.mjs"), `
import fs from "node:fs";
import plugin from "./tui.mjs";

const dispose = plugin.setup({
  ui: { router: { current: () => ({ type: "session", sessionID: "a" }) } },
  data: {
    listen: () => () => {},
    session: {
      get: () => ({ id: "a" }), family: () => [], status: () => "running",
      permission: { list: () => [] }, form: { list: () => [] },
    },
  },
});
const deadline = Date.now() + 20000;
const lines = () => { try { return fs.readFileSync(process.env.RECORD, "utf8"); } catch { return ""; } };
while (!lines().includes("--start=select") || !lines().includes("--state=working")) {
  if (Date.now() > deadline) throw new Error("no report: " + lines());
  await new Promise((resolve) => setTimeout(resolve, 10));
}
dispose();
`)
	runNode(t, node, filepath.Join(dir, "main.mjs"),
		"QCREW_PANE_ID=p", "QCREW_SESSION=s", "QCREW_BIN_PATH="+bin, "RECORD="+record)
	if first := strings.Split(read(t, record), "\n")[0]; !strings.HasPrefix(first,
		"pane report-agent --source=qcrew:opencode --agent-name=opencode --seq=") {
		t.Errorf("%q", first)
	}
}
