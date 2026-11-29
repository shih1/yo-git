package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type TreeEntry struct {
	Mode          string `json:"mode"`
	Type          string `json:"type"` // "blob" | "tree"
	SHA           string `json:"sha"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Size          int64  `json:"size"`
	LastCommitSHA string `json:"last_commit_sha"`
	LastCommitMsg string `json:"last_commit_msg"`
	LastCommitAt  string `json:"last_commit_at"`
}

type Commit struct {
	SHA        string `json:"sha"`
	ShortSHA   string `json:"short_sha"`
	Author     string `json:"author"`
	Email      string `json:"email"`
	Date       string `json:"date"`
	Relative   string `json:"relative"`
	Subject    string `json:"subject"`
	Body       string `json:"body"`
	ParentSHAs []string `json:"parents"`
}

type DiffFile struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch"`
}

type CompareResult struct {
	Base      string     `json:"base"`
	Head      string     `json:"head"`
	Commits   []Commit   `json:"commits"`
	Files     []DiffFile `json:"files"`
	RawDiff   string     `json:"raw_diff"`
	Mergeable bool       `json:"mergeable"`
}

func runGit(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.Bytes(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.Bytes(), nil
}

func injectToken(rawURL, token string) string {
	if token == "" {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return rawURL
	}
	u.User = url.UserPassword("x-access-token", token)
	return u.String()
}

func InitBare(ctx context.Context, repoPath, defaultBranch string, withReadme bool, repoName, description, author string) error {
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	if err := os.MkdirAll(filepath.Dir(repoPath), 0o755); err != nil {
		return err
	}
	if _, err := runGit(ctx, "", nil, "init", "--bare", "--initial-branch="+defaultBranch, repoPath); err != nil {
		return err
	}
	if _, err := runGit(ctx, repoPath, nil, "config", "http.receivepack", "true"); err != nil {
		return err
	}
	if !withReadme {
		return nil
	}
	readme := fmt.Sprintf("# %s\n\n%s\n", repoName, description)
	if author == "" {
		author = "yoshih"
	}
	return CommitFile(ctx, repoPath, defaultBranch, "README.md", []byte(readme), "Initial commit", author, author+"@yo-git.local")
}

func ImportFromRemote(ctx context.Context, repoPath, cloneURL, token string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(repoPath), 0o755); err != nil {
		return "", err
	}
	authURL := injectToken(cloneURL, token)
	if _, err := runGit(ctx, "", nil, "clone", "--bare", authURL, repoPath); err != nil {
		_ = os.RemoveAll(repoPath)
		return "", err
	}
	_, _ = runGit(ctx, repoPath, nil, "config", "http.receivepack", "true")
	// Remove origin remote with embedded token so token isn't stored in git config
	_, _ = runGit(ctx, repoPath, nil, "remote", "remove", "origin")

	def := DetectDefaultBranch(ctx, repoPath)
	return def, nil
}

func DetectDefaultBranch(ctx context.Context, repoPath string) string {
	if out, err := runGit(ctx, repoPath, nil, "symbolic-ref", "--short", "HEAD"); err == nil {
		b := strings.TrimSpace(string(out))
		if b != "" {
			return b
		}
	}
	branches, _ := ListBranches(ctx, repoPath)
	if len(branches) > 0 {
		for _, b := range branches {
			if b == "main" || b == "master" {
				return b
			}
		}
		return branches[0]
	}
	return "main"
}

func PushMirror(ctx context.Context, repoPath, mirrorURL, token string) error {
	if strings.TrimSpace(mirrorURL) == "" {
		return errors.New("mirror URL is empty")
	}
	authURL := injectToken(mirrorURL, token)
	// Push heads and tags cleanly (avoids GitHub rejecting hidden refs/pull/*)
	_, err := runGit(ctx, repoPath, nil,
		"push", "--prune", authURL,
		"+refs/heads/*:refs/heads/*",
		"+refs/tags/*:refs/tags/*",
	)
	return err
}

func ListBranches(ctx context.Context, repoPath string) ([]string, error) {
	out, err := runGit(ctx, repoPath, nil, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	res := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			res = append(res, l)
		}
	}
	return res, nil
}

func ListTags(ctx context.Context, repoPath string) ([]string, error) {
	out, err := runGit(ctx, repoPath, nil, "for-each-ref", "--sort=-creatordate", "--format=%(refname:short)", "refs/tags")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	res := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			res = append(res, l)
		}
	}
	return res, nil
}

func IsEmpty(ctx context.Context, repoPath string) bool {
	branches, err := ListBranches(ctx, repoPath)
	return err != nil || len(branches) == 0
}

func ListTree(ctx context.Context, repoPath, ref, dirPath string) ([]TreeEntry, error) {
	if ref == "" {
		ref = DetectDefaultBranch(ctx, repoPath)
	}
	dirPath = strings.Trim(dirPath, "/")
	spec := ref
	if dirPath != "" {
		spec = ref + ":" + dirPath
	}
	out, err := runGit(ctx, repoPath, nil, "ls-tree", "-l", spec)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	entries := make([]TreeEntry, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		tabIdx := strings.IndexByte(line, '\t')
		if tabIdx < 0 {
			continue
		}
		meta := strings.Fields(line[:tabIdx])
		name := line[tabIdx+1:]
		if len(meta) < 4 {
			continue
		}
		var size int64
		if meta[3] != "-" {
			size, _ = strconv.ParseInt(meta[3], 10, 64)
		}
		fullPath := name
		if dirPath != "" {
			fullPath = dirPath + "/" + name
		}
		e := TreeEntry{
			Mode: meta[0],
			Type: meta[1],
			SHA:  meta[2],
			Name: name,
			Path: fullPath,
			Size: size,
		}
		// Fetch last commit for entry (fast for reasonable directory sizes)
		if logOut, err := runGit(ctx, repoPath, nil, "log", "-1", "--format=%h%x1f%s%x1f%cr", ref, "--", fullPath); err == nil {
			parts := strings.Split(strings.TrimSpace(string(logOut)), "\x1f")
			if len(parts) >= 3 {
				e.LastCommitSHA = parts[0]
				e.LastCommitMsg = parts[1]
				e.LastCommitAt = parts[2]
			}
		}
		entries = append(entries, e)
	}
	// Sort directories first, then alphabetical (GitHub convention)
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			di := entries[i].Type == "tree"
			dj := entries[j].Type == "tree"
			if (!di && dj) || (di == dj && strings.ToLower(entries[i].Name) > strings.ToLower(entries[j].Name)) {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}
	return entries, nil
}

func ReadBlob(ctx context.Context, repoPath, ref, filePath string) ([]byte, error) {
	if ref == "" {
		ref = DetectDefaultBranch(ctx, repoPath)
	}
	filePath = strings.TrimPrefix(filePath, "/")
	return runGit(ctx, repoPath, nil, "show", ref+":"+filePath)
}

func ListCommits(ctx context.Context, repoPath, ref string, limit int) ([]Commit, error) {
	if ref == "" {
		ref = DetectDefaultBranch(ctx, repoPath)
	}
	if limit <= 0 || limit > 200 {
		limit = 40
	}
	format := "%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%cr%x1f%s%x1f%b%x1f%P%x1e"
	out, err := runGit(ctx, repoPath, nil, "log", "-n", strconv.Itoa(limit), "--format="+format, ref)
	if err != nil {
		return nil, err
	}
	return parseCommits(string(out)), nil
}

func parseCommits(raw string) []Commit {
	recs := strings.Split(raw, "\x1e")
	res := make([]Commit, 0, len(recs))
	for _, r := range recs {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		f := strings.Split(r, "\x1f")
		if len(f) < 9 {
			continue
		}
		parents := []string{}
		if strings.TrimSpace(f[8]) != "" {
			parents = strings.Fields(f[8])
		}
		res = append(res, Commit{
			SHA:        f[0],
			ShortSHA:   f[1],
			Author:     f[2],
			Email:      f[3],
			Date:       f[4],
			Relative:   f[5],
			Subject:    f[6],
			Body:       strings.TrimSpace(f[7]),
			ParentSHAs: parents,
		})
	}
	return res
}

func ShowCommit(ctx context.Context, repoPath, sha string) (*Commit, []DiffFile, string, error) {
	format := "%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%cr%x1f%s%x1f%b%x1f%P%x1e"
	metaOut, err := runGit(ctx, repoPath, nil, "show", "-s", "--format="+format, sha)
	if err != nil {
		return nil, nil, "", err
	}
	commits := parseCommits(string(metaOut))
	if len(commits) == 0 {
		return nil, nil, "", errors.New("commit not found")
	}
	diffOut, err := runGit(ctx, repoPath, nil, "show", "--format=", "--patch", sha)
	if err != nil {
		return &commits[0], nil, "", nil
	}
	raw := string(diffOut)
	return &commits[0], parseDiffFiles(raw), raw, nil
}

func CompareBranches(ctx context.Context, repoPath, base, head string) (*CompareResult, error) {
	format := "%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%cr%x1f%s%x1f%b%x1f%P%x1e"
	logOut, err := runGit(ctx, repoPath, nil, "log", "--format="+format, base+".."+head)
	if err != nil {
		return nil, err
	}
	diffOut, err := runGit(ctx, repoPath, nil, "diff", base+"..."+head)
	if err != nil {
		return nil, err
	}
	mergeable := true
	if _, err := runGit(ctx, repoPath, nil, "merge-tree", "--write-tree", base, head); err != nil {
		mergeable = false
	}
	raw := string(diffOut)
	return &CompareResult{
		Base:      base,
		Head:      head,
		Commits:   parseCommits(string(logOut)),
		Files:     parseDiffFiles(raw),
		RawDiff:   raw,
		Mergeable: mergeable,
	}, nil
}

func MergeBranches(ctx context.Context, repoPath, base, head, message, authorName, authorEmail string) (string, error) {
	if authorName == "" {
		authorName = "yoshih"
	}
	if authorEmail == "" {
		authorEmail = authorName + "@yo-git.local"
	}
	baseOIDBytes, err := runGit(ctx, repoPath, nil, "rev-parse", "refs/heads/"+base)
	if err != nil {
		return "", fmt.Errorf("resolve base %s: %w", base, err)
	}
	headOIDBytes, err := runGit(ctx, repoPath, nil, "rev-parse", "refs/heads/"+head)
	if err != nil {
		return "", fmt.Errorf("resolve head %s: %w", head, err)
	}
	baseOID := strings.TrimSpace(string(baseOIDBytes))
	headOID := strings.TrimSpace(string(headOIDBytes))

	treeOut, err := runGit(ctx, repoPath, nil, "merge-tree", "--write-tree", baseOID, headOID)
	if err != nil {
		return "", fmt.Errorf("merge conflict between %s and %s: %w", base, head, err)
	}
	treeOID := strings.Fields(string(treeOut))[0]

	now := time.Now().UTC().Format(time.RFC3339)
	env := []string{
		"GIT_AUTHOR_NAME=" + authorName,
		"GIT_AUTHOR_EMAIL=" + authorEmail,
		"GIT_AUTHOR_DATE=" + now,
		"GIT_COMMITTER_NAME=" + authorName,
		"GIT_COMMITTER_EMAIL=" + authorEmail,
		"GIT_COMMITTER_DATE=" + now,
	}
	commitOut, err := runGit(ctx, repoPath, env, "commit-tree", treeOID, "-p", baseOID, "-p", headOID, "-m", message)
	if err != nil {
		return "", err
	}
	newOID := strings.TrimSpace(string(commitOut))
	if _, err := runGit(ctx, repoPath, nil, "update-ref", "refs/heads/"+base, newOID, baseOID); err != nil {
		return "", err
	}
	return newOID, nil
}

func CommitFile(ctx context.Context, repoPath, branch, relPath string, content []byte, message, authorName, authorEmail string) error {
	if branch == "" {
		branch = "main"
	}
	if authorName == "" {
		authorName = "yoshih"
	}
	if authorEmail == "" {
		authorEmail = authorName + "@yo-git.local"
	}
	relPath = strings.TrimPrefix(filepath.Clean(relPath), "/")
	if relPath == "" || strings.HasPrefix(relPath, "..") {
		return errors.New("invalid file path")
	}

	tmpDir, err := os.MkdirTemp("", "yo-git-edit-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	env := []string{
		"GIT_AUTHOR_NAME=" + authorName,
		"GIT_AUTHOR_EMAIL=" + authorEmail,
		"GIT_COMMITTER_NAME=" + authorName,
		"GIT_COMMITTER_EMAIL=" + authorEmail,
	}

	if IsEmpty(ctx, repoPath) {
		if _, err := runGit(ctx, tmpDir, env, "init", "--initial-branch="+branch); err != nil {
			return err
		}
		if _, err := runGit(ctx, tmpDir, env, "remote", "add", "origin", repoPath); err != nil {
			return err
		}
	} else {
		if _, err := runGit(ctx, "", env, "clone", "--branch", branch, "--single-branch", repoPath, tmpDir); err != nil {
			return err
		}
	}

	target := filepath.Join(tmpDir, relPath)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(target, content, 0o644); err != nil {
		return err
	}
	if _, err := runGit(ctx, tmpDir, env, "add", relPath); err != nil {
		return err
	}
	if _, err := runGit(ctx, tmpDir, env, "commit", "-m", message); err != nil {
		return err
	}
	if _, err := runGit(ctx, tmpDir, env, "push", "origin", "HEAD:refs/heads/"+branch); err != nil {
		return err
	}
	return nil
}

func parseDiffFiles(raw string) []DiffFile {
	chunks := strings.Split(raw, "diff --git ")
	files := make([]DiffFile, 0, len(chunks))
	for _, ch := range chunks {
		ch = strings.TrimSpace(ch)
		if ch == "" {
			continue
		}
		lines := strings.Split(ch, "\n")
		header := lines[0]
		path := header
		if idx := strings.Index(header, " b/"); idx >= 0 {
			path = header[idx+3:]
		}
		status := "modified"
		adds, dels := 0, 0
		for _, l := range lines[1:] {
			if strings.HasPrefix(l, "new file mode") {
				status = "added"
			} else if strings.HasPrefix(l, "deleted file mode") {
				status = "deleted"
			} else if strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++") {
				adds++
			} else if strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "---") {
				dels++
			}
		}
		files = append(files, DiffFile{
			Path:      path,
			Status:    status,
			Additions: adds,
			Deletions: dels,
			Patch:     "diff --git " + ch,
		})
	}
	return files
}
