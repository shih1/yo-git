package cli

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"yo-git/internal/store"
)

// runSnapshot implements `yo-git snapshot <repo> [--ref main] [--paths src/,evals/] [--out ./dir]`
func runSnapshot(cfg Config, args []string) error {
	fs := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	ref := fs.String("ref", "", "Branch, tag, or commit SHA (defaults to repo default branch)")
	paths := fs.String("paths", "", "Comma-separated sparse paths to include (e.g. src/evals/,README.md)")
	outDir := fs.String("out", "", "Destination directory (defaults to ./<repo>-snapshot)")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return err
	}
	owner, name, err := parseOwnerRepo(cfg, fs.Arg(0))
	if err != nil {
		return err
	}
	dest := *outDir
	if dest == "" {
		dest = name + "-snapshot"
	}

	q := url.Values{}
	if *ref != "" {
		q.Set("ref", *ref)
	}
	if *paths != "" {
		q.Set("paths", *paths)
	}
	endpoint := fmt.Sprintf("%s/api/repos/%s/%s/snapshot", cfg.URL, owner, name)
	if enc := q.Encode(); enc != "" {
		endpoint += "?" + enc
	}

	start := time.Now()
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	if cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("snapshot request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	fileCount := 0
	var totalBytes int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		cleanRel := filepath.Clean(hdr.Name)
		if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			continue
		}
		target := filepath.Join(dest, cleanRel)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			n, copyErr := io.Copy(f, tr)
			_ = f.Close()
			if copyErr != nil {
				return copyErr
			}
			fileCount++
			totalBytes += n
		}
	}

	elapsed := time.Since(start).Milliseconds()
	commit := resp.Header.Get("X-Snapshot-Commit")
	if len(commit) > 10 {
		commit = commit[:10]
	}
	cacheStatus := resp.Header.Get("X-Snapshot-Cache")
	fmt.Printf("✓ Snapshot %s/%s@%s -> %s (%d files, %d bytes, cache=%s, %dms)\n",
		owner, name, commit, dest, fileCount, totalBytes, cacheStatus, elapsed)
	return nil
}

// runSubmit implements `yo-git submit [--repo owner/repo] --title "..." [--base main] --files a.py,b.py [--auto-land] [--check "evals:pass:98.4%"]`
func runSubmit(cfg Config, args []string) error {
	fs := flag.NewFlagSet("submit", flag.ContinueOnError)
	repoFlag := fs.String("repo", "", "owner/repo")
	title := fs.String("title", "", "Changeset title")
	body := fs.String("body", "", "Changeset description")
	base := fs.String("base", "main", "Base branch")
	filesFlag := fs.String("files", "", "Comma-separated local file paths to submit (no .git required)")
	deleteFlag := fs.String("delete", "", "Comma-separated repo paths to delete")
	checkFlag := fs.String("check", "", "Verification check in 'name:status:summary' format (e.g. 'evals:pass:98.4%')")
	autoLand := fs.Bool("auto-land", false, "Immediately lock-free land onto base branch")
	tokenFlag := fs.String("token", "", "Override access/agent token")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return err
	}
	if *tokenFlag != "" {
		cfg.Token = *tokenFlag
	}
	if strings.TrimSpace(*title) == "" {
		return errors.New("--title is required")
	}
	owner, name, err := parseOwnerRepo(cfg, *repoFlag)
	if err != nil {
		return err
	}

	type filePayload struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		Delete  bool   `json:"delete,omitempty"`
	}
	var files []filePayload
	for _, raw := range strings.Split(*filesFlag, ",") {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		// Supports either `path/in/repo` (reads same local path) or `repo/path=local/path`
		repoP, localP := p, p
		if idx := strings.IndexByte(p, '='); idx >= 0 {
			repoP = strings.TrimSpace(p[:idx])
			localP = strings.TrimSpace(p[idx+1:])
		}
		b, err := os.ReadFile(localP)
		if err != nil {
			return fmt.Errorf("read %s: %w", localP, err)
		}
		files = append(files, filePayload{Path: filepath.ToSlash(repoP), Content: string(b)})
	}
	for _, raw := range strings.Split(*deleteFlag, ",") {
		p := strings.TrimSpace(raw)
		if p != "" {
			files = append(files, filePayload{Path: filepath.ToSlash(p), Delete: true})
		}
	}
	if len(files) == 0 {
		return errors.New("provide --files path1,path2 (or --delete path)")
	}

	var checks []map[string]any
	if strings.TrimSpace(*checkFlag) != "" {
		parts := strings.SplitN(*checkFlag, ":", 3)
		cName := strings.TrimSpace(parts[0])
		cStatus := "pass"
		cSummary := ""
		if len(parts) >= 2 && strings.TrimSpace(parts[1]) != "" {
			cStatus = strings.TrimSpace(parts[1])
		}
		if len(parts) >= 3 {
			cSummary = strings.TrimSpace(parts[2])
		}
		checks = append(checks, map[string]any{
			"name":    cName,
			"status":  cStatus,
			"summary": cSummary,
		})
	}

	var res struct {
		Number       int    `json:"number"`
		State        string `json:"state"`
		HeadCommit   string `json:"head_commit"`
		LandedCommit string `json:"landed_commit"`
	}
	if err := apiCall(cfg, http.MethodPost, fmt.Sprintf("/api/repos/%s/%s/changesets", owner, name), map[string]any{
		"title":       *title,
		"body":        *body,
		"base_branch": *base,
		"files":       files,
		"checks":      checks,
		"auto_land":   *autoLand,
	}, &res); err != nil {
		return err
	}
	if res.State == "landed" {
		fmt.Printf("✓ Submitted & landed changeset #%d onto %s (commit %s)\n", res.Number, *base, shortSHA(res.LandedCommit))
	} else {
		fmt.Printf("✓ Submitted changeset #%d [%s] (%s)\n  Review Inbox: %s/%s/%s/inbox\n",
			res.Number, res.State, shortSHA(res.HeadCommit), cfg.URL, owner, name)
	}
	return nil
}

// runLand implements `yo-git land <number> [--repo owner/repo]`
func runLand(cfg Config, args []string) error {
	fs := flag.NewFlagSet("land", flag.ContinueOnError)
	repoFlag := fs.String("repo", "", "owner/repo")
	tokenFlag := fs.String("token", "", "Override access/agent token")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return err
	}
	if *tokenFlag != "" {
		cfg.Token = *tokenFlag
	}
	num := fs.Arg(0)
	if num == "" {
		return errors.New("usage: yo-git land <changeset-number> [--repo owner/repo]")
	}
	owner, name, err := parseOwnerRepo(cfg, *repoFlag)
	if err != nil {
		return err
	}
	var res struct {
		LandedCommit string `json:"landed_commit"`
	}
	if err := apiCall(cfg, http.MethodPost, fmt.Sprintf("/api/repos/%s/%s/changesets/%s/land", owner, name, num), nil, &res); err != nil {
		return err
	}
	fmt.Printf("✓ Landed changeset #%s (commit %s)\n", num, shortSHA(res.LandedCommit))
	return nil
}

// runChangesets implements `yo-git changesets [--repo owner/repo] [--state open|all]`
func runChangesets(cfg Config, args []string) error {
	fs := flag.NewFlagSet("changesets", flag.ContinueOnError)
	repoFlag := fs.String("repo", "", "owner/repo")
	stateFlag := fs.String("state", "open", "Filter by state (open|landed|closed|all)")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return err
	}
	owner, name, err := parseOwnerRepo(cfg, *repoFlag)
	if err != nil {
		return err
	}
	var res struct {
		Changesets []struct {
			Number       int      `json:"number"`
			State        string   `json:"state"`
			Title        string   `json:"title"`
			Author       string   `json:"author"`
			AuthorRole   string   `json:"author_role"`
			BaseBranch   string   `json:"base_branch"`
			ChangedPaths []string `json:"changed_paths"`
			Checks       []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"checks"`
		} `json:"changesets"`
	}
	if err := apiCall(cfg, http.MethodGet, fmt.Sprintf("/api/repos/%s/%s/changesets?state=%s", owner, name, url.QueryEscape(*stateFlag)), nil, &res); err != nil {
		return err
	}
	if len(res.Changesets) == 0 {
		fmt.Println("No changesets.")
		return nil
	}
	for _, cs := range res.Changesets {
		checkStr := ""
		if len(cs.Checks) > 0 {
			parts := make([]string, 0, len(cs.Checks))
			for _, c := range cs.Checks {
				parts = append(parts, c.Name+":"+c.Status)
			}
			checkStr = " [" + strings.Join(parts, ",") + "]"
		}
		fmt.Printf("#%d\t[%s]\t%s\tby %s (%s)\t%d files -> %s%s\n",
			cs.Number, cs.State, cs.Title, cs.Author, cs.AuthorRole, len(cs.ChangedPaths), cs.BaseBranch, checkStr)
	}
	return nil
}

func shortSHA(sha string) string {
	if len(sha) > 10 {
		return sha[:10]
	}
	return sha
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func getLocalBranchScope(branch string) []string {
	if branch == "" {
		return nil
	}
	out, err := exec.Command("git", "config", "--get", "branch."+branch+".scope").Output()
	if err != nil {
		return nil
	}
	return splitCSV(string(out))
}

func setLocalBranchScope(branch string, scopes []string) error {
	if branch == "" {
		return errors.New("not on a git branch")
	}
	if len(scopes) == 0 {
		_ = exec.Command("git", "config", "--unset", "branch."+branch+".scope").Run()
		return nil
	}
	return exec.Command("git", "config", "branch."+branch+".scope", strings.Join(scopes, ",")).Run()
}

func localChangedFiles(base string) []string {
	seen := map[string]bool{}
	var out []string
	addLines := func(raw []byte) {
		for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			l = strings.TrimSpace(l)
			if l != "" && !seen[l] {
				seen[l] = true
				out = append(out, l)
			}
		}
	}
	if base != "" {
		if b, err := exec.Command("git", "diff", "--name-only", base+"...HEAD").Output(); err == nil {
			addLines(b)
		}
	}
	if b, err := exec.Command("git", "diff", "--name-only").Output(); err == nil {
		addLines(b)
	}
	if b, err := exec.Command("git", "diff", "--cached", "--name-only").Output(); err == nil {
		addLines(b)
	}
	if b, err := exec.Command("git", "ls-files", "--others", "--exclude-standard").Output(); err == nil {
		addLines(b)
	}
	return out
}

func printSoftScopeWarning(scopePaths []string, base string) {
	if len(scopePaths) == 0 {
		return
	}
	changed := localChangedFiles(base)
	if len(changed) == 0 {
		return
	}
	rep := store.EvaluateScope(scopePaths, changed)
	if rep == nil {
		return
	}
	if rep.HasDrift {
		fmt.Printf("⚠ Soft scope warning: %d of %d changed files are outside declared folder scope [%s]:\n",
			len(rep.OutOfScope), rep.TotalFiles, strings.Join(rep.ScopePaths, ", "))
		for _, f := range rep.OutOfScope {
			fmt.Printf("    • %s\n", f)
		}
	} else {
		fmt.Printf("✓ Scope check: all %d changed files are inside [%s]\n", rep.TotalFiles, strings.Join(rep.ScopePaths, ", "))
	}
}

const scopeHookMarker = "# yo-git-scope-hook"

// installSoftScopeHook idempotently adds a non-blocking post-commit soft-warning hook to the local git repo.
func installSoftScopeHook() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--git-path", "hooks/post-commit").Output()
	if err != nil {
		return "", errors.New("not inside a git repository")
	}
	hookPath := strings.TrimSpace(string(out))
	if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
		return "", err
	}
	snippet := "\n" + scopeHookMarker + "\nif command -v yo-git >/dev/null 2>&1; then\n  yo-git branch check-commit || true\nfi\n"
	existing, err := os.ReadFile(hookPath)
	if err == nil {
		if strings.Contains(string(existing), scopeHookMarker) {
			return hookPath, nil
		}
		if err := os.WriteFile(hookPath, append(existing, []byte(snippet)...), 0o755); err != nil {
			return "", err
		}
		return hookPath, nil
	}
	content := "#!/bin/sh\n" + snippet
	if err := os.WriteFile(hookPath, []byte(content), 0o755); err != nil {
		return "", err
	}
	return hookPath, nil
}

// runBranch implements:
//   yo-git branch create <name> --scope "src/auth/,internal/auth/" [--base main]
//   yo-git branch scope [folders] [--base main]
//   yo-git branch list
//   yo-git branch hook install
//   yo-git branch check-commit
func runBranch(cfg Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: yo-git branch <create|scope|list|hook> [flags]")
	}
	switch args[0] {
	case "create", "new":
		fs := flag.NewFlagSet("branch create", flag.ContinueOnError)
		scopeFlag := fs.String("scope", "", "Folder(s) where the bulk of the change should be (CSV, e.g. src/auth/,docs/)")
		baseFlag := fs.String("base", "", "Optional starting ref/branch to branch from")
		repoFlag := fs.String("repo", "", "owner/repo (optional; auto-detected from origin)")
		noHook := fs.Bool("no-hook", false, "Skip installing the non-blocking post-commit scope hook")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		branchName := strings.TrimSpace(fs.Arg(0))
		if branchName == "" {
			return errors.New("usage: yo-git branch create <branch-name> --scope <folder1,folder2>")
		}
		gitArgs := []string{"checkout", "-b", branchName}
		if *baseFlag != "" {
			gitArgs = append(gitArgs, *baseFlag)
		}
		if err := runGitPassthrough("", gitArgs...); err != nil {
			return err
		}
		scopes := splitCSV(*scopeFlag)
		if len(scopes) > 0 {
			if err := setLocalBranchScope(branchName, scopes); err != nil {
				return err
			}
			if !*noHook {
				_, _ = installSoftScopeHook()
			}
			// Best-effort sync to yo-git server if origin is a yo-git repo
			if owner, name, err := parseOwnerRepo(cfg, *repoFlag); err == nil {
				_ = apiCall(cfg, http.MethodPut, fmt.Sprintf("/api/repos/%s/%s/branches/scope", owner, name), map[string]any{
					"branch":      branchName,
					"scope_paths": scopes,
				}, nil)
			}
			fmt.Printf("✓ Branch %q created with folder scope: %s (soft post-commit check active)\n", branchName, strings.Join(scopes, ", "))
		} else {
			fmt.Printf("✓ Branch %q created (tip: pass --scope <folder/> to track intended change scope)\n", branchName)
		}
		return nil

	case "scope":
		fs := flag.NewFlagSet("branch scope", flag.ContinueOnError)
		baseFlag := fs.String("base", "main", "Base branch to diff against for soft scope check")
		repoFlag := fs.String("repo", "", "owner/repo")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		branch := currentGitBranch()
		if branch == "" {
			return errors.New("not currently on a git branch")
		}
		if fs.NArg() > 0 {
			scopes := splitCSV(fs.Arg(0))
			if err := setLocalBranchScope(branch, scopes); err != nil {
				return err
			}
			_, _ = installSoftScopeHook()
			if owner, name, err := parseOwnerRepo(cfg, *repoFlag); err == nil {
				_ = apiCall(cfg, http.MethodPut, fmt.Sprintf("/api/repos/%s/%s/branches/scope", owner, name), map[string]any{
					"branch":      branch,
					"scope_paths": scopes,
				}, nil)
			}
			fmt.Printf("✓ Updated folder scope for %q: %s\n", branch, strings.Join(scopes, ", "))
			printSoftScopeWarning(scopes, *baseFlag)
			return nil
		}
		scopes := getLocalBranchScope(branch)
		if len(scopes) == 0 {
			fmt.Printf("Branch %q has no declared folder scope.\nSet one with: yo-git branch scope \"src/feature/\"\n", branch)
			return nil
		}
		fmt.Printf("Branch %q declared folder scope: %s\n", branch, strings.Join(scopes, ", "))
		printSoftScopeWarning(scopes, *baseFlag)
		return nil

	case "list", "ls":
		out, err := exec.Command("git", "for-each-ref", "--format=%(refname:short)", "refs/heads").Output()
		if err != nil {
			return errors.New("not inside a git repository")
		}
		cur := currentGitBranch()
		for _, b := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			b = strings.TrimSpace(b)
			if b == "" {
				continue
			}
			mark := " "
			if b == cur {
				mark = "*"
			}
			scopes := getLocalBranchScope(b)
			if len(scopes) > 0 {
				fmt.Printf("%s %-28s [scope: %s]\n", mark, b, strings.Join(scopes, ", "))
			} else {
				fmt.Printf("%s %s\n", mark, b)
			}
		}
		return nil

	case "hook":
		if len(args) >= 2 && args[1] == "install" {
			p, err := installSoftScopeHook()
			if err != nil {
				return err
			}
			fmt.Printf("✓ Installed non-blocking post-commit scope hook at %s\n", p)
			return nil
		}
		return errors.New("usage: yo-git branch hook install")

	case "check-commit":
		branch := currentGitBranch()
		scopes := getLocalBranchScope(branch)
		if len(scopes) == 0 {
			return nil
		}
		out, err := exec.Command("git", "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD").Output()
		if err != nil {
			return nil
		}
		var files []string
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			l = strings.TrimSpace(l)
			if l != "" {
				files = append(files, l)
			}
		}
		if len(files) == 0 {
			return nil
		}
		rep := store.EvaluateScope(scopes, files)
		if rep == nil {
			return nil
		}
		if rep.HasDrift {
			fmt.Printf("⚠ [yo-git scope] Soft warning: %d of %d files in this commit are outside [%s]: %s\n",
				len(rep.OutOfScope), rep.TotalFiles, strings.Join(rep.ScopePaths, ", "), strings.Join(rep.OutOfScope, ", "))
		} else {
			fmt.Printf("✓ [yo-git scope] Commit stays inside [%s] (%d/%d files)\n",
				strings.Join(rep.ScopePaths, ", "), rep.TotalFiles, rep.TotalFiles)
		}
		return nil

	default:
		return fmt.Errorf("unknown branch subcommand: %s (expected create|scope|list|hook)", args[0])
	}
}

func runSearch(cfg Config, args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	repoFlag := fs.String("repo", "", "Optional owner/repo filter")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return err
	}
	q := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if q == "" {
		return errors.New("usage: yo-git search <query> [--repo owner/repo]")
	}
	params := url.Values{"q": {q}}
	if *repoFlag != "" {
		params.Set("repo", *repoFlag)
	}
	var res struct {
		Results []struct {
			Owner string `json:"owner"`
			Repo  string `json:"repo"`
			Path  string `json:"path"`
			Line  int    `json:"line"`
			Text  string `json:"text"`
		} `json:"results"`
	}
	if err := apiCall(cfg, http.MethodGet, "/api/search?"+params.Encode(), nil, &res); err != nil {
		return err
	}
	if len(res.Results) == 0 {
		fmt.Println("No matches found.")
		return nil
	}
	for _, m := range res.Results {
		fmt.Printf("%s/%s:%s:%d  %s\n", m.Owner, m.Repo, m.Path, m.Line, m.Text)
	}
	return nil
}

func runRelease(cfg Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: yo-git release <list|create> [flags]")
	}
	switch args[0] {
	case "list", "ls":
		fs := flag.NewFlagSet("release list", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		var res struct {
			Releases []struct {
				Tag       string `json:"tag"`
				Title     string `json:"title"`
				CommitSHA string `json:"commit_sha"`
			} `json:"releases"`
		}
		if err := apiCall(cfg, http.MethodGet, fmt.Sprintf("/api/repos/%s/%s/releases", owner, name), nil, &res); err != nil {
			return err
		}
		for _, r := range res.Releases {
			fmt.Printf("%s\t%s\t(%s)\n", r.Tag, r.Title, shortSHA(r.CommitSHA))
		}
		if len(res.Releases) == 0 {
			fmt.Println("No releases.")
		}
		return nil
	case "create":
		fs := flag.NewFlagSet("release create", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		title := fs.String("title", "", "Release title")
		notes := fs.String("notes", "", "Release notes")
		target := fs.String("target", "", "Target branch/ref")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		tag := strings.TrimSpace(fs.Arg(0))
		if tag == "" {
			return errors.New("usage: yo-git release create <tag> [--title ...] [--notes ...]")
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		var rel struct {
			Tag       string `json:"tag"`
			CommitSHA string `json:"commit_sha"`
		}
		if err := apiCall(cfg, http.MethodPost, fmt.Sprintf("/api/repos/%s/%s/releases", owner, name), map[string]any{
			"tag":        tag,
			"title":      *title,
			"notes":      *notes,
			"target_ref": *target,
		}, &rel); err != nil {
			return err
		}
		fmt.Printf("✓ Published release %s (%s)\n  Archive: %s/api/repos/%s/%s/archive/%s.tar.gz\n",
			rel.Tag, shortSHA(rel.CommitSHA), cfg.URL, owner, name, rel.Tag)
		return nil
	default:
		return fmt.Errorf("unknown release subcommand: %s", args[0])
	}
}
