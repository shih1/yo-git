package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"yo-git/internal/gitops"
	"yo-git/internal/store"
)

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"query": "", "results": []any{}})
		return
	}
	repoFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("repo")))
	repos := s.store.ListRepos()
	all := make([]gitops.SearchMatch, 0)
	for _, rp := range repos {
		key := store.RepoKey(rp.Owner, rp.Name)
		if repoFilter != "" && key != repoFilter && strings.ToLower(rp.Name) != repoFilter {
			continue
		}
		matches := gitops.SearchRepo(r.Context(), s.repoPath(rp.Owner, rp.Name), rp.Owner, rp.Name, rp.DefaultBranch, q, 25)
		all = append(all, matches...)
		if len(all) >= 60 {
			all = all[:60]
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": q, "results": all})
}

func (s *Server) handleReleases(w http.ResponseWriter, r *http.Request, owner, name string, repo *store.Repo) {
	rp := s.repoPath(owner, name)
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"releases": s.store.ListReleases(owner, name)})
	case http.MethodPost:
		var req struct {
			Tag       string `json:"tag"`
			Title     string `json:"title"`
			Notes     string `json:"notes"`
			TargetRef string `json:"target_ref"`
			Author    string `json:"author"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		req.Tag = strings.TrimSpace(req.Tag)
		if req.Tag == "" {
			writeErr(w, http.StatusBadRequest, "tag is required (e.g. v1.0.0)")
			return
		}
		if req.TargetRef == "" {
			req.TargetRef = repo.DefaultBranch
		}
		if req.Title == "" {
			req.Title = req.Tag
		}
		if req.Author == "" {
			req.Author = s.cfg.DefaultOwner
		}
		oid, err := gitops.CreateTag(r.Context(), rp, req.Tag, req.TargetRef, req.Title, req.Author, req.Author+"@yo-git.local")
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rel, err := s.store.CreateRelease(&store.Release{
			RepoKey:   store.RepoKey(owner, name),
			Tag:       req.Tag,
			Title:     req.Title,
			Notes:     req.Notes,
			Author:    req.Author,
			TargetRef: req.TargetRef,
			CommitSHA: oid,
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.store.RecordActivity("release", store.RepoKey(owner, name), req.Author, "released "+req.Tag+" ("+req.Title+")", fmt.Sprintf("/%s/%s/releases", owner, name))
		go s.onRepoPushed(owner, name)
		writeJSON(w, http.StatusCreated, rel)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleArchive(w http.ResponseWriter, r *http.Request, owner, name string, rest []string) {
	if r.Method != http.MethodGet || len(rest) == 0 {
		writeErr(w, http.StatusBadRequest, "usage: GET /archive/<ref>.tar.gz")
		return
	}
	ref := strings.TrimSuffix(rest[0], ".tar.gz")
	rp := s.repoPath(owner, name)
	oid, err := gitops.ResolveRef(r.Context(), rp, ref)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	data, err := gitops.BuildSnapshotTarGz(r.Context(), rp, oid, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.tar.gz"`, name, ref))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleCI(w http.ResponseWriter, r *http.Request, owner, name string, repo *store.Repo, rest []string) {
	rp := s.repoPath(owner, name)
	if len(rest) == 0 && r.Method == http.MethodGet {
		ref := strings.TrimSpace(r.URL.Query().Get("ref"))
		writeJSON(w, http.StatusOK, map[string]any{"runs": s.store.ListCIRuns(owner, name, ref)})
		return
	}
	if len(rest) == 1 && rest[0] == "run" && r.Method == http.MethodPost {
		var req struct {
			Ref     string `json:"ref"`
			Command string `json:"command"`
		}
		_ = decodeJSON(r, &req)
		if req.Ref == "" {
			req.Ref = repo.DefaultBranch
		}
		oid, err := gitops.ResolveRef(r.Context(), rp, req.Ref)
		if err != nil {
			writeErr(w, http.StatusNotFound, "resolve ref: "+err.Error())
			return
		}
		tarBytes, err := gitops.BuildSnapshotTarGz(r.Context(), rp, oid, nil)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		tmpDir, err := os.MkdirTemp("", "yo-git-ci-*")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer os.RemoveAll(tmpDir)
		if err := extractTarGz(tarBytes, tmpDir); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}

		cmdStr := strings.TrimSpace(req.Command)
		if cmdStr == "" {
			switch {
			case fileExists(filepath.Join(tmpDir, ".yo-git", "ci.sh")):
				cmdStr = "sh .yo-git/ci.sh"
			case fileExists(filepath.Join(tmpDir, "go.mod")):
				cmdStr = "go test ./..."
			case fileExists(filepath.Join(tmpDir, "package.json")):
				cmdStr = "npm test"
			case fileExists(filepath.Join(tmpDir, "Makefile")):
				cmdStr = "make test"
			default:
				writeErr(w, http.StatusBadRequest, "no command provided and no .yo-git/ci.sh, go.mod, package.json, or Makefile found")
				return
			}
		}

		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		start := time.Now()
		cmd := exec.CommandContext(ctx, "sh", "-c", cmdStr)
		cmd.Dir = tmpDir
		out, runErr := cmd.CombinedOutput()
		durMs := time.Since(start).Milliseconds()

		status := "pass"
		exitCode := 0
		if runErr != nil {
			status = "fail"
			exitCode = 1
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			}
		}
		outStr := string(out)
		if len(outStr) > 32000 {
			outStr = outStr[:32000] + "\n... (truncated)"
		}
		saved, err := s.store.AddCIRun(&store.CIRun{
			RepoKey:    store.RepoKey(owner, name),
			Ref:        req.Ref,
			CommitSHA:  oid,
			Command:    cmdStr,
			Status:     status,
			ExitCode:   exitCode,
			Output:     outStr,
			DurationMs: durMs,
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.store.RecordActivity("ci_run", store.RepoKey(owner, name), "ci", fmt.Sprintf("CI %s on %s (%s)", status, req.Ref, cmdStr), fmt.Sprintf("/%s/%s", owner, name))
		writeJSON(w, http.StatusOK, saved)
		return
	}
	writeErr(w, http.StatusNotFound, "unknown ci subroute")
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func extractTarGz(data []byte, dest string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		rel := filepath.Clean(hdr.Name)
		if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		target := filepath.Join(dest, rel)
		switch hdr.Typeflag {
		case tar.TypeDir:
			_ = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			_ = os.MkdirAll(filepath.Dir(target), 0o755)
			f, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			_, _ = io.Copy(f, tr)
			_ = f.Close()
		}
	}
}
