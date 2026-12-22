package release

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"golang.org/x/crypto/ssh"
)

// releaseKeys returns the keys that releases of qcrew are signed with.
func releaseKeys(t *testing.T) []ssh.PublicKey {
	t.Helper()
	signers, err := os.ReadFile(filepath.Join("..", "..", ".github", "release-allowed-signers"))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := releasebuild.ParseAllowedSigners(signers, namespace)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// machine is a throwaway user account: an installer, a release server and an empty HOME below root.
type machine struct {
	root, script, version, url string
}

func newMachine(t *testing.T, script []byte, assets map[string][]byte, version string) *machine {
	t.Helper()
	server := releasetest.NewServer(t)
	server.Publish(version, assets)
	m := &machine{root: t.TempDir(), version: version, url: server.URL}
	for _, dir := range []string{"home", "tmp"} {
		if err := os.Mkdir(filepath.Join(m.root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	m.script = filepath.Join(m.root, "install.sh")
	if runtime.GOOS == "windows" {
		m.script = filepath.Join(m.root, "install.ps1")
	}
	if err := os.WriteFile(m.script, script, 0o600); err != nil {
		t.Fatal(err)
	}
	return m
}

// program is where the installer puts the program: the default prefix below HOME, on Windows the given one.
func (m *machine) program() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(m.root, "prefix", "bin", program+".exe")
	}
	return filepath.Join(m.root, "home", ".local", "bin", program)
}

func (m *machine) install(t *testing.T) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// Like "irm ... | iex", with errors made fatal so that a failed installation exits non-zero.
		cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
			"-Command", "$ErrorActionPreference = 'Stop'; Get-Content -Raw -LiteralPath '"+m.script+"' | Invoke-Expression")
	} else {
		cmd = exec.CommandContext(ctx, "sh", m.script, m.version)
	}
	cmd.Env = m.env()
	out, err := cmd.CombinedOutput()
	// Windows PowerShell wraps error records at the console width.
	return strings.Join(strings.Fields(string(out)), " "), err
}

// env is the environment of the current process without anything that points at the real account.
func (m *machine) env() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		// An inherited PSModulePath of PowerShell 7 breaks Windows PowerShell.
		if !strings.HasPrefix(name, "QCREW_") && name != "PSMODULEPATH" && name != "PROCESSOR_ARCHITEW6432" {
			env = append(env, kv)
		}
	}
	home, tmp := filepath.Join(m.root, "home"), filepath.Join(m.root, "tmp")
	env = append(env, "HOME="+home, "TMPDIR="+tmp, "SHELL=/bin/sh", "QCREW_INSTALL_BASE_URL="+m.url)
	if runtime.GOOS == "windows" {
		env = append(env, "USERPROFILE="+home, "LOCALAPPDATA="+home, "TEMP="+tmp, "TMP="+tmp,
			// The architecture of an emulated shell must not choose another archive.
			"PROCESSOR_ARCHITECTURE="+strings.ToUpper(runtime.GOARCH),
			"QCREW_VERSION="+m.version,
			"QCREW_INSTALL_PREFIX="+filepath.Join(m.root, "prefix"),
			"QCREW_INSTALL_USER_PATH_FILE="+filepath.Join(m.root, "user-path.txt"))
	}
	return env
}
