package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"yo-git/internal/gitops"
	"yo-git/internal/store"
	"yo-git/internal/web"
)

var validNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$`)

type Config struct {
	DataDir      string
	PublicURL    string
	DefaultOwner string
}

type Server struct {
	cfg       Config
	store     *store.Store
	reposDir  string
	snapshots *snapshotCache
	staticFS  fs.FS
	startedAt time.Time
}

func New(cfg Config) (*Server, error) {
	if cfg.DefaultOwner == "" {
		cfg.DefaultOwner = "yoshih"
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = "http://localhost:3000"
	}
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")

	st, err := store.New(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	reposDir := filepath.Join(cfg.DataDir, "repos")
	if err := os.MkdirAll(reposDir, 0o755); err != nil {
		return nil, err
	}
	sc, err := newSnapshotCache(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:       cfg,
		store:     st,
		reposDir:  reposDir,
		snapshots: sc,
		staticFS:  web.StaticFS(),
		startedAt: time.Now().UTC(),
	}, nil
}

func (s *Server) repoPath(owner, name string) string {
	return filepath.Join(s.reposDir, strings.ToLower(owner), strings.ToLower(name)+".git")
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path

		// 1. Git Smart HTTP endpoints: /{owner}/{repo}[.git]/(info/refs|git-upload-pack|git-receive-pack)
		if owner, repo, gitAction, ok := parseGitHTTPPath(p); ok {
			s.handleGitHTTP(w, r, owner, repo, gitAction)
			return
		}

		// 2. REST API
		if strings.HasPrefix(p, "/api/") {
			s.handleAPI(w, r)
			return
		}

		// 3. Static assets
		if strings.HasPrefix(p, "/static/") {
			rel := strings.TrimPrefix(p, "/static/")
			if f, err := s.staticFS.Open(rel); err == nil {
				_ = f.Close()
				http.StripPrefix("/static/", http.FileServer(http.FS(s.staticFS))).ServeHTTP(w, r)
				return
			}
		}

		// 4. SPA fallback -> index.html
		idx, err := fs.ReadFile(s.staticFS, "index.html")
		if err != nil {
			http.Error(w, "missing index.html", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(idx)
	})
}

func parseGitHTTPPath(p string) (owner, repo, action string, ok bool) {
	trimmed := strings.TrimPrefix(p, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 4 && parts[2] == "info" && parts[3] == "refs" {
		return parts[0], strings.TrimSuffix(parts[1], ".git"), "info/refs", true
	}
	if len(parts) == 3 && (parts[2] == "git-upload-pack" || parts[2] == "git-receive-pack") {
		return parts[0], strings.TrimSuffix(parts[1], ".git"), parts[2], true
	}
	return "", "", "", false
}

func (s *Server) handleGitHTTP(w http.ResponseWriter, r *http.Request, owner, repo, action string) {
	if _, err := s.store.GetRepo(owner, repo); err != nil {
		http.NotFound(w, r)
		return
	}
	isWrite := action == "git-receive-pack" || (action == "info/refs" && r.URL.Query().Get("service") == "git-receive-pack")
	if isWrite {
		_, pass, hasAuth := r.BasicAuth()
		if !s.store.ValidateToken(pass) {
			if !hasAuth {
				w.Header().Set("WWW-Authenticate", `Basic realm="yo-git"`)
			}
			http.Error(w, "authentication required (use a yo-git personal access token as password)", http.StatusUnauthorized)
			return
		}
	}

	rp := s.repoPath(owner, repo)
	switch action {
	case "info/refs":
		gitops.ServeInfoRefs(w, r, rp)
	case "git-upload-pack":
		gitops.ServeServiceRPC(w, r, rp, "git-upload-pack", nil)
	case "git-receive-pack":
		gitops.ServeServiceRPC(w, r, rp, "git-receive-pack", func() {
			s.onRepoPushed(owner, repo)
		})
	}
}

func (s *Server) onRepoPushed(owner, repo string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	def := gitops.DetectDefaultBranch(ctx, s.repoPath(owner, repo))
	r, err := s.store.UpdateRepo(owner, repo, func(rp *store.Repo) {
		if def != "" {
			rp.DefaultBranch = def
		}
	})
	if err != nil {
		return
	}
	s.store.RecordActivity("push", store.RepoKey(owner, repo), s.cfg.DefaultOwner, "pushed to "+owner+"/"+repo, "/"+owner+"/"+repo)
	if r.MirrorAuto && r.MirrorURL != "" {
		s.syncMirror(ctx, owner, repo)
	}
}

func (s *Server) syncMirror(ctx context.Context, owner, repo string) error {
	r, err := s.store.GetRepo(owner, repo)
	if err != nil {
		return err
	}
	if r.MirrorURL == "" {
		return errors.New("no mirror URL configured")
	}
	err = gitops.PushMirror(ctx, s.repoPath(owner, repo), r.MirrorURL, r.MirrorToken)
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = s.store.UpdateRepo(owner, repo, func(rp *store.Repo) {
		rp.MirrorLastAt = now
		if err != nil {
			rp.MirrorStatus = "error"
			rp.MirrorError = err.Error()
		} else {
			rp.MirrorStatus = "synced"
			rp.MirrorError = ""
		}
	})
	if err != nil {
		log.Printf("[mirror] %s/%s failed: %v", owner, repo, err)
	} else {
		log.Printf("[mirror] %s/%s synced to %s", owner, repo, r.MirrorURL)
	}
	return err
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(dst)
}

func isRemoteRequest(r *http.Request) bool {
	if r.Header.Get("CF-Connecting-IP") != "" || r.Header.Get("X-Forwarded-For") != "" {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && !ip.IsLoopback()
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/api")

	// Enforce token auth on all mutating API requests coming from outside localhost (e.g. Cloudflare Tunnel)
	// once at least one token has been created.
	isMutation := r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete
	if isMutation && s.store.HasTokens() && isRemoteRequest(r) {
		rawTok := extractToken(r)
		if _, ok := s.store.LookupToken(rawTok); !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="yo-git"`)
			writeErr(w, http.StatusUnauthorized, "authentication required for remote writes (pass Authorization: Bearer <token>)")
			return
		}
	}

	switch {
	case p == "/health" && r.Method == http.MethodGet:
		authMode := "open"
		if s.store.HasTokens() {
			authMode = "protected"
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"status":     "healthy",
			"version":    "0.2.0-ailab",
			"auth_mode":  authMode,
			"repos":      len(s.store.ListRepos()),
			"uptime_sec": int64(time.Since(s.startedAt).Seconds()),
		})
		return

	case p == "/meta" && r.Method == http.MethodGet:
		authMode := "open"
		if s.store.HasTokens() {
			authMode = "protected"
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"public_url":     s.cfg.PublicURL,
			"default_owner":  s.cfg.DefaultOwner,
			"version":        "0.2.0-ailab",
			"auth_mode":      authMode,
			"snapshot_stats": s.snapshots.stats(),
		})
		return

	case p == "/snapshot-stats" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.snapshots.stats())
		return

	case p == "/search" && r.Method == http.MethodGet:
		s.handleSearch(w, r)
		return

	case p == "/activity" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"activity": s.store.ListActivity(30)})
		return

	case p == "/tokens" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"tokens": s.store.ListTokens()})
		return

	case p == "/tokens" && r.Method == http.MethodPost:
		var req struct {
			Name         string   `json:"name"`
			Owner        string   `json:"owner"`
			Role         string   `json:"role"`
			AllowedRepos []string `json:"allowed_repos"`
			AllowPaths   []string `json:"allow_paths"`
			DenyPaths    []string `json:"deny_paths"`
			AllowLand    *bool    `json:"allow_land"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Name == "" {
			req.Name = "cli-token"
		}
		if req.Owner == "" {
			req.Owner = s.cfg.DefaultOwner
		}
		role := strings.ToLower(strings.TrimSpace(req.Role))
		if role != "agent" {
			role = "human"
		}
		allowLand := role == "human"
		if req.AllowLand != nil {
			allowLand = *req.AllowLand
		}
		tok, err := s.store.CreateScopedToken(store.TokenSpec{
			Name:         req.Name,
			Owner:        req.Owner,
			Role:         role,
			AllowedRepos: req.AllowedRepos,
			AllowPaths:   req.AllowPaths,
			DenyPaths:    req.DenyPaths,
			AllowLand:    allowLand,
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, tok)
		return

	case p == "/repos" && r.Method == http.MethodGet:
		repos := s.store.ListRepos()
		type repoItem struct {
			*store.Repo
			OpenIssues     int `json:"open_issues"`
			OpenPRs        int `json:"open_prs"`
			OpenChangesets int `json:"open_changesets"`
		}
		out := make([]repoItem, 0, len(repos))
		for _, rp := range repos {
			oi, op, oc := 0, 0, 0
			for _, iss := range s.store.ListIssues(rp.Owner, rp.Name) {
				if iss.State == "open" {
					oi++
				}
			}
			for _, pr := range s.store.ListPRs(rp.Owner, rp.Name) {
				if pr.State == "open" {
					op++
				}
			}
			for _, cs := range s.store.ListChangesets(rp.Owner, rp.Name) {
				if cs.State == "open" {
					oc++
				}
			}
			out = append(out, repoItem{Repo: rp, OpenIssues: oi, OpenPRs: op, OpenChangesets: oc})
		}
		writeJSON(w, http.StatusOK, map[string]any{"repos": out})
		return

	case p == "/repos" && r.Method == http.MethodPost:
		s.handleCreateRepo(w, r)
		return

	case p == "/repos/import" && r.Method == http.MethodPost:
		s.handleImportRepo(w, r)
		return
	}

	if strings.HasPrefix(p, "/repos/") {
		s.handleRepoSubroutes(w, r, strings.TrimPrefix(p, "/repos/"))
		return
	}

	writeErr(w, http.StatusNotFound, "api route not found")
}

func (s *Server) handleCreateRepo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Owner         string `json:"owner"`
		Name          string `json:"name"`
		Description   string `json:"description"`
		DefaultBranch string `json:"default_branch"`
		Private       bool   `json:"private"`
		InitReadme    bool   `json:"init_readme"`
		MirrorURL     string `json:"mirror_url"`
		MirrorToken   string `json:"mirror_token"`
		MirrorAuto    bool   `json:"mirror_auto"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Owner == "" {
		req.Owner = s.cfg.DefaultOwner
	}
	if req.DefaultBranch == "" {
		req.DefaultBranch = "main"
	}
	if !validNameRe.MatchString(req.Owner) || !validNameRe.MatchString(req.Name) {
		writeErr(w, http.StatusBadRequest, "invalid owner or repository name")
		return
	}
	rp := s.repoPath(req.Owner, req.Name)
	if err := gitops.InitBare(r.Context(), rp, req.DefaultBranch, req.InitReadme, req.Name, req.Description, req.Owner); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	created, err := s.store.CreateRepo(&store.Repo{
		Owner:         req.Owner,
		Name:          req.Name,
		Description:   req.Description,
		DefaultBranch: req.DefaultBranch,
		Private:       req.Private,
		MirrorURL:     strings.TrimSpace(req.MirrorURL),
		MirrorToken:   strings.TrimSpace(req.MirrorToken),
		MirrorAuto:    req.MirrorAuto,
	})
	if err != nil {
		_ = os.RemoveAll(rp)
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrExists) {
			status = http.StatusConflict
		}
		writeErr(w, status, err.Error())
		return
	}
	s.store.RecordActivity("repo_created", store.RepoKey(created.Owner, created.Name), created.Owner, "created repository "+created.Owner+"/"+created.Name, "/"+created.Owner+"/"+created.Name)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleImportRepo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Owner       string `json:"owner"`
		Name        string `json:"name"`
		CloneURL    string `json:"clone_url"`
		Token       string `json:"token"`
		Description string `json:"description"`
		MirrorAuto  bool   `json:"mirror_auto"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.CloneURL = strings.TrimSpace(req.CloneURL)
	if req.CloneURL == "" {
		writeErr(w, http.StatusBadRequest, "clone_url is required")
		return
	}
	if req.Owner == "" {
		req.Owner = s.cfg.DefaultOwner
	}
	if req.Name == "" {
		base := strings.TrimSuffix(filepath.Base(req.CloneURL), ".git")
		req.Name = base
	}
	if !validNameRe.MatchString(req.Owner) || !validNameRe.MatchString(req.Name) {
		writeErr(w, http.StatusBadRequest, "invalid owner or repository name")
		return
	}
	rp := s.repoPath(req.Owner, req.Name)
	defBranch, err := gitops.ImportFromRemote(r.Context(), rp, req.CloneURL, strings.TrimSpace(req.Token))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	created, err := s.store.CreateRepo(&store.Repo{
		Owner:         req.Owner,
		Name:          req.Name,
		Description:   req.Description,
		DefaultBranch: defBranch,
		MirrorURL:     req.CloneURL,
		MirrorToken:   strings.TrimSpace(req.Token),
		MirrorAuto:    req.MirrorAuto,
		MirrorStatus:  "imported",
		MirrorLastAt:  time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		_ = os.RemoveAll(rp)
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleRepoSubroutes(w http.ResponseWriter, r *http.Request, tail string) {
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	if len(parts) < 2 {
		writeErr(w, http.StatusNotFound, "invalid repo path")
		return
	}
	owner, name := parts[0], parts[1]
	rest := parts[2:]

	repo, err := s.store.GetRepo(owner, name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "repository not found")
		return
	}
	rp := s.repoPath(owner, name)

	// /api/repos/{owner}/{name}
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			branches, _ := gitops.ListBranches(r.Context(), rp)
			tags, _ := gitops.ListTags(r.Context(), rp)
			issues := s.store.ListIssues(owner, name)
			prs := s.store.ListPRs(owner, name)
			changesets := s.store.ListChangesets(owner, name)
			openIssues, openPRs, openChangesets := 0, 0, 0
			for _, it := range issues {
				if it.State == "open" {
					openIssues++
				}
			}
			for _, pr := range prs {
				if pr.State == "open" {
					openPRs++
				}
			}
			for _, cs := range changesets {
				if cs.State == "open" {
					openChangesets++
				}
			}
			sanitized := *repo
			hasMirrorToken := sanitized.MirrorToken != ""
			sanitized.MirrorToken = ""
			writeJSON(w, http.StatusOK, map[string]any{
				"repo":             sanitized,
				"has_mirror_token": hasMirrorToken,
				"clone_url":        s.cfg.PublicURL + "/" + owner + "/" + name + ".git",
				"branches":         branches,
				"branch_scopes":    s.store.ListBranchScopes(owner, name),
				"tags":             tags,
				"releases":         s.store.ListReleases(owner, name),
				"empty":            len(branches) == 0,
				"open_issues":      openIssues,
				"open_prs":         openPRs,
				"open_changesets":  openChangesets,
				"snapshot_stats":   s.snapshots.stats(),
			})
		case http.MethodPatch:
			var req struct {
				Description   *string `json:"description"`
				DefaultBranch *string `json:"default_branch"`
				Private       *bool   `json:"private"`
				MirrorURL     *string `json:"mirror_url"`
				MirrorToken   *string `json:"mirror_token"`
				MirrorAuto    *bool   `json:"mirror_auto"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			updated, err := s.store.UpdateRepo(owner, name, func(item *store.Repo) {
				if req.Description != nil {
					item.Description = *req.Description
				}
				if req.DefaultBranch != nil && *req.DefaultBranch != "" {
					item.DefaultBranch = *req.DefaultBranch
				}
				if req.Private != nil {
					item.Private = *req.Private
				}
				if req.MirrorURL != nil {
					item.MirrorURL = strings.TrimSpace(*req.MirrorURL)
				}
				if req.MirrorToken != nil && strings.TrimSpace(*req.MirrorToken) != "" {
					item.MirrorToken = strings.TrimSpace(*req.MirrorToken)
				}
				if req.MirrorAuto != nil {
					item.MirrorAuto = *req.MirrorAuto
				}
			})
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)
		case http.MethodDelete:
			if err := s.store.DeleteRepo(owner, name); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			_ = os.RemoveAll(rp)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	switch rest[0] {
	case "mirror":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if err := s.syncMirror(r.Context(), owner, name); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		updated, _ := s.store.GetRepo(owner, name)
		if updated != nil {
			updated.MirrorToken = ""
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "repo": updated})

	case "tree":
		ref := r.URL.Query().Get("ref")
		if ref == "" {
			ref = repo.DefaultBranch
		}
		dirPath := r.URL.Query().Get("path")
		if gitops.IsEmpty(r.Context(), rp) {
			writeJSON(w, http.StatusOK, map[string]any{"ref": ref, "path": dirPath, "entries": []any{}, "empty": true})
			return
		}
		entries, err := gitops.ListTree(r.Context(), rp, ref, dirPath)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		var readmeName, readmeContent string
		for _, e := range entries {
			if e.Type == "blob" && strings.EqualFold(e.Name, "readme.md") {
				if raw, err := gitops.ReadBlob(r.Context(), rp, ref, e.Path); err == nil {
					readmeName = e.Name
					readmeContent = string(raw)
				}
				break
			}
		}
		latest, _ := gitops.ListCommits(r.Context(), rp, ref, 1)
		var lastCommit *gitops.Commit
		if len(latest) > 0 {
			lastCommit = &latest[0]
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ref":            ref,
			"path":           dirPath,
			"entries":        entries,
			"readme_name":    readmeName,
			"readme_content": readmeContent,
			"last_commit":    lastCommit,
		})

	case "blob":
		if r.Method == http.MethodGet {
			ref := r.URL.Query().Get("ref")
			if ref == "" {
				ref = repo.DefaultBranch
			}
			filePath := r.URL.Query().Get("path")
			raw, err := gitops.ReadBlob(r.Context(), rp, ref, filePath)
			if err != nil {
				writeErr(w, http.StatusNotFound, err.Error())
				return
			}
			isBinary := !utf8.Valid(raw) || strings.ContainsRune(string(raw), 0)
			content := ""
			if !isBinary {
				content = string(raw)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ref":       ref,
				"path":      filePath,
				"size":      len(raw),
				"is_binary": isBinary,
				"content":   content,
			})
			return
		}
		if r.Method == http.MethodPut {
			var req struct {
				Branch  string `json:"branch"`
				Path    string `json:"path"`
				Content string `json:"content"`
				Message string `json:"message"`
				Author  string `json:"author"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if req.Branch == "" {
				req.Branch = repo.DefaultBranch
			}
			if req.Message == "" {
				req.Message = "Update " + req.Path
			}
			if req.Author == "" {
				req.Author = s.cfg.DefaultOwner
			}
			if _, status, err := s.authorizeWrite(r, owner, name, []string{req.Path}, true); err != nil {
				writeErr(w, status, err.Error())
				return
			}
			if err := gitops.CommitFile(r.Context(), rp, req.Branch, req.Path, []byte(req.Content), req.Message, req.Author, req.Author+"@yo-git.local"); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			go s.onRepoPushed(owner, name)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")

	case "commits":
		if len(rest) == 1 {
			ref := r.URL.Query().Get("ref")
			if ref == "" {
				ref = repo.DefaultBranch
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			commits, err := gitops.ListCommits(r.Context(), rp, ref, limit)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]any{"commits": []any{}})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ref": ref, "commits": commits})
			return
		}
		sha := rest[1]
		c, files, rawDiff, err := gitops.ShowCommit(r.Context(), rp, sha)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"commit": c, "files": files, "raw_diff": rawDiff})

	case "compare":
		base := r.URL.Query().Get("base")
		head := r.URL.Query().Get("head")
		if base == "" {
			base = repo.DefaultBranch
		}
		if head == "" {
			writeErr(w, http.StatusBadRequest, "head branch is required")
			return
		}
		cmp, err := gitops.CompareBranches(r.Context(), rp, base, head)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, cmp)

	case "issues":
		s.handleIssues(w, r, owner, name, rest[1:])

	case "pulls":
		s.handlePulls(w, r, owner, name, repo, rest[1:])

	case "snapshot":
		s.handleSnapshot(w, r, owner, name, repo)

	case "changesets":
		s.handleChangesets(w, r, owner, name, repo, rest[1:])

	case "branches":
		s.handleBranches(w, r, owner, name, rest[1:])

	case "releases":
		s.handleReleases(w, r, owner, name, repo)

	case "archive":
		s.handleArchive(w, r, owner, name, rest[1:])

	case "ci":
		s.handleCI(w, r, owner, name, repo, rest[1:])

	default:
		writeErr(w, http.StatusNotFound, "unknown repo subroute")
	}
}

func (s *Server) handleIssues(w http.ResponseWriter, r *http.Request, owner, name string, rest []string) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"issues": s.store.ListIssues(owner, name)})
		case http.MethodPost:
			var req struct {
				Title  string   `json:"title"`
				Body   string   `json:"body"`
				Author string   `json:"author"`
				Labels []string `json:"labels"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if strings.TrimSpace(req.Title) == "" {
				writeErr(w, http.StatusBadRequest, "title is required")
				return
			}
			if req.Author == "" {
				req.Author = s.cfg.DefaultOwner
			}
			iss, err := s.store.CreateIssue(owner, name, req.Title, req.Body, req.Author, req.Labels)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, iss)
		}
		return
	}
	num, err := strconv.Atoi(rest[0])
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid issue number")
		return
	}
	if len(rest) == 1 {
		switch r.Method {
		case http.MethodGet:
			iss, err := s.store.GetIssue(owner, name, num)
			if err != nil {
				writeErr(w, http.StatusNotFound, "issue not found")
				return
			}
			writeJSON(w, http.StatusOK, iss)
		case http.MethodPatch:
			var req struct {
				State  *string  `json:"state"`
				Title  *string  `json:"title"`
				Body   *string  `json:"body"`
				Labels []string `json:"labels"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			iss, err := s.store.UpdateIssue(owner, name, num, func(it *store.Issue) {
				if req.State != nil {
					it.State = *req.State
				}
				if req.Title != nil {
					it.Title = *req.Title
				}
				if req.Body != nil {
					it.Body = *req.Body
				}
				if req.Labels != nil {
					it.Labels = req.Labels
				}
			})
			if err != nil {
				writeErr(w, http.StatusNotFound, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, iss)
		}
		return
	}
	if len(rest) == 2 && rest[1] == "comments" && r.Method == http.MethodPost {
		var req struct {
			Author string `json:"author"`
			Body   string `json:"body"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Author == "" {
			req.Author = s.cfg.DefaultOwner
		}
		iss, err := s.store.AddIssueComment(owner, name, num, req.Author, req.Body)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, iss)
	}
}

func evalPRScope(ctx context.Context, rp string, pr *store.PullRequest, cmp *gitops.CompareResult) *store.ScopeReport {
	if len(pr.ScopePaths) == 0 {
		return nil
	}
	if cmp == nil {
		var err error
		cmp, err = gitops.CompareBranches(ctx, rp, pr.BaseBranch, pr.HeadBranch)
		if err != nil || cmp == nil {
			return nil
		}
	}
	stats := make([]store.ScopedFileStat, 0, len(cmp.Files))
	for _, f := range cmp.Files {
		stats = append(stats, store.ScopedFileStat{
			Path:      f.Path,
			Additions: f.Additions,
			Deletions: f.Deletions,
		})
	}
	return store.EvaluateScopeWithChurn(pr.ScopePaths, stats)
}

func (s *Server) handlePulls(w http.ResponseWriter, r *http.Request, owner, name string, repo *store.Repo, rest []string) {
	rp := s.repoPath(owner, name)
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			prs := s.store.ListPRs(owner, name)
			type prListItem struct {
				*store.PullRequest
				ScopeReport *store.ScopeReport `json:"scope_report,omitempty"`
			}
			out := make([]prListItem, 0, len(prs))
			for _, pr := range prs {
				var rep *store.ScopeReport
				if pr.State == "open" && len(pr.ScopePaths) > 0 {
					rep = evalPRScope(r.Context(), rp, pr, nil)
				}
				out = append(out, prListItem{PullRequest: pr, ScopeReport: rep})
			}
			writeJSON(w, http.StatusOK, map[string]any{"pulls": out})
		case http.MethodPost:
			var req struct {
				Title      string   `json:"title"`
				Body       string   `json:"body"`
				Author     string   `json:"author"`
				HeadBranch string   `json:"head_branch"`
				BaseBranch string   `json:"base_branch"`
				Labels     []string `json:"labels"`
				ScopePaths []string `json:"scope_paths"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if strings.TrimSpace(req.Title) == "" || req.HeadBranch == "" {
				writeErr(w, http.StatusBadRequest, "title and head_branch are required")
				return
			}
			if req.BaseBranch == "" {
				req.BaseBranch = repo.DefaultBranch
			}
			if req.Author == "" {
				req.Author = s.cfg.DefaultOwner
			}
			pr, err := s.store.CreatePR(owner, name, req.Title, req.Body, req.Author, req.HeadBranch, req.BaseBranch, req.Labels, req.ScopePaths)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			s.store.RecordActivity("pr_opened", store.RepoKey(owner, name), req.Author, "opened PR #"+strconv.Itoa(pr.Number)+": "+pr.Title, "/"+owner+"/"+name+"/pulls/"+strconv.Itoa(pr.Number))
			writeJSON(w, http.StatusCreated, pr)
		}
		return
	}
	num, err := strconv.Atoi(rest[0])
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid pull request number")
		return
	}
	if len(rest) == 1 {
		switch r.Method {
		case http.MethodGet:
			pr, err := s.store.GetPR(owner, name, num)
			if err != nil {
				writeErr(w, http.StatusNotFound, "pull request not found")
				return
			}
			cmp, _ := gitops.CompareBranches(r.Context(), rp, pr.BaseBranch, pr.HeadBranch)
			scopeReport := evalPRScope(r.Context(), rp, pr, cmp)
			writeJSON(w, http.StatusOK, map[string]any{
				"pull":         pr,
				"compare":      cmp,
				"scope_report": scopeReport,
				"ci_runs":      s.store.ListCIRuns(owner, name, pr.HeadBranch),
			})
		case http.MethodPatch:
			var req struct {
				State      *string  `json:"state"`
				Title      *string  `json:"title"`
				Body       *string  `json:"body"`
				ScopePaths []string `json:"scope_paths"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			pr, err := s.store.UpdatePR(owner, name, num, func(it *store.PullRequest) {
				if req.State != nil {
					it.State = *req.State
				}
				if req.Title != nil {
					it.Title = *req.Title
				}
				if req.Body != nil {
					it.Body = *req.Body
				}
				if req.ScopePaths != nil {
					it.ScopePaths = req.ScopePaths
				}
			})
			if err != nil {
				writeErr(w, http.StatusNotFound, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, pr)
		}
		return
	}
	if len(rest) == 2 && rest[1] == "comments" && r.Method == http.MethodPost {
		var req struct {
			Author string `json:"author"`
			Body   string `json:"body"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Author == "" {
			req.Author = s.cfg.DefaultOwner
		}
		pr, err := s.store.AddPRComment(owner, name, num, req.Author, req.Body)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, pr)
		return
	}
	if len(rest) == 2 && rest[1] == "reviews" && r.Method == http.MethodPost {
		var req struct {
			Author string `json:"author"`
			State  string `json:"state"` // approved | changes_requested | commented
			Body   string `json:"body"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Author == "" {
			req.Author = s.cfg.DefaultOwner
		}
		pr, err := s.store.AddPRReview(owner, name, num, req.Author, req.State, req.Body)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		s.store.RecordActivity("pr_review", store.RepoKey(owner, name), req.Author, "reviewed PR #"+strconv.Itoa(num)+" ("+req.State+")", "/"+owner+"/"+name+"/pulls/"+strconv.Itoa(num))
		writeJSON(w, http.StatusCreated, pr)
		return
	}
	if len(rest) == 2 && rest[1] == "inline-comments" && r.Method == http.MethodPost {
		var req struct {
			Author string `json:"author"`
			Path   string `json:"path"`
			Line   int    `json:"line"`
			Body   string `json:"body"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(req.Path) == "" || strings.TrimSpace(req.Body) == "" {
			writeErr(w, http.StatusBadRequest, "path and body are required")
			return
		}
		if req.Author == "" {
			req.Author = s.cfg.DefaultOwner
		}
		pr, err := s.store.AddPRInlineComment(owner, name, num, req.Author, req.Path, req.Line, req.Body)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, pr)
		return
	}
	if len(rest) == 3 && rest[1] == "inline-comments" && r.Method == http.MethodPatch {
		var req struct {
			Resolved bool `json:"resolved"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		pr, err := s.store.SetPRInlineCommentResolved(owner, name, num, rest[2], req.Resolved)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, pr)
		return
	}
	if len(rest) == 2 && rest[1] == "merge" && r.Method == http.MethodPost {
		pr, err := s.store.GetPR(owner, name, num)
		if err != nil {
			writeErr(w, http.StatusNotFound, "pull request not found")
			return
		}
		if pr.State != "open" {
			writeErr(w, http.StatusConflict, "pull request is not open")
			return
		}
		if _, status, err := s.authorizeWrite(r, owner, name, nil, true); err != nil {
			writeErr(w, status, err.Error())
			return
		}
		var req struct {
			Strategy     string `json:"strategy"` // "merge" | "squash" | "rebase"
			DeleteBranch bool   `json:"delete_branch"`
		}
		_ = decodeJSON(r, &req)
		if req.Strategy != "squash" && req.Strategy != "rebase" {
			req.Strategy = "merge"
		}
		msg := "Merge pull request #" + strconv.Itoa(pr.Number) + " from " + pr.HeadBranch + "\n\n" + pr.Title
		if req.Strategy == "squash" {
			msg = pr.Title + " (#" + strconv.Itoa(pr.Number) + ")\n\n" + pr.Body
		}
		sha, err := gitops.MergeBranchesWithStrategy(r.Context(), rp, pr.BaseBranch, pr.HeadBranch, req.Strategy, msg, s.cfg.DefaultOwner, s.cfg.DefaultOwner+"@yo-git.local")
		if err != nil {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		branchDeleted := false
		if req.DeleteBranch && pr.HeadBranch != repo.DefaultBranch && pr.HeadBranch != pr.BaseBranch {
			if err := gitops.DeleteBranch(r.Context(), rp, pr.HeadBranch); err == nil {
				branchDeleted = true
			}
		}
		now := time.Now().UTC()
		updated, _ := s.store.UpdatePR(owner, name, num, func(it *store.PullRequest) {
			it.State = "merged"
			it.MergeStrategy = req.Strategy
			it.MergeCommit = sha
			it.MergedBy = s.cfg.DefaultOwner
			it.MergedAt = &now
		})
		s.store.RecordActivity("pr_merged", store.RepoKey(owner, name), s.cfg.DefaultOwner, "merged PR #"+strconv.Itoa(pr.Number)+" ("+req.Strategy+"): "+pr.Title, "/"+owner+"/"+name+"/pulls/"+strconv.Itoa(pr.Number))
		go s.onRepoPushed(owner, name)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"pull":           updated,
			"merge_commit":   sha,
			"strategy":       req.Strategy,
			"branch_deleted": branchDeleted,
		})
	}
}
