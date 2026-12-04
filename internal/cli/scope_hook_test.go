package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBranchCreateInstallsSoftPostCommitScopeHook(t *testing.T) {
	// Build a temporary yo-git binary to test real CLI + git post-commit hook execution
	binDir := t.TempDir()
	binPath := filepath.Join(binDir, "yo-git")
	build := exec.Command("go", "build", "-o", binPath, "../../cmd/yo-git")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build yo-git: %v\n%s", err, string(out))
	}

	repoDir := t.TempDir()
	baseEnv := make([]string, 0, len(os.Environ())+5)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		baseEnv = append(baseEnv, kv)
	}
	env := append(baseEnv,
		"PATH="+binDir+":"+os.Getenv("PATH"),
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL=tester@yo-git.local",
		"GIT_COMMITTER_NAME=tester",
		"GIT_COMMITTER_EMAIL=tester@yo-git.local",
	)
	run := func(name string, args ...string) string {
		t.Helper()
		c := exec.Command(name, args...)
		c.Dir = repoDir
		c.Env = env
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
		}
		return string(out)
	}

	run("git", "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo\n"), 0o644)
	run("git", "add", "README.md")
	run("git", "commit", "-m", "init")

	// Create branch with declared folder scope via yo-git CLI
	createOut := run(binPath, "branch", "create", "feat/auth", "--scope", "src/auth/")
	if !strings.Contains(createOut, "folder scope: src/auth/") {
		t.Fatalf("unexpected branch create output: %s", createOut)
	}

	// 1. In-scope commit -> hook reports clean
	_ = os.MkdirAll(filepath.Join(repoDir, "src", "auth"), 0o755)
	_ = os.WriteFile(filepath.Join(repoDir, "src", "auth", "login.go"), []byte("package auth\n"), 0o644)
	run("git", "add", ".")
	inOut := run("git", "commit", "-m", "Add login")
	if !strings.Contains(inOut, "Commit stays inside [src/auth/]") {
		t.Fatalf("expected clean scope hook output, got:\n%s", inOut)
	}

	// 2. Out-of-scope commit -> hook prints soft warning AND commit still succeeds!
	_ = os.MkdirAll(filepath.Join(repoDir, "infra"), 0o755)
	_ = os.WriteFile(filepath.Join(repoDir, "infra", "prod.yml"), []byte("replicas: 2\n"), 0o644)
	run("git", "add", ".")
	driftOut := run("git", "commit", "-m", "Touch infra")
	if !strings.Contains(driftOut, "Soft warning") || !strings.Contains(driftOut, "infra/prod.yml") {
		t.Fatalf("expected soft scope warning for infra/prod.yml, got:\n%s", driftOut)
	}

	// 3. `yo-git branch list` displays declared scope
	listOut := run(binPath, "branch", "list")
	if !strings.Contains(listOut, "feat/auth") || !strings.Contains(listOut, "[scope: src/auth/]") {
		t.Fatalf("expected branch list to show scope, got:\n%s", listOut)
	}
}
