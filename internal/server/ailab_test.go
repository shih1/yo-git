package server_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"yo-git/internal/server"
)

func postJSON(t *testing.T, url, token string, payload any) *http.Response {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func readTarPaths(t *testing.T, r io.Reader) map[string]string {
	t.Helper()
	gz, err := gzip.NewReader(r)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	out := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}
		if hdr.Typeflag == tar.TypeReg {
			b, _ := io.ReadAll(tr)
			out[hdr.Name] = string(b)
		}
	}
	return out
}

func TestAILabPrimitivesEndToEnd(t *testing.T) {
	srv, err := server.New(server.Config{
		DataDir:      t.TempDir(),
		DefaultOwner: "yoshih",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Create repo with README
	resp := postJSON(t, ts.URL+"/api/repos", "", map[string]any{
		"owner":       "yoshih",
		"name":        "lab-core",
		"init_readme": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create repo status = %d", resp.StatusCode)
	}

	// 2. Concurrent Lock-Free Server-Side Changesets (5 agents landing disjoint files simultaneously)
	const nAgents = 5
	var wg sync.WaitGroup
	errs := make(chan error, nAgents)
	for i := 0; i < nAgents; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := postJSON(t, ts.URL+"/api/repos/yoshih/lab-core/changesets", "", map[string]any{
				"title":       fmt.Sprintf("Agent %d eval script", idx),
				"base_branch": "main",
				"auto_land":   true,
				"files": []map[string]any{
					{
						"path":    fmt.Sprintf("experiments/agent_%d.py", idx),
						"content": fmt.Sprintf("print('agent %d')\n", idx),
					},
				},
				"checks": []map[string]any{
					{"name": "evals", "status": "pass", "summary": "100%"},
				},
			})
			defer r.Body.Close()
			if r.StatusCode != http.StatusCreated {
				raw, _ := io.ReadAll(r.Body)
				errs <- fmt.Errorf("agent %d failed (%d): %s", idx, r.StatusCode, string(raw))
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}

	// 3. Cached Sparse Snapshots (MISS then HIT, only experiments/ included, zero .git)
	snapURL := ts.URL + "/api/repos/yoshih/lab-core/snapshot?ref=main&paths=experiments/"
	s1, err := http.Get(snapURL)
	if err != nil || s1.StatusCode != http.StatusOK {
		t.Fatalf("snapshot 1 failed: err=%v status=%v", err, s1)
	}
	if got := s1.Header.Get("X-Snapshot-Cache"); got != "MISS" {
		t.Fatalf("expected MISS on first snapshot, got %q", got)
	}
	files1 := readTarPaths(t, s1.Body)
	s1.Body.Close()
	if len(files1) != nAgents {
		t.Fatalf("expected %d sparse files in experiments/, got %d: %v", nAgents, len(files1), files1)
	}
	if _, hasReadme := files1["README.md"]; hasReadme {
		t.Fatalf("sparse snapshot should not include README.md outside requested paths")
	}

	s2, err := http.Get(snapURL)
	if err != nil || s2.StatusCode != http.StatusOK {
		t.Fatalf("snapshot 2 failed: err=%v status=%v", err, s2)
	}
	if got := s2.Header.Get("X-Snapshot-Cache"); got != "HIT" {
		t.Fatalf("expected HIT on second snapshot, got %q", got)
	}
	s2.Body.Close()

	// 4. Agent IAM Policy Enforcement + Review Inbox Land
	tokResp := postJSON(t, ts.URL+"/api/tokens", "", map[string]any{
		"name":        "eval-bot",
		"owner":       "yoshih",
		"role":        "agent",
		"allow_paths": []string{"experiments/**"},
		"deny_paths":  []string{"infra/**"},
		"allow_land":  false,
	})
	if tokResp.StatusCode != http.StatusCreated {
		t.Fatalf("create agent token status = %d", tokResp.StatusCode)
	}
	var tok struct {
		Value string `json:"value"`
	}
	_ = json.NewDecoder(tokResp.Body).Decode(&tok)
	tokResp.Body.Close()
	if !strings.HasPrefix(tok.Value, "yoagt_") {
		t.Fatalf("expected yoagt_ prefix, got %q", tok.Value)
	}

	// 4a. Agent tries to touch infra/** -> 403 Forbidden
	deniedPath := postJSON(t, ts.URL+"/api/repos/yoshih/lab-core/changesets", tok.Value, map[string]any{
		"title": "Sneaky infra edit",
		"files": []map[string]any{{"path": "infra/prod.yaml", "content": "replicas: 999\n"}},
	})
	deniedPath.Body.Close()
	if deniedPath.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for denied path, got %d", deniedPath.StatusCode)
	}

	// 4b. Agent tries to auto-land onto main -> 403 Forbidden
	deniedLand := postJSON(t, ts.URL+"/api/repos/yoshih/lab-core/changesets", tok.Value, map[string]any{
		"title":     "Try direct land",
		"auto_land": true,
		"files":     []map[string]any{{"path": "experiments/new.py", "content": "x = 1\n"}},
	})
	deniedLand.Body.Close()
	if deniedLand.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed auto_land, got %d", deniedLand.StatusCode)
	}

	// 4c. Agent submits to Review Inbox (auto_land: false, path in experiments/**) -> 201 Created
	okSubmit := postJSON(t, ts.URL+"/api/repos/yoshih/lab-core/changesets", tok.Value, map[string]any{
		"title": "Add eval v2",
		"files": []map[string]any{{"path": "experiments/eval_v2.py", "content": "score = 0.99\n"}},
		"checks": []map[string]any{
			{"name": "evals", "status": "pass", "summary": "99.0%"},
		},
	})
	var cs struct {
		Number     int    `json:"number"`
		State      string `json:"state"`
		AuthorRole string `json:"author_role"`
	}
	_ = json.NewDecoder(okSubmit.Body).Decode(&cs)
	okSubmit.Body.Close()
	if okSubmit.StatusCode != http.StatusCreated || cs.State != "open" || cs.AuthorRole != "agent" {
		t.Fatalf("expected open agent changeset, status=%d cs=%+v", okSubmit.StatusCode, cs)
	}

	// 4d. Human lands the agent's changeset from the Review Inbox -> 200 OK
	landResp := postJSON(t, fmt.Sprintf("%s/api/repos/yoshih/lab-core/changesets/%d/land", ts.URL, cs.Number), "", nil)
	landResp.Body.Close()
	if landResp.StatusCode != http.StatusOK {
		t.Fatalf("human land failed with status %d", landResp.StatusCode)
	}

	// Verify file now exists on main via blob API
	blobResp, err := http.Get(ts.URL + "/api/repos/yoshih/lab-core/blob?ref=main&path=experiments/eval_v2.py")
	if err != nil || blobResp.StatusCode != http.StatusOK {
		t.Fatalf("expected landed file on main, err=%v status=%v", err, blobResp)
	}
	blobResp.Body.Close()
}

func TestBranchFolderScopeAndPRSoftWarning(t *testing.T) {
	srv, err := server.New(server.Config{
		DataDir:      t.TempDir(),
		DefaultOwner: "yoshih",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Create repo
	r := postJSON(t, ts.URL+"/api/repos", "", map[string]any{
		"owner":       "yoshih",
		"name":        "scoped-app",
		"init_readme": true,
	})
	r.Body.Close()

	// 2. Register folder scope for branch feat/auth -> ["src/auth/"]
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/repos/yoshih/scoped-app/branches/scope",
		strings.NewReader(`{"branch":"feat/auth","scope_paths":["src/auth/"]}`))
	req.Header.Set("Content-Type", "application/json")
	scopeResp, err := http.DefaultClient.Do(req)
	if err != nil || scopeResp.StatusCode != http.StatusOK {
		t.Fatalf("set branch scope failed: err=%v status=%v", err, scopeResp)
	}
	scopeResp.Body.Close()

	// 3. Push a branch with 1 in-scope file (src/auth/login.go) and 1 out-of-scope file (infra/deploy.yml)
	work := t.TempDir()
	runCmd(t, work, "git", "clone", ts.URL+"/yoshih/scoped-app.git", "repo")
	repoDir := work + "/repo"
	runCmd(t, repoDir, "git", "checkout", "-b", "feat/auth")
	runCmd(t, repoDir, "mkdir", "-p", "src/auth", "infra")
	runCmd(t, repoDir, "sh", "-c", "echo 'package auth' > src/auth/login.go && echo 'env: prod' > infra/deploy.yml")
	runCmd(t, repoDir, "git", "add", ".")
	runCmd(t, repoDir, "git", "commit", "-m", "Add auth + accidental infra touch")
	runCmd(t, repoDir, "git", "push", "-u", "origin", "feat/auth")

	// 4. Create PR WITHOUT passing scope_paths -> should auto-inherit from feat/auth branch scope
	prResp := postJSON(t, ts.URL+"/api/repos/yoshih/scoped-app/pulls", "", map[string]any{
		"title":       "Add auth login",
		"head_branch": "feat/auth",
		"base_branch": "main",
	})
	var prCreated struct {
		Number     int      `json:"number"`
		ScopePaths []string `json:"scope_paths"`
	}
	_ = json.NewDecoder(prResp.Body).Decode(&prCreated)
	prResp.Body.Close()
	if len(prCreated.ScopePaths) != 1 || prCreated.ScopePaths[0] != "src/auth/" {
		t.Fatalf("expected PR to inherit branch scope [src/auth/], got %v", prCreated.ScopePaths)
	}

	// 5. Fetch PR detail -> verify soft scope drift report flags infra/deploy.yml
	getResp, err := http.Get(fmt.Sprintf("%s/api/repos/yoshih/scoped-app/pulls/%d", ts.URL, prCreated.Number))
	if err != nil || getResp.StatusCode != http.StatusOK {
		t.Fatalf("get PR failed: err=%v status=%v", err, getResp)
	}
	var detail struct {
		ScopeReport struct {
			HasDrift   bool     `json:"has_drift"`
			InScope    []string `json:"in_scope"`
			OutOfScope []string `json:"out_of_scope"`
		} `json:"scope_report"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&detail)
	getResp.Body.Close()
	if !detail.ScopeReport.HasDrift || len(detail.ScopeReport.OutOfScope) != 1 || detail.ScopeReport.OutOfScope[0] != "infra/deploy.yml" {
		t.Fatalf("expected soft drift on infra/deploy.yml, got %+v", detail.ScopeReport)
	}

	// 6. Soft warning only -> merge must STILL succeed!
	mergeResp := postJSON(t, fmt.Sprintf("%s/api/repos/yoshih/scoped-app/pulls/%d/merge", ts.URL, prCreated.Number), "", nil)
	mergeResp.Body.Close()
	if mergeResp.StatusCode != http.StatusOK {
		t.Fatalf("expected soft-warn PR merge to succeed, got %d", mergeResp.StatusCode)
	}
}

func TestServerBranchCreateAndPRListScopeReport(t *testing.T) {
	srv, err := server.New(server.Config{
		DataDir:      t.TempDir(),
		DefaultOwner: "yoshih",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Create repo with README
	r := postJSON(t, ts.URL+"/api/repos", "", map[string]any{
		"owner":       "yoshih",
		"name":        "branch-scope-demo",
		"init_readme": true,
	})
	r.Body.Close()

	// 2. Create branch server-side with folder scope via POST /branches
	br := postJSON(t, ts.URL+"/api/repos/yoshih/branch-scope-demo/branches", "", map[string]any{
		"name":        "feat/ui-polish",
		"from_ref":    "main",
		"scope_paths": []string{"web/ui/"},
	})
	if br.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(br.Body)
		t.Fatalf("create branch failed (%d): %s", br.StatusCode, string(raw))
	}
	br.Body.Close()

	// 3. Commit 1 in-scope file (large) and 1 out-of-scope file (small) on feat/ui-polish
	work := t.TempDir()
	runCmd(t, work, "git", "clone", ts.URL+"/yoshih/branch-scope-demo.git", "repo")
	repoDir := work + "/repo"
	runCmd(t, repoDir, "git", "checkout", "feat/ui-polish")
	runCmd(t, repoDir, "mkdir", "-p", "web/ui", "ops")
	runCmd(t, repoDir, "sh", "-c", "printf 'a\nb\nc\nd\ne\nf\ng\nh\ni\n' > web/ui/app.js && echo 'x' > ops/cfg.yaml")
	runCmd(t, repoDir, "git", "add", ".")
	runCmd(t, repoDir, "git", "commit", "-m", "UI update + small ops tweak")
	runCmd(t, repoDir, "git", "push", "origin", "feat/ui-polish")

	// 4. Open PR (inherits web/ui/ scope)
	prResp := postJSON(t, ts.URL+"/api/repos/yoshih/branch-scope-demo/pulls", "", map[string]any{
		"title":       "Polish UI",
		"head_branch": "feat/ui-polish",
		"base_branch": "main",
	})
	prResp.Body.Close()

	// 5. Verify GET /pulls list includes scope_report with 90% in-scope lines
	listResp, err := http.Get(ts.URL + "/api/repos/yoshih/branch-scope-demo/pulls")
	if err != nil || listResp.StatusCode != http.StatusOK {
		t.Fatalf("list pulls failed: err=%v status=%v", err, listResp)
	}
	var list struct {
		Pulls []struct {
			Number      int `json:"number"`
			ScopeReport *struct {
				HasDrift       bool `json:"has_drift"`
				InScopeLinePct int  `json:"in_scope_line_pct"`
			} `json:"scope_report"`
		} `json:"pulls"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&list)
	listResp.Body.Close()
	if len(list.Pulls) != 1 || list.Pulls[0].ScopeReport == nil {
		t.Fatalf("expected scope_report in PR list, got %+v", list)
	}
	if !list.Pulls[0].ScopeReport.HasDrift || list.Pulls[0].ScopeReport.InScopeLinePct != 90 {
		t.Fatalf("expected drift with 90%% lines in scope, got %+v", list.Pulls[0].ScopeReport)
	}

	// 6. PATCH PR scope_paths to include ops/ -> drift clears
	patchReq, _ := http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/repos/yoshih/branch-scope-demo/pulls/%d", ts.URL, list.Pulls[0].Number),
		strings.NewReader(`{"scope_paths":["web/ui/","ops/"]}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp, err := http.DefaultClient.Do(patchReq)
	if err != nil || patchResp.StatusCode != http.StatusOK {
		t.Fatalf("patch PR scope failed: err=%v status=%v", err, patchResp)
	}
	patchResp.Body.Close()

	getResp, _ := http.Get(fmt.Sprintf("%s/api/repos/yoshih/branch-scope-demo/pulls/%d", ts.URL, list.Pulls[0].Number))
	var updated struct {
		ScopeReport struct {
			HasDrift       bool `json:"has_drift"`
			InScopeLinePct int  `json:"in_scope_line_pct"`
		} `json:"scope_report"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&updated)
	getResp.Body.Close()
	if updated.ScopeReport.HasDrift || updated.ScopeReport.InScopeLinePct != 100 {
		t.Fatalf("expected clean 100%% scope after PATCH, got %+v", updated.ScopeReport)
	}
}

func TestRemoteAuthGuardProtectsMutations(t *testing.T) {
	srv, err := server.New(server.Config{
		DataDir:      t.TempDir(),
		DefaultOwner: "yoshih",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Health endpoint starts in open mode before tokens exist
	h1, err := http.Get(ts.URL + "/api/health")
	if err != nil || h1.StatusCode != http.StatusOK {
		t.Fatalf("health failed: err=%v status=%v", err, h1)
	}
	var health struct {
		OK       bool   `json:"ok"`
		AuthMode string `json:"auth_mode"`
	}
	_ = json.NewDecoder(h1.Body).Decode(&health)
	h1.Body.Close()
	if !health.OK || health.AuthMode != "open" {
		t.Fatalf("expected open health mode, got %+v", health)
	}

	// 2. Create first admin token -> switches server to protected mode for remote traffic
	tokResp := postJSON(t, ts.URL+"/api/tokens", "", map[string]any{
		"name":  "mac-admin",
		"owner": "yoshih",
		"role":  "human",
	})
	var tok struct{ Value string `json:"value"` }
	_ = json.NewDecoder(tokResp.Body).Decode(&tok)
	tokResp.Body.Close()

	// 3. Simulated Cloudflare Tunnel request (CF-Connecting-IP header) WITHOUT token -> 401 Unauthorized
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/repos", strings.NewReader(`{"name":"hack"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("CF-Connecting-IP", "203.0.113.42")
	unauth, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated remote mutation, got %d", unauth.StatusCode)
	}

	// 4. Same remote request WITH Bearer token -> 201 Created
	req2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/repos", strings.NewReader(`{"name":"legit"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("CF-Connecting-IP", "203.0.113.42")
	req2.Header.Set("Authorization", "Bearer "+tok.Value)
	authed, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	authed.Body.Close()
	if authed.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for authenticated remote mutation, got %d", authed.StatusCode)
	}

	// 5. Health now reports protected mode
	h2, _ := http.Get(ts.URL + "/api/health")
	_ = json.NewDecoder(h2.Body).Decode(&health)
	h2.Body.Close()
	if health.AuthMode != "protected" {
		t.Fatalf("expected protected health mode, got %+v", health)
	}
}

func TestGitHubCollaborationFeatures(t *testing.T) {
	srv, err := server.New(server.Config{
		DataDir:      t.TempDir(),
		DefaultOwner: "yoshih",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Create repo & push a feature branch
	r := postJSON(t, ts.URL+"/api/repos", "", map[string]any{"owner": "yoshih", "name": "collab", "init_readme": true})
	r.Body.Close()

	work := t.TempDir()
	runCmd(t, work, "git", "clone", ts.URL+"/yoshih/collab.git", "repo")
	repoDir := work + "/repo"
	runCmd(t, repoDir, "git", "checkout", "-b", "feat/search-me")
	runCmd(t, repoDir, "sh", "-c", "echo 'const MagicToken = 42' > app.js")
	runCmd(t, repoDir, "git", "add", "app.js")
	runCmd(t, repoDir, "git", "commit", "-m", "Add MagicToken")
	runCmd(t, repoDir, "git", "push", "-u", "origin", "feat/search-me")

	// 2. Open PR
	prResp := postJSON(t, ts.URL+"/api/repos/yoshih/collab/pulls", "", map[string]any{
		"title":       "Add MagicToken",
		"head_branch": "feat/search-me",
		"base_branch": "main",
	})
	var pr struct{ Number int `json:"number"` }
	_ = json.NewDecoder(prResp.Body).Decode(&pr)
	prResp.Body.Close()

	// 3. Add inline line comment + resolve it + submit approval review
	ilResp := postJSON(t, fmt.Sprintf("%s/api/repos/yoshih/collab/pulls/%d/inline-comments", ts.URL, pr.Number), "", map[string]any{
		"path": "app.js", "line": 1, "body": "Nice constant!",
	})
	var withIL struct {
		InlineComments []struct {
			ID       string `json:"id"`
			Resolved bool   `json:"resolved"`
		} `json:"inline_comments"`
	}
	_ = json.NewDecoder(ilResp.Body).Decode(&withIL)
	ilResp.Body.Close()
	if ilResp.StatusCode != http.StatusCreated || len(withIL.InlineComments) != 1 {
		t.Fatalf("inline comment failed: status=%d got=%+v", ilResp.StatusCode, withIL)
	}
	resReq, _ := http.NewRequest(http.MethodPatch,
		fmt.Sprintf("%s/api/repos/yoshih/collab/pulls/%d/inline-comments/%s", ts.URL, pr.Number, withIL.InlineComments[0].ID),
		strings.NewReader(`{"resolved":true}`))
	resReq.Header.Set("Content-Type", "application/json")
	resResp, _ := http.DefaultClient.Do(resReq)
	resResp.Body.Close()
	if resResp.StatusCode != http.StatusOK {
		t.Fatalf("resolve inline comment failed: %d", resResp.StatusCode)
	}

	revResp := postJSON(t, fmt.Sprintf("%s/api/repos/yoshih/collab/pulls/%d/reviews", ts.URL, pr.Number), "", map[string]any{
		"state": "approved", "body": "LGTM!",
	})
	revResp.Body.Close()
	if revResp.StatusCode != http.StatusCreated {
		t.Fatalf("review failed: %d", revResp.StatusCode)
	}

	// 4. Run lightweight CI on the PR branch
	ciResp := postJSON(t, ts.URL+"/api/repos/yoshih/collab/ci/run", "", map[string]any{
		"ref": "feat/search-me", "command": "test -f app.js && echo CI_OK",
	})
	var ciRun struct {
		Status string `json:"status"`
		Output string `json:"output"`
	}
	_ = json.NewDecoder(ciResp.Body).Decode(&ciRun)
	ciResp.Body.Close()
	if ciResp.StatusCode != http.StatusOK || ciRun.Status != "pass" || !strings.Contains(ciRun.Output, "CI_OK") {
		t.Fatalf("CI run failed: status=%d run=%+v", ciResp.StatusCode, ciRun)
	}

	// 5. Squash & merge + delete head branch
	mResp := postJSON(t, fmt.Sprintf("%s/api/repos/yoshih/collab/pulls/%d/merge", ts.URL, pr.Number), "", map[string]any{
		"strategy": "squash", "delete_branch": true,
	})
	var mRes struct {
		Strategy      string `json:"strategy"`
		BranchDeleted bool   `json:"branch_deleted"`
	}
	_ = json.NewDecoder(mResp.Body).Decode(&mRes)
	mResp.Body.Close()
	if mResp.StatusCode != http.StatusOK || mRes.Strategy != "squash" || !mRes.BranchDeleted {
		t.Fatalf("squash merge failed: status=%d res=%+v", mResp.StatusCode, mRes)
	}

	// 6. Cross-repo code search finds MagicToken on main
	sResp, err := http.Get(ts.URL + "/api/search?q=MagicToken")
	if err != nil || sResp.StatusCode != http.StatusOK {
		t.Fatalf("search failed: err=%v status=%v", err, sResp)
	}
	var sRes struct {
		Results []struct {
			Path string `json:"path"`
			Line int    `json:"line"`
		} `json:"results"`
	}
	_ = json.NewDecoder(sResp.Body).Decode(&sRes)
	sResp.Body.Close()
	if len(sRes.Results) == 0 || sRes.Results[0].Path != "app.js" {
		t.Fatalf("expected search hit in app.js, got %+v", sRes.Results)
	}

	// 7. Create Release v0.1.0 & download .tar.gz archive
	relResp := postJSON(t, ts.URL+"/api/repos/yoshih/collab/releases", "", map[string]any{
		"tag": "v0.1.0", "title": "First Release", "notes": "Ships MagicToken",
	})
	relResp.Body.Close()
	if relResp.StatusCode != http.StatusCreated {
		t.Fatalf("create release failed: %d", relResp.StatusCode)
	}
	archResp, err := http.Get(ts.URL + "/api/repos/yoshih/collab/archive/v0.1.0.tar.gz")
	if err != nil || archResp.StatusCode != http.StatusOK {
		t.Fatalf("archive download failed: err=%v status=%v", err, archResp)
	}
	archFiles := readTarPaths(t, archResp.Body)
	archResp.Body.Close()
	if _, ok := archFiles["app.js"]; !ok {
		t.Fatalf("expected app.js in release archive, got %v", archFiles)
	}

	// 8. Activity feed recorded events
	aResp, _ := http.Get(ts.URL + "/api/activity")
	var aRes struct{ Activity []any `json:"activity"` }
	_ = json.NewDecoder(aResp.Body).Decode(&aRes)
	aResp.Body.Close()
	if len(aRes.Activity) < 3 {
		t.Fatalf("expected >=3 activity events, got %d", len(aRes.Activity))
	}
}
