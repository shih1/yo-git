package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"yo-git/internal/server"
)

func runCmd(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL=tester@yo-git.local",
		"GIT_COMMITTER_NAME=tester",
		"GIT_COMMITTER_EMAIL=tester@yo-git.local",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
	}
	return string(out)
}

func TestEndToEndGitAndPRMerge(t *testing.T) {
	dataDir := t.TempDir()
	srv, err := server.New(server.Config{
		DataDir:      dataDir,
		DefaultOwner: "yoshih",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Create repo via REST API
	body := `{"owner":"yoshih","name":"demo","description":"e2e test","init_readme":true}`
	resp, err := http.Post(ts.URL+"/api/repos", "application/json", strings.NewReader(body))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create repo failed: err=%v status=%v", err, resp)
	}

	// 2. Real git clone over HTTP
	work := t.TempDir()
	cloneURL := ts.URL + "/yoshih/demo.git"
	runCmd(t, work, "git", "clone", cloneURL, "repo")
	repoDir := filepath.Join(work, "repo")

	// 3. Create feature branch, add file, git push over HTTP
	runCmd(t, repoDir, "git", "checkout", "-b", "feat/hello")
	if err := os.WriteFile(filepath.Join(repoDir, "hello.txt"), []byte("hello yo-git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd(t, repoDir, "git", "add", "hello.txt")
	runCmd(t, repoDir, "git", "commit", "-m", "Add hello.txt")
	runCmd(t, repoDir, "git", "push", "-u", "origin", "feat/hello")

	// 4. Open PR via API
	prReq := `{"title":"Add hello","body":"testing merge","head_branch":"feat/hello","base_branch":"main"}`
	prResp, err := http.Post(ts.URL+"/api/repos/yoshih/demo/pulls", "application/json", strings.NewReader(prReq))
	if err != nil || prResp.StatusCode != http.StatusCreated {
		t.Fatalf("create PR failed: err=%v status=%v", err, prResp)
	}
	var pr struct{ Number int `json:"number"` }
	_ = json.NewDecoder(prResp.Body).Decode(&pr)

	// 5. Merge PR server-side
	mergeResp, err := http.Post(ts.URL+"/api/repos/yoshih/demo/pulls/1/merge", "application/json", bytes.NewReader(nil))
	if err != nil || mergeResp.StatusCode != http.StatusOK {
		t.Fatalf("merge PR failed: err=%v status=%v", err, mergeResp)
	}

	// 6. Pull main and confirm hello.txt exists
	runCmd(t, repoDir, "git", "checkout", "main")
	runCmd(t, repoDir, "git", "pull", "origin", "main")
	got, err := os.ReadFile(filepath.Join(repoDir, "hello.txt"))
	if err != nil || strings.TrimSpace(string(got)) != "hello yo-git" {
		t.Fatalf("expected merged hello.txt, got=%q err=%v", string(got), err)
	}
}
