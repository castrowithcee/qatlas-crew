package sentinel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testCommands = []string{
	"go test ./...", "cargo test", "cargo nextest run", "pytest", "pytest -q tests", "python -m pytest",
	"python3 -m pytest -x", ".venv/bin/pytest", "npm test", "npm t", "npm run test", "pnpm test", "pnpm run test",
	"yarn test", "yarn run test", "bun test", "bun run test", "vitest", "vitest run", "npx vitest", "pnpm vitest",
	"pnpm exec vitest", "jest", "npx jest", "node_modules/.bin/jest", "playwright test", "npx playwright test",
	"pnpm playwright test", "dotnet test", "mvn test", "mvn -B clean test", "./mvnw test", "gradle test",
	"./gradlew test", "gradle clean test", "ctest", "ctest --output-on-failure", "make test", "make -C sub test", "just test",
}

// wantRefused hands every test command to the hook, also behind cd and a variable and in bash -c.
func wantRefused(t *testing.T, cwd string) {
	t.Helper()
	for _, c := range testCommands {
		for _, form := range []string{c, "cd sub && CI=1 " + c, "bash -c '" + c + "'"} {
			if answer := hook(t, cwd, form); !strings.Contains(answer, "qargus test run <project>") {
				t.Errorf("%q: %q", form, answer)
			}
		}
	}
	for _, c := range []string{"go build ./...", "npm run build", "just test-fast", "npm install jest",
		"pnpm add -D vitest", "python -m pip install pytest", "cargo build", "make", "gradle build -x test"} {
		if answer := hook(t, cwd, c); answer != "" {
			t.Errorf("%q: %q", c, answer)
		}
	}
}

func TestTestsElsewhere(t *testing.T) {
	needNode(t)
	l, _ := crew(t, true)
	cwd := t.TempDir()
	if answer := hook(t, cwd, "go test ./..."); answer != "" {
		t.Errorf("off by default: %q", answer)
	}
	if _, err := SetRule(t.Context(), l, TestsRulebook, true); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, cwd)

	const hint = `Run "ci" in <x> \ {"a":1}`
	if _, err := SetHint(l, "  "+hint+"  "); err != nil {
		t.Fatal(err)
	}
	quoted := strings.ReplaceAll(hint, `\`, `\\`)
	wantDenied(t, hook(t, cwd, "go test"), strings.ReplaceAll(quoted, `"`, `\"`))
	if _, err := SetHint(l, strings.Repeat("x", MaxHint+1)); err == nil {
		t.Error("a hint too long was taken")
	}
	if _, err := SetHint(l, strings.Repeat("x", MaxHint)); err != nil {
		t.Fatal(err)
	}
	if r := ReadRules(t.Context(), l); r.Tests.Problem != "" || !r.Tests.On {
		t.Errorf("longest hint: %+v", r.Tests)
	}

	if _, err := SetRule(t.Context(), l, TestsRulebook, false); err != nil {
		t.Fatal(err)
	}
	if answer := hook(t, cwd, "go test ./..."); answer != "" {
		t.Errorf("switched off: %q", answer)
	}
}

func TestOwnRulebooks(t *testing.T) {
	needNode(t)
	l, _ := crew(t, true)
	cwd := t.TempDir()
	mine, err := CopyTests(l)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CopyTests(l)
	if err != nil || second.Name != "tests-elsewhere-2" {
		t.Fatal(second, err)
	}
	broken := rulebookPath(l.Sentinel(), "broken")
	if err := os.MkdirAll(filepath.Dir(broken), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken, []byte(`{"rulebook_version":1,"name":"broken"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := SetRule(t.Context(), l, "broken", true); err == nil || !strings.Contains(err.Error(), "allowed_commands") {
		t.Errorf("invalid one: %v", err)
	}
	for _, name := range []string{mine.Name, second.Name, TestsRulebook} {
		if _, err := SetRule(t.Context(), l, name, true); err != nil {
			t.Fatal(err)
		}
	}

	// A file that turns invalid after switching on drops only its own rules.
	if err := os.WriteFile(mine.Path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantDenied(t, hook(t, cwd, "go test"), "/go-test")
	wantDenied(t, hook(t, cwd, "git reset --hard"), "Invalid JSON")
	if answer := hook(t, cwd, "git status"); answer != "" {
		t.Errorf("git status: %q", answer)
	}
	wantProblems(t, ReadRules(t.Context(), l), map[string]string{
		mine.Name: "Invalid JSON", second.Name: "", "broken": "allowed_commands",
	})
}

// wantProblems wants each rulebook of the user with a problem that holds the text, and none for "".
func wantProblems(t *testing.T, r Rules, want map[string]string) {
	t.Helper()
	if len(r.Own) != len(want) || r.Tests.Problem != "" {
		t.Fatalf("%+v", r)
	}
	for _, b := range r.Own {
		if part, ok := want[b.Name]; !ok || (part == "") != (b.Problem == "") || !strings.Contains(b.Problem, part) {
			t.Errorf("%+v", b)
		}
	}
}

func TestUpdateKeepsWhatTheUserWrote(t *testing.T) {
	l, _ := crew(t, false)
	dir, err := ownDir(l)
	if err != nil {
		t.Fatal(err)
	}
	path := rulebookPath(dir, TestsRulebook)
	if err := writeTests(dir, "old"); err != nil {
		t.Fatal(err)
	}
	if err := writeTests(dir, "new"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), `"reason": "new"`) {
		t.Errorf("not brought up to date: %s", b)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	syncTests(dir, "newer")
	if b, _ := os.ReadFile(path); string(b) != "mine" {
		t.Errorf("replaced: %s", b)
	}
	if r := ReadRules(t.Context(), l); r.Tests.Note == "" {
		t.Errorf("not said: %+v", r.Tests)
	}
}
