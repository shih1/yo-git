package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type Config struct {
	URL   string `json:"url"`
	Owner string `json:"owner"`
	Token string `json:"token,omitempty"`
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "yo-git", "config.json")
}

func LoadConfig() Config {
	cfg := Config{
		URL:   "http://localhost:3000",
		Owner: "yoshih",
	}
	if raw, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if v := os.Getenv("YO_GIT_URL"); v != "" {
		cfg.URL = v
	}
	if v := os.Getenv("YO_GIT_OWNER"); v != "" {
		cfg.Owner = v
	}
	if v := os.Getenv("YO_GIT_TOKEN"); v != "" {
		cfg.Token = v
	}
	cfg.URL = strings.TrimRight(cfg.URL, "/")
	if cfg.Owner == "" {
		cfg.Owner = "yoshih"
	}
	return cfg
}

func SaveConfig(cfg Config) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(raw, '\n'), 0o600)
}

func apiCall(cfg Config, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, cfg.URL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.Token != "" {
		req.SetBasicAuth(cfg.Owner, cfg.Token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("request %s %s failed (is yo-git server running at %s?): %w", method, path, cfg.URL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var errObj struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &errObj) == nil && errObj.Error != "" {
			return errors.New(errObj.Error)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func Run(args []string) int {
	if len(args) == 0 {
		printUsage()
		return 0
	}
	cfg := LoadConfig()
	var err error
	switch args[0] {
	case "repo":
		err = runRepo(cfg, args[1:])
	case "branch":
		err = runBranch(cfg, args[1:])
	case "pr":
		err = runPR(cfg, args[1:])
	case "issue":
		err = runIssue(cfg, args[1:])
	case "snapshot":
		err = runSnapshot(cfg, args[1:])
	case "submit":
		err = runSubmit(cfg, args[1:])
	case "land":
		err = runLand(cfg, args[1:])
	case "changesets", "cs":
		err = runChangesets(cfg, args[1:])
	case "search":
		err = runSearch(cfg, args[1:])
	case "release":
		err = runRelease(cfg, args[1:])
	case "auth":
		err = runAuth(cfg, args[1:])
	case "config":
		err = runConfig(cfg, args[1:])
	case "help", "-h", "--help":
		printUsage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", args[0])
		printUsage()
		return 1
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func printUsage() {
	fmt.Print(`yo-git — self-hosted GitHub-compatible CLI & server

Usage:
  yo-git <command> <subcommand> [flags]

Commands:
  serve                         Run the yo-git web & Git Smart HTTP server
  repo create [name]            Create a new repo (supports --source . --push --mirror <url>)
  repo list                     List repositories
  repo clone <repo> [dir]       Clone a repository via standard git
  repo import <github-url>      Import a repository from GitHub (with optional mirror)
  repo view [owner/repo]        View repository info (--web to open in browser)
  repo mirror [owner/repo]      Sync outbound GitHub mirror immediately
  repo delete <owner/repo>      Delete a repository (--yes)

  branch create <name> --scope  Create branch with declared folder scope + soft post-commit hook
  branch scope [folders]        View/set current branch folder scope & check for drift
  branch list                   List local branches and their declared folder scopes
  branch hook install           Install non-blocking post-commit scope hook in this repo

  pr list                       List pull requests (with scope drift status)
  pr view <number>              View pull request details & scope drift report
  pr create                     Create a pull request (inherits branch --scope, warns on drift)
  pr merge <number>             Merge a pull request server-side

  issue list                    List issues for current (or --repo) repository
  issue create                  Create a new issue

  AI-Lab Source Control (Scion + Antique + Agent IAM):
  snapshot <repo>               Instant, cached sparse checkout (--ref main --paths src/ --out dir)
  submit --title ...            API-first server-side changeset commit (zero .git needed)
  land <number>                 Lock-free server-side CAS merge onto base branch
  changesets                    List changesets and verification checks

  auth login                    Configure server URL, owner, and access token
  auth token create [name]      Create human or path-scoped --agent IAM token
  config set-url <url>          Set the yo-git server URL (default: http://localhost:3000)
  config show                   Show current CLI configuration

Examples:
  yo-git snapshot my-app --ref main --paths src/evals/ --out ./sandbox
  yo-git submit --repo my-app --title "Tune evals" --files experiments/run.py --check "evals:pass:98.4%"
  yo-git land 1 --repo my-app
  yo-git auth token create eval-bot --agent --allow "experiments/**" --deny "infra/**"
`)
}

func parseOwnerRepo(cfg Config, raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return detectRepoFromGit(cfg)
	}
	if strings.Contains(raw, "/") {
		parts := strings.SplitN(raw, "/", 2)
		return parts[0], strings.TrimSuffix(parts[1], ".git"), nil
	}
	return cfg.Owner, strings.TrimSuffix(raw, ".git"), nil
}

func detectRepoFromGit(cfg Config) (string, string, error) {
	out, err := exec.Command("git", "remote", "get-url", "origin").Output()
	if err != nil {
		return "", "", errors.New("could not detect repo from git origin remote; pass --repo owner/name")
	}
	raw := strings.TrimSpace(string(out))
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("cannot parse origin URL %q", raw)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return "", "", fmt.Errorf("cannot infer owner/repo from %q", raw)
	}
	return parts[len(parts)-2], strings.TrimSuffix(parts[len(parts)-1], ".git"), nil
}

func currentGitBranch() string {
	out, err := exec.Command("git", "branch", "--show-current").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func runGitPassthrough(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

func openBrowser(rawURL string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	_ = cmd.Start()
}

func runRepo(cfg Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: yo-git repo <create|list|clone|import|view|mirror|delete>")
	}
	switch args[0] {
	case "list", "ls":
		var res struct {
			Repos []struct {
				Owner         string `json:"owner"`
				Name          string `json:"name"`
				Description   string `json:"description"`
				DefaultBranch string `json:"default_branch"`
				MirrorStatus  string `json:"mirror_status"`
				OpenIssues    int    `json:"open_issues"`
				OpenPRs       int    `json:"open_prs"`
			} `json:"repos"`
		}
		if err := apiCall(cfg, http.MethodGet, "/api/repos", nil, &res); err != nil {
			return err
		}
		if len(res.Repos) == 0 {
			fmt.Println("No repositories yet. Create one with: yo-git repo create <name>")
			return nil
		}
		for _, r := range res.Repos {
			mirror := ""
			if r.MirrorStatus != "" {
				mirror = fmt.Sprintf("  [mirror:%s]", r.MirrorStatus)
			}
			fmt.Printf("%s/%s\t(%s)\tissues:%d prs:%d%s\t%s\n",
				r.Owner, r.Name, r.DefaultBranch, r.OpenIssues, r.OpenPRs, mirror, r.Description)
		}
		return nil

	case "create":
		fs := flag.NewFlagSet("repo create", flag.ContinueOnError)
		owner := fs.String("owner", cfg.Owner, "Repository owner")
		desc := fs.String("desc", "", "Repository description")
		priv := fs.Bool("private", false, "Make repository private")
		readme := fs.Bool("readme", false, "Initialize with README.md")
		source := fs.String("source", "", "Path to local git repo (e.g. '.') to wire remote")
		remote := fs.String("remote", "origin", "Remote name when using --source")
		push := fs.Bool("push", false, "Push current branch after creating (requires --source)")
		mirrorURL := fs.String("mirror", "", "Outbound GitHub mirror URL")
		mirrorTok := fs.String("mirror-token", "", "GitHub PAT for outbound mirror")
		noMirrorAuto := fs.Bool("no-mirror-auto", false, "Disable automatic mirror push")
		branch := fs.String("branch", "main", "Default branch name")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}

		name := fs.Arg(0)
		if name == "" && *source != "" {
			abs, err := filepath.Abs(*source)
			if err == nil {
				name = filepath.Base(abs)
			}
		}
		if name == "" {
			return errors.New("repository name required: yo-git repo create <name> [--source . --push]")
		}
		if strings.Contains(name, "/") {
			p := strings.SplitN(name, "/", 2)
			*owner, name = p[0], p[1]
		}
		// Never init README if pushing an existing local repo
		initReadme := *readme && *source == ""

		payload := map[string]any{
			"owner":          *owner,
			"name":           name,
			"description":    *desc,
			"default_branch": *branch,
			"private":        *priv,
			"init_readme":    initReadme,
			"mirror_url":     *mirrorURL,
			"mirror_token":   *mirrorTok,
			"mirror_auto":    !*noMirrorAuto,
		}
		var created struct {
			Owner string `json:"owner"`
			Name  string `json:"name"`
		}
		if err := apiCall(cfg, http.MethodPost, "/api/repos", payload, &created); err != nil {
			return err
		}

		webURL := fmt.Sprintf("%s/%s/%s", cfg.URL, created.Owner, created.Name)
		cloneURL := webURL + ".git"
		fmt.Printf("✓ Created repository %s/%s\n", created.Owner, created.Name)
		fmt.Printf("  Web:   %s\n", webURL)
		fmt.Printf("  Clone: %s\n", cloneURL)

		if *source != "" {
			abs, err := filepath.Abs(*source)
			if err != nil {
				return err
			}
			// Init git repo if directory isn't one yet
			if _, err := os.Stat(filepath.Join(abs, ".git")); os.IsNotExist(err) {
				if err := runGitPassthrough(abs, "init", "-b", *branch); err != nil {
					return err
				}
			}
			// Set or add remote
			if err := exec.Command("git", "-C", abs, "remote", "get-url", *remote).Run(); err == nil {
				if err := runGitPassthrough(abs, "remote", "set-url", *remote, cloneURL); err != nil {
					return err
				}
			} else {
				if err := runGitPassthrough(abs, "remote", "add", *remote, cloneURL); err != nil {
					return err
				}
			}
			fmt.Printf("✓ Wired git remote %q -> %s\n", *remote, cloneURL)
			if *push {
				if err := runGitPassthrough(abs, "push", "-u", *remote, "HEAD"); err != nil {
					return err
				}
				fmt.Printf("✓ Pushed to %s\n", webURL)
			}
		}
		return nil

	case "clone":
		if len(args) < 2 {
			return errors.New("usage: yo-git repo clone <owner/repo|name> [dir]")
		}
		owner, name, err := parseOwnerRepo(cfg, args[1])
		if err != nil {
			return err
		}
		cloneURL := fmt.Sprintf("%s/%s/%s.git", cfg.URL, owner, name)
		gitArgs := []string{"clone", cloneURL}
		if len(args) >= 3 {
			gitArgs = append(gitArgs, args[2])
		}
		return runGitPassthrough("", gitArgs...)

	case "import":
		fs := flag.NewFlagSet("repo import", flag.ContinueOnError)
		owner := fs.String("owner", cfg.Owner, "Local owner")
		name := fs.String("name", "", "Local repo name (auto-detected if blank)")
		token := fs.String("token", "", "GitHub PAT (optional for public repos)")
		mirror := fs.Bool("mirror", true, "Auto-mirror pushes back to GitHub")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		cloneURL := fs.Arg(0)
		if cloneURL == "" {
			return errors.New("usage: yo-git repo import <github-url> [--name ...] [--token ...]")
		}
		var created struct {
			Owner string `json:"owner"`
			Name  string `json:"name"`
		}
		if err := apiCall(cfg, http.MethodPost, "/api/repos/import", map[string]any{
			"owner":       *owner,
			"name":        *name,
			"clone_url":   cloneURL,
			"token":       *token,
			"mirror_auto": *mirror,
		}, &created); err != nil {
			return err
		}
		fmt.Printf("✓ Imported %s/%s -> %s/%s/%s\n", created.Owner, created.Name, cfg.URL, created.Owner, created.Name)
		return nil

	case "view":
		fs := flag.NewFlagSet("repo view", flag.ContinueOnError)
		web := fs.Bool("web", false, "Open repository in browser")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		owner, name, err := parseOwnerRepo(cfg, fs.Arg(0))
		if err != nil {
			return err
		}
		if *web {
			u := fmt.Sprintf("%s/%s/%s", cfg.URL, owner, name)
			openBrowser(u)
			fmt.Println("Opened", u)
			return nil
		}
		var info struct {
			Repo struct {
				Owner         string `json:"owner"`
				Name          string `json:"name"`
				Description   string `json:"description"`
				DefaultBranch string `json:"default_branch"`
				MirrorURL     string `json:"mirror_url"`
				MirrorStatus  string `json:"mirror_status"`
			} `json:"repo"`
			CloneURL   string   `json:"clone_url"`
			Branches   []string `json:"branches"`
			OpenIssues int      `json:"open_issues"`
			OpenPRs    int      `json:"open_prs"`
		}
		if err := apiCall(cfg, http.MethodGet, fmt.Sprintf("/api/repos/%s/%s", owner, name), nil, &info); err != nil {
			return err
		}
		fmt.Printf("%s/%s\n", info.Repo.Owner, info.Repo.Name)
		if info.Repo.Description != "" {
			fmt.Printf("  %s\n", info.Repo.Description)
		}
		fmt.Printf("  Clone:    %s\n", info.CloneURL)
		fmt.Printf("  Branches: %s\n", strings.Join(info.Branches, ", "))
		fmt.Printf("  Issues:   %d open   |   PRs: %d open\n", info.OpenIssues, info.OpenPRs)
		if info.Repo.MirrorURL != "" {
			fmt.Printf("  Mirror:   %s (%s)\n", info.Repo.MirrorURL, info.Repo.MirrorStatus)
		}
		return nil

	case "mirror":
		owner, name, err := parseOwnerRepo(cfg, firstArg(args[1:]))
		if err != nil {
			return err
		}
		if err := apiCall(cfg, http.MethodPost, fmt.Sprintf("/api/repos/%s/%s/mirror", owner, name), nil, nil); err != nil {
			return err
		}
		fmt.Printf("✓ Synced %s/%s to GitHub mirror\n", owner, name)
		return nil

	case "delete":
		fs := flag.NewFlagSet("repo delete", flag.ContinueOnError)
		yes := fs.Bool("yes", false, "Confirm deletion")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		if !*yes {
			return errors.New("pass --yes to confirm permanent deletion")
		}
		owner, name, err := parseOwnerRepo(cfg, fs.Arg(0))
		if err != nil {
			return err
		}
		if err := apiCall(cfg, http.MethodDelete, fmt.Sprintf("/api/repos/%s/%s", owner, name), nil, nil); err != nil {
			return err
		}
		fmt.Printf("✓ Deleted %s/%s\n", owner, name)
		return nil

	default:
		return fmt.Errorf("unknown repo subcommand: %s", args[0])
	}
}

func runPR(cfg Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: yo-git pr <list|create|merge>")
	}
	switch args[0] {
	case "list", "ls":
		fs := flag.NewFlagSet("pr list", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		var res struct {
			Pulls []struct {
				Number      int      `json:"number"`
				State       string   `json:"state"`
				Title       string   `json:"title"`
				HeadBranch  string   `json:"head_branch"`
				BaseBranch  string   `json:"base_branch"`
				ScopePaths  []string `json:"scope_paths"`
				ScopeReport *struct {
					HasDrift       bool     `json:"has_drift"`
					OutOfScope     []string `json:"out_of_scope"`
					TotalFiles     int      `json:"total_files"`
					InScopeLinePct int      `json:"in_scope_line_pct"`
				} `json:"scope_report"`
			} `json:"pulls"`
		}
		if err := apiCall(cfg, http.MethodGet, fmt.Sprintf("/api/repos/%s/%s/pulls", owner, name), nil, &res); err != nil {
			return err
		}
		for _, pr := range res.Pulls {
			scopeTag := ""
			if pr.ScopeReport != nil {
				if pr.ScopeReport.HasDrift {
					scopeTag = fmt.Sprintf("\t[⚠ drift: %d/%d outside, %d%% lines in scope]",
						len(pr.ScopeReport.OutOfScope), pr.ScopeReport.TotalFiles, pr.ScopeReport.InScopeLinePct)
				} else {
					scopeTag = fmt.Sprintf("\t[✓ in scope: %s]", strings.Join(pr.ScopePaths, ","))
				}
			} else if len(pr.ScopePaths) > 0 {
				scopeTag = fmt.Sprintf("\t[scope: %s]", strings.Join(pr.ScopePaths, ","))
			}
			fmt.Printf("#%d\t[%s]\t%s\t(%s -> %s)%s\n", pr.Number, pr.State, pr.Title, pr.HeadBranch, pr.BaseBranch, scopeTag)
		}
		if len(res.Pulls) == 0 {
			fmt.Println("No pull requests.")
		}
		return nil

	case "view":
		fs := flag.NewFlagSet("pr view", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		num := fs.Arg(0)
		if num == "" {
			return errors.New("usage: yo-git pr view <number> [--repo owner/repo]")
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		var detail struct {
			Pull struct {
				Number     int      `json:"number"`
				Title      string   `json:"title"`
				State      string   `json:"state"`
				Author     string   `json:"author"`
				HeadBranch string   `json:"head_branch"`
				BaseBranch string   `json:"base_branch"`
				ScopePaths []string `json:"scope_paths"`
			} `json:"pull"`
			ScopeReport *struct {
				HasDrift       bool     `json:"has_drift"`
				InScope        []string `json:"in_scope"`
				OutOfScope     []string `json:"out_of_scope"`
				TotalFiles     int      `json:"total_files"`
				InScopeLinePct int      `json:"in_scope_line_pct"`
			} `json:"scope_report"`
		}
		if err := apiCall(cfg, http.MethodGet, fmt.Sprintf("/api/repos/%s/%s/pulls/%s", owner, name, num), nil, &detail); err != nil {
			return err
		}
		p := detail.Pull
		fmt.Printf("#%d [%s] %s\n", p.Number, p.State, p.Title)
		fmt.Printf("  Branch: %s -> %s (by %s)\n", p.HeadBranch, p.BaseBranch, p.Author)
		if len(p.ScopePaths) > 0 {
			fmt.Printf("  Scope:  %s\n", strings.Join(p.ScopePaths, ", "))
		}
		if rep := detail.ScopeReport; rep != nil {
			if rep.HasDrift {
				fmt.Printf("  Status: ⚠ Soft scope warning — %d of %d files outside scope (%d%% of diff lines in scope)\n",
					len(rep.OutOfScope), rep.TotalFiles, rep.InScopeLinePct)
				for _, f := range rep.OutOfScope {
					fmt.Printf("    • [OUT OF SCOPE] %s\n", f)
				}
			} else {
				fmt.Printf("  Status: ✓ All %d changed files inside declared scope\n", rep.TotalFiles)
			}
		}
		return nil

	case "create":
		fs := flag.NewFlagSet("pr create", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		title := fs.String("title", "", "Pull request title")
		body := fs.String("body", "", "Pull request body")
		base := fs.String("base", "main", "Base branch")
		head := fs.String("head", "", "Head branch (defaults to current git branch)")
		scopeFlag := fs.String("scope", "", "Folder(s) where the bulk of the change should be (CSV; defaults to branch scope)")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		if *head == "" {
			*head = currentGitBranch()
		}
		if *title == "" || *head == "" {
			return errors.New("--title and head branch are required")
		}
		scopes := splitCSV(*scopeFlag)
		if len(scopes) == 0 {
			scopes = getLocalBranchScope(*head)
		}
		printSoftScopeWarning(scopes, *base)
		var pr struct {
			Number int `json:"number"`
		}
		if err := apiCall(cfg, http.MethodPost, fmt.Sprintf("/api/repos/%s/%s/pulls", owner, name), map[string]any{
			"title":       *title,
			"body":        *body,
			"base_branch": *base,
			"head_branch": *head,
			"scope_paths": scopes,
			"author":      cfg.Owner,
		}, &pr); err != nil {
			return err
		}
		fmt.Printf("✓ Opened PR #%d: %s/%s/%s/pulls/%d\n", pr.Number, cfg.URL, owner, name, pr.Number)
		return nil

	case "merge":
		fs := flag.NewFlagSet("pr merge", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		squash := fs.Bool("squash", false, "Squash commits into a single commit on base")
		rebase := fs.Bool("rebase", false, "Rebase / fast-forward merge onto base")
		delBranch := fs.Bool("delete-branch", false, "Delete head branch after merge")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		num := fs.Arg(0)
		if num == "" {
			return errors.New("usage: yo-git pr merge <number> [--squash|--rebase] [--delete-branch]")
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		strategy := "merge"
		if *squash {
			strategy = "squash"
		} else if *rebase {
			strategy = "rebase"
		}
		var res struct {
			MergeCommit   string `json:"merge_commit"`
			Strategy      string `json:"strategy"`
			BranchDeleted bool   `json:"branch_deleted"`
		}
		if err := apiCall(cfg, http.MethodPost, fmt.Sprintf("/api/repos/%s/%s/pulls/%s/merge", owner, name, num), map[string]any{
			"strategy":      strategy,
			"delete_branch": *delBranch,
		}, &res); err != nil {
			return err
		}
		extra := ""
		if res.BranchDeleted {
			extra = ", deleted head branch"
		}
		fmt.Printf("✓ Merged PR #%s (%s, commit %s%s)\n", num, res.Strategy, shortSHA(res.MergeCommit), extra)
		return nil

	default:
		return fmt.Errorf("unknown pr subcommand: %s", args[0])
	}
}

func runIssue(cfg Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: yo-git issue <list|create>")
	}
	switch args[0] {
	case "list", "ls":
		fs := flag.NewFlagSet("issue list", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		var res struct {
			Issues []struct {
				Number int    `json:"number"`
				State  string `json:"state"`
				Title  string `json:"title"`
			} `json:"issues"`
		}
		if err := apiCall(cfg, http.MethodGet, fmt.Sprintf("/api/repos/%s/%s/issues", owner, name), nil, &res); err != nil {
			return err
		}
		for _, it := range res.Issues {
			fmt.Printf("#%d\t[%s]\t%s\n", it.Number, it.State, it.Title)
		}
		if len(res.Issues) == 0 {
			fmt.Println("No issues.")
		}
		return nil

	case "create":
		fs := flag.NewFlagSet("issue create", flag.ContinueOnError)
		repoFlag := fs.String("repo", "", "owner/repo")
		title := fs.String("title", "", "Issue title")
		body := fs.String("body", "", "Issue description")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		if *title == "" {
			return errors.New("--title is required")
		}
		owner, name, err := parseOwnerRepo(cfg, *repoFlag)
		if err != nil {
			return err
		}
		var iss struct {
			Number int `json:"number"`
		}
		if err := apiCall(cfg, http.MethodPost, fmt.Sprintf("/api/repos/%s/%s/issues", owner, name), map[string]any{
			"title":  *title,
			"body":   *body,
			"author": cfg.Owner,
		}, &iss); err != nil {
			return err
		}
		fmt.Printf("✓ Created issue #%d: %s/%s/%s/issues/%d\n", iss.Number, cfg.URL, owner, name, iss.Number)
		return nil

	default:
		return fmt.Errorf("unknown issue subcommand: %s", args[0])
	}
}

func runAuth(cfg Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: yo-git auth <login|token>")
	}
	switch args[0] {
	case "login":
		fs := flag.NewFlagSet("auth login", flag.ContinueOnError)
		u := fs.String("url", cfg.URL, "yo-git server URL")
		owner := fs.String("owner", cfg.Owner, "Default owner")
		tok := fs.String("token", cfg.Token, "Personal access token")
		if err := fs.Parse(reorderFlags(fs, args[1:])); err != nil {
			return err
		}
		cfg.URL = strings.TrimRight(*u, "/")
		cfg.Owner = *owner
		cfg.Token = *tok
		if err := SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("✓ Saved auth config to %s\n", configPath())
		return nil

	case "token":
		if len(args) >= 2 && args[1] == "create" {
			fs := flag.NewFlagSet("auth token create", flag.ContinueOnError)
			isAgent := fs.Bool("agent", false, "Create a path-scoped agent IAM token")
			allow := fs.String("allow", "", "Comma-separated allowed path globs (e.g. experiments/**,evals/**)")
			deny := fs.String("deny", "", "Comma-separated denied path globs (e.g. infra/**,go.mod)")
			repos := fs.String("repos", "", "Comma-separated allowed repos (e.g. yoshih/my-app)")
			allowLand := fs.Bool("allow-land", false, "Allow agent token to directly land onto base branch")
			if err := fs.Parse(reorderFlags(fs, args[2:])); err != nil {
				return err
			}
			name := fs.Arg(0)
			if name == "" {
				name = "cli-token"
			}
			role := "human"
			canLand := true
			if *isAgent {
				role = "agent"
				canLand = *allowLand
			}
			var tok struct {
				Value string `json:"value"`
			}
			if err := apiCall(cfg, http.MethodPost, "/api/tokens", map[string]any{
				"name":          name,
				"owner":         cfg.Owner,
				"role":          role,
				"allowed_repos": splitCSV(*repos),
				"allow_paths":   splitCSV(*allow),
				"deny_paths":    splitCSV(*deny),
				"allow_land":    canLand,
			}, &tok); err != nil {
				return err
			}
			fmt.Println(tok.Value)
			return nil
		}
		return errors.New("usage: yo-git auth token create [name] [--agent --allow 'experiments/**' --deny 'infra/**']")

	default:
		return fmt.Errorf("unknown auth subcommand: %s", args[0])
	}
}

func runConfig(cfg Config, args []string) error {
	if len(args) == 0 || args[0] == "show" {
		fmt.Printf("url:   %s\nowner: %s\nfile:  %s\n", cfg.URL, cfg.Owner, configPath())
		return nil
	}
	if args[0] == "set-url" && len(args) >= 2 {
		cfg.URL = strings.TrimRight(args[1], "/")
		if err := SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("✓ Server URL set to %s\n", cfg.URL)
		return nil
	}
	return errors.New("usage: yo-git config <show|set-url <url>>")
}

func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

// reorderFlags lets users pass flags AFTER positional args (e.g. `yo-git repo create my-app --source . --push`),
// matching gh CLI ergonomics instead of Go's strict flag-first behavior.
func reorderFlags(fs *flag.FlagSet, args []string) []string {
	type boolFlag interface{ IsBoolFlag() bool }
	isBool := func(arg string) bool {
		name := strings.TrimLeft(arg, "-")
		f := fs.Lookup(name)
		if f == nil {
			return false
		}
		bf, ok := f.Value.(boolFlag)
		return ok && bf.IsBoolFlag()
	}
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && !isBool(a) && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return append(flags, pos...)
}
