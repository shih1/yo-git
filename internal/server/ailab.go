package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"yo-git/internal/gitops"
	"yo-git/internal/store"
)

type snapshotCache struct {
	dir     string
	mu      sync.Mutex
	hits    atomic.Int64
	misses  atomic.Int64
	servedB atomic.Int64
}

func newSnapshotCache(dataDir string) (*snapshotCache, error) {
	dir := filepath.Join(dataDir, "snapshot-cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &snapshotCache{dir: dir}, nil
}

func (c *snapshotCache) keyFor(repoKey, commitOID string, paths []string) string {
	norm := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(strings.TrimSpace(p))), "/")
		if p != "" && p != "." {
			norm = append(norm, p)
		}
	}
	sort.Strings(norm)
	h := sha256.New()
	h.Write([]byte(repoKey + "\x00" + commitOID + "\x00" + strings.Join(norm, "\x00")))
	return hex.EncodeToString(h.Sum(nil))
}

func (c *snapshotCache) get(key string) ([]byte, bool) {
	p := filepath.Join(c.dir, key+".tar.gz")
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	c.hits.Add(1)
	c.servedB.Add(int64(len(raw)))
	return raw, true
}

func (c *snapshotCache) put(key string, data []byte) {
	c.misses.Add(1)
	c.servedB.Add(int64(len(data)))
	c.mu.Lock()
	defer c.mu.Unlock()
	p := filepath.Join(c.dir, key+".tar.gz")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, p)
	}
}

func (c *snapshotCache) stats() map[string]any {
	hits := c.hits.Load()
	misses := c.misses.Load()
	total := hits + misses
	hitRate := 0.0
	if total > 0 {
		hitRate = float64(hits) / float64(total)
	}
	entries, _ := os.ReadDir(c.dir)
	cachedCount := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tar.gz") {
			cachedCount++
		}
	}
	return map[string]any{
		"hits":           hits,
		"misses":         misses,
		"hit_rate":       hitRate,
		"cached_entries": cachedCount,
		"bytes_served":   c.servedB.Load(),
	}
}

// extractToken pulls a token from Authorization: Bearer <tok> or Basic Auth password.
func extractToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if _, pass, ok := r.BasicAuth(); ok && pass != "" {
		return pass
	}
	if tok := strings.TrimSpace(r.Header.Get("X-Yo-Git-Token")); tok != "" {
		return tok
	}
	return ""
}

// authorizeWrite resolves the calling token (if any) and checks Agent IAM policy.
// If a token header is supplied, it must be valid and satisfy the policy.
// If no token is supplied, local open-mode is allowed when no tokens exist or for local UI calls without an agent token.
func (s *Server) authorizeWrite(r *http.Request, owner, repo string, paths []string, requireLand bool) (*store.Token, int, error) {
	rawTok := extractToken(r)
	if rawTok == "" {
		return nil, http.StatusOK, nil
	}
	tok, ok := s.store.LookupToken(rawTok)
	if !ok {
		return nil, http.StatusUnauthorized, fmt.Errorf("invalid access token")
	}
	if err := tok.CheckPolicy(store.RepoKey(owner, repo), paths, requireLand); err != nil {
		return tok, http.StatusForbidden, err
	}
	return tok, http.StatusOK, nil
}

// handleSnapshot serves GET /api/repos/{owner}/{name}/snapshot?ref=main&paths=src/,evals/
func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request, owner, name string, repo *store.Repo) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	rp := s.repoPath(owner, name)
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if ref == "" {
		ref = repo.DefaultBranch
	}
	commitOID, err := gitops.ResolveRef(r.Context(), rp, ref)
	if err != nil {
		writeErr(w, http.StatusNotFound, "could not resolve ref: "+err.Error())
		return
	}

	var paths []string
	if rawPaths := strings.TrimSpace(r.URL.Query().Get("paths")); rawPaths != "" {
		for _, p := range strings.Split(rawPaths, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				paths = append(paths, p)
			}
		}
	}

	key := s.snapshots.keyFor(store.RepoKey(owner, name), commitOID, paths)
	data, hit := s.snapshots.get(key)
	cacheHeader := "HIT"
	if !hit {
		cacheHeader = "MISS"
		data, err = gitops.BuildSnapshotTarGz(r.Context(), rp, commitOID, paths)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "snapshot build failed: "+err.Error())
			return
		}
		s.snapshots.put(key, data)
	}

	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.tar.gz"`, name, commitOID[:8]))
	w.Header().Set("X-Snapshot-Commit", commitOID)
	w.Header().Set("X-Snapshot-Cache", cacheHeader)
	w.Header().Set("X-Snapshot-Key", key[:12])
	w.Header().Set("ETag", `"`+key+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handleChangesets serves /api/repos/{owner}/{name}/changesets[...]
func (s *Server) handleChangesets(w http.ResponseWriter, r *http.Request, owner, name string, repo *store.Repo, rest []string) {
	rp := s.repoPath(owner, name)

	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			list := s.store.ListChangesets(owner, name)
			stateFilter := strings.TrimSpace(r.URL.Query().Get("state"))
			if stateFilter != "" && stateFilter != "all" {
				filtered := make([]*store.Changeset, 0, len(list))
				for _, cs := range list {
					if cs.State == stateFilter {
						filtered = append(filtered, cs)
					}
				}
				list = filtered
			}
			writeJSON(w, http.StatusOK, map[string]any{"changesets": list})

		case http.MethodPost:
			var req struct {
				Title      string              `json:"title"`
				Body       string              `json:"body"`
				Author     string              `json:"author"`
				BaseBranch string              `json:"base_branch"`
				Files      []gitops.FileChange `json:"files"`
				Checks     []store.CheckRun    `json:"checks"`
				AutoLand   bool                `json:"auto_land"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if strings.TrimSpace(req.Title) == "" {
				writeErr(w, http.StatusBadRequest, "title is required")
				return
			}
			if len(req.Files) == 0 {
				writeErr(w, http.StatusBadRequest, "at least one file change is required")
				return
			}
			if req.BaseBranch == "" {
				req.BaseBranch = repo.DefaultBranch
			}
			paths := make([]string, 0, len(req.Files))
			for _, f := range req.Files {
				paths = append(paths, f.Path)
			}

			tok, status, err := s.authorizeWrite(r, owner, name, paths, req.AutoLand)
			if err != nil {
				writeErr(w, status, err.Error())
				return
			}

			author := req.Author
			authorRole := "human"
			if tok != nil {
				authorRole = tok.Role
				if author == "" {
					author = tok.Name
				}
			}
			if author == "" {
				author = s.cfg.DefaultOwner
			}

			num, err := s.store.ReserveChangesetNumber(owner, name)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			refName := fmt.Sprintf("refs/changesets/cs-%d", num)
			commitMsg := req.Title
			if strings.TrimSpace(req.Body) != "" {
				commitMsg += "\n\n" + req.Body
			}

			headOID, baseOID, err := gitops.CommitTreeBatch(
				r.Context(), rp, "refs/heads/"+req.BaseBranch, refName,
				req.Files, commitMsg, author, author+"@yo-git.local",
			)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}

			now := time.Now().UTC()
			for i := range req.Checks {
				if req.Checks[i].UpdatedAt.IsZero() {
					req.Checks[i].UpdatedAt = now
				}
			}

			cs := &store.Changeset{
				Number:       num,
				RepoKey:      store.RepoKey(owner, name),
				Title:        req.Title,
				Body:         req.Body,
				Author:       author,
				AuthorRole:   authorRole,
				BaseBranch:   req.BaseBranch,
				BaseCommit:   baseOID,
				HeadCommit:   headOID,
				RefName:      refName,
				ChangedPaths: paths,
				State:        "open",
				Checks:       req.Checks,
			}

			if req.AutoLand {
				landMsg := fmt.Sprintf("Land changeset #%d: %s", num, req.Title)
				landedOID, err := gitops.LandChangeset(r.Context(), rp, req.BaseBranch, headOID, landMsg, author, author+"@yo-git.local")
				if err != nil {
					// Keep changeset open if auto-land conflicts so a human can inspect
					saved, _ := s.store.SaveChangeset(cs)
					writeJSON(w, http.StatusConflict, map[string]any{
						"ok":        false,
						"error":     err.Error(),
						"changeset": saved,
					})
					return
				}
				cs.State = "landed"
				cs.LandedCommit = landedOID
				cs.LandedBy = author
				cs.LandedAt = &now
				go s.onRepoPushed(owner, name)
			}

			saved, err := s.store.SaveChangeset(cs)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, saved)

		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	num, err := strconv.Atoi(rest[0])
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid changeset number")
		return
	}

	if len(rest) == 1 && r.Method == http.MethodGet {
		cs, err := s.store.GetChangeset(owner, name, num)
		if err != nil {
			writeErr(w, http.StatusNotFound, "changeset not found")
			return
		}
		files, rawDiff, mergeable, _ := gitops.DiffCommits(r.Context(), rp, "refs/heads/"+cs.BaseBranch, cs.HeadCommit)
		writeJSON(w, http.StatusOK, map[string]any{
			"changeset": cs,
			"files":     files,
			"raw_diff":  rawDiff,
			"mergeable": mergeable,
		})
		return
	}

	if len(rest) == 2 && rest[1] == "checks" && r.Method == http.MethodPost {
		var req store.CheckRun
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			writeErr(w, http.StatusBadRequest, "check name is required")
			return
		}
		if req.Status == "" {
			req.Status = "pass"
		}
		updated, err := s.store.UpsertChangesetCheck(owner, name, num, req)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
		return
	}

	if len(rest) == 2 && rest[1] == "land" && r.Method == http.MethodPost {
		cs, err := s.store.GetChangeset(owner, name, num)
		if err != nil {
			writeErr(w, http.StatusNotFound, "changeset not found")
			return
		}
		if cs.State != "open" {
			writeErr(w, http.StatusConflict, "changeset is not open (state: "+cs.State+")")
			return
		}
		tok, status, err := s.authorizeWrite(r, owner, name, cs.ChangedPaths, true)
		if err != nil {
			writeErr(w, status, err.Error())
			return
		}
		lander := s.cfg.DefaultOwner
		if tok != nil && tok.Name != "" {
			lander = tok.Name
		}
		msg := fmt.Sprintf("Land changeset #%d: %s", cs.Number, cs.Title)
		landedOID, err := gitops.LandChangeset(r.Context(), rp, cs.BaseBranch, cs.HeadCommit, msg, lander, lander+"@yo-git.local")
		if err != nil {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		now := time.Now().UTC()
		updated, _ := s.store.UpdateChangeset(owner, name, num, func(it *store.Changeset) {
			it.State = "landed"
			it.LandedCommit = landedOID
			it.LandedBy = lander
			it.LandedAt = &now
		})
		go s.onRepoPushed(owner, name)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"changeset":     updated,
			"landed_commit": landedOID,
		})
		return
	}

	if len(rest) == 2 && rest[1] == "close" && r.Method == http.MethodPost {
		updated, err := s.store.UpdateChangeset(owner, name, num, func(it *store.Changeset) {
			it.State = "closed"
		})
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
		return
	}

	writeErr(w, http.StatusNotFound, "unknown changeset subroute")
}

// handleBranches serves /api/repos/{owner}/{name}/branches and /api/repos/{owner}/{name}/branches/scope
func (s *Server) handleBranches(w http.ResponseWriter, r *http.Request, owner, name string, rest []string) {
	rp := s.repoPath(owner, name)
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			branches, _ := gitops.ListBranches(r.Context(), rp)
			writeJSON(w, http.StatusOK, map[string]any{
				"branches":      branches,
				"branch_scopes": s.store.ListBranchScopes(owner, name),
			})
		case http.MethodPost:
			var req struct {
				Name       string   `json:"name"`
				FromRef    string   `json:"from_ref"`
				ScopePaths []string `json:"scope_paths"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			req.Name = strings.TrimSpace(req.Name)
			if req.Name == "" {
				writeErr(w, http.StatusBadRequest, "branch name is required")
				return
			}
			oid, err := gitops.CreateBranch(r.Context(), rp, req.Name, strings.TrimSpace(req.FromRef))
			if err != nil {
				writeErr(w, http.StatusConflict, err.Error())
				return
			}
			var savedScopes []string
			if len(req.ScopePaths) > 0 {
				savedScopes, _ = s.store.SetBranchScope(owner, name, req.Name, req.ScopePaths)
			}
			go s.onRepoPushed(owner, name)
			writeJSON(w, http.StatusCreated, map[string]any{
				"ok":          true,
				"name":        req.Name,
				"commit":      oid,
				"scope_paths": savedScopes,
			})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	if len(rest) == 1 && rest[0] == "scope" {
		switch r.Method {
		case http.MethodGet:
			branch := strings.TrimSpace(r.URL.Query().Get("branch"))
			if branch != "" {
				writeJSON(w, http.StatusOK, map[string]any{
					"branch":      branch,
					"scope_paths": s.store.GetBranchScope(owner, name, branch),
				})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"branch_scopes": s.store.ListBranchScopes(owner, name),
			})
		case http.MethodPut, http.MethodPost:
			var req struct {
				Branch     string   `json:"branch"`
				ScopePaths []string `json:"scope_paths"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			req.Branch = strings.TrimSpace(req.Branch)
			if req.Branch == "" {
				writeErr(w, http.StatusBadRequest, "branch is required")
				return
			}
			saved, err := s.store.SetBranchScope(owner, name, req.Branch, req.ScopePaths)
			if err != nil {
				writeErr(w, http.StatusNotFound, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":          true,
				"branch":      req.Branch,
				"scope_paths": saved,
			})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	writeErr(w, http.StatusNotFound, "unknown branches subroute")
}
