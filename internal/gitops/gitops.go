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
	return runGitInput(ctx, dir, env, nil, args...)
}

func runGitInput(ctx context.Context, dir string, env []string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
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
	if _, err := runGit(ctx, "", nil, "init", "--bare", "--ref-format=reftable", "--initial-branch="+defaultBranch, repoPath); err != nil {
		// Fallback for older Git binaries without reftable support
		if _, err2 := runGit(ctx, "", nil, "init", "--bare", "--initial-branch="+defaultBranch, repoPath); err2 != nil {
			return err2
		}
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

// CreateBranch atomically creates a new branch refs/heads/<branchName> pointing to fromRef.
func CreateBranch(ctx context.Context, repoPath, branchName, fromRef string) (string, error) {
	branchName = strings.TrimSpace(strings.TrimPrefix(branchName, "refs/heads/"))
	if branchName == "" || strings.Contains(branchName, "..") || strings.ContainsAny(branchName, " \t\n~^:?*[\\") {
		return "", fmt.Errorf("invalid branch name: %q", branchName)
	}
	if fromRef == "" {
		fromRef = DetectDefaultBranch(ctx, repoPath)
	}
	baseOID, err := ResolveRef(ctx, repoPath, fromRef)
	if err != nil {
		return "", fmt.Errorf("resolve base ref %q: %w", fromRef, err)
	}
	zeroOID := strings.Repeat("0", 40)
	if _, err := runGit(ctx, repoPath, nil, "update-ref", "refs/heads/"+branchName, baseOID, zeroOID); err != nil {
		return "", fmt.Errorf("create branch %s: %w", branchName, err)
	}
	return baseOID, nil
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
	return MergeBranchesWithStrategy(ctx, repoPath, base, head, "merge", message, authorName, authorEmail)
}

// MergeBranchesWithStrategy merges head into base using "merge" (2-parent), "squash" (1-parent squashed commit),
// or "rebase" (fast-forward if linear, otherwise single-parent linear commit onto base).
func MergeBranchesWithStrategy(ctx context.Context, repoPath, base, head, strategy, message, authorName, authorEmail string) (string, error) {
	if authorName == "" {
		authorName = "yoshih"
	}
	if authorEmail == "" {
		authorEmail = authorName + "@yo-git.local"
	}
	if strategy == "" {
		strategy = "merge"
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

	// Fast-forward shortcut for "rebase" when base is already an ancestor of head
	if strategy == "rebase" {
		if _, err := runGit(ctx, repoPath, nil, "merge-base", "--is-ancestor", baseOID, headOID); err == nil {
			if _, err := runGit(ctx, repoPath, nil, "update-ref", "refs/heads/"+base, headOID, baseOID); err != nil {
				return "", err
			}
			return headOID, nil
		}
	}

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
	var commitArgs []string
	if strategy == "squash" || strategy == "rebase" {
		commitArgs = []string{"commit-tree", treeOID, "-p", baseOID, "-m", message}
	} else {
		commitArgs = []string{"commit-tree", treeOID, "-p", baseOID, "-p", headOID, "-m", message}
	}
	commitOut, err := runGit(ctx, repoPath, env, commitArgs...)
	if err != nil {
		return "", err
	}
	newOID := strings.TrimSpace(string(commitOut))
	if _, err := runGit(ctx, repoPath, nil, "update-ref", "refs/heads/"+base, newOID, baseOID); err != nil {
		return "", err
	}
	return newOID, nil
}

func DeleteBranch(ctx context.Context, repoPath, branchName string) error {
	branchName = strings.TrimSpace(strings.TrimPrefix(branchName, "refs/heads/"))
	if branchName == "" {
		return errors.New("branch name required")
	}
	_, err := runGit(ctx, repoPath, nil, "update-ref", "-d", "refs/heads/"+branchName)
	return err
}

func CreateTag(ctx context.Context, repoPath, tagName, targetRef, message, authorName, authorEmail string) (string, error) {
	tagName = strings.TrimSpace(strings.TrimPrefix(tagName, "refs/tags/"))
	if tagName == "" || strings.ContainsAny(tagName, " \t\n~^:?*[\\") {
		return "", fmt.Errorf("invalid tag name: %q", tagName)
	}
	oid, err := ResolveRef(ctx, repoPath, targetRef)
	if err != nil {
		return "", fmt.Errorf("resolve ref %q: %w", targetRef, err)
	}
	if _, err := runGit(ctx, repoPath, nil, "update-ref", "refs/tags/"+tagName, oid); err != nil {
		return "", err
	}
	return oid, nil
}

type SearchMatch struct {
	Owner string `json:"owner"`
	Repo  string `json:"repo"`
	Ref   string `json:"ref"`
	Path  string `json:"path"`
	Line  int    `json:"line"`
	Text  string `json:"text"`
}

// SearchRepo runs `git grep` against a bare repo ref without needing a working tree.
func SearchRepo(ctx context.Context, repoPath, owner, repo, ref, query string, maxResults int) []SearchMatch {
	query = strings.TrimSpace(query)
	if query == "" || IsEmpty(ctx, repoPath) {
		return nil
	}
	if ref == "" {
		ref = DetectDefaultBranch(ctx, repoPath)
	}
	if maxResults <= 0 {
		maxResults = 30
	}
	out, err := runGit(ctx, repoPath, nil, "grep", "-n", "-I", "-i", "-F", "--max-count=5", query, ref)
	if err != nil && len(out) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	res := make([]SearchMatch, 0, min(len(lines), maxResults))
	prefix := ref + ":"
	for _, raw := range lines {
		if len(res) >= maxResults {
			break
		}
		if !strings.HasPrefix(raw, prefix) {
			continue
		}
		rest := strings.TrimPrefix(raw, prefix)
		p1 := strings.IndexByte(rest, ':')
		if p1 <= 0 {
			continue
		}
		filePath := rest[:p1]
		afterPath := rest[p1+1:]
		p2 := strings.IndexByte(afterPath, ':')
		if p2 <= 0 {
			continue
		}
		ln, _ := strconv.Atoi(afterPath[:p2])
		txt := strings.TrimSpace(afterPath[p2+1:])
		if len(txt) > 200 {
			txt = txt[:200] + "…"
		}
		res = append(res, SearchMatch{
			Owner: owner,
			Repo:  repo,
			Ref:   ref,
			Path:  filePath,
			Line:  ln,
			Text:  txt,
		})
	}
	return res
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

// FileChange represents a single server-side file upsert or deletion in an API-first changeset.
type FileChange struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Delete  bool   `json:"delete,omitempty"`
}

// ResolveRef resolves a branch, tag, ref, or commit SHA to its full 40-char commit OID.
func ResolveRef(ctx context.Context, repoPath, ref string) (string, error) {
	if ref == "" {
		ref = DetectDefaultBranch(ctx, repoPath)
	}
	out, err := runGit(ctx, repoPath, nil, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// BuildSnapshotTarGz streams a thin, .git-free tar.gz archive of commitOID, optionally scoped to paths.
func BuildSnapshotTarGz(ctx context.Context, repoPath, commitOID string, paths []string) ([]byte, error) {
	args := []string{"archive", "--format=tar.gz", commitOID}
	cleanPaths := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(strings.TrimSpace(p))), "/")
		if p == "" || p == "." || strings.HasPrefix(p, "..") {
			continue
		}
		cleanPaths = append(cleanPaths, p)
	}
	if len(cleanPaths) > 0 {
		args = append(args, "--")
		args = append(args, cleanPaths...)
	}
	return runGit(ctx, repoPath, nil, args...)
}

// CommitTreeBatch creates a commit purely server-side (zero working copy, zero clone) using an
// ephemeral GIT_INDEX_FILE and writes it to targetRef (e.g. refs/changesets/cs-42).
func CommitTreeBatch(ctx context.Context, repoPath, baseRef, targetRef string, files []FileChange, message, authorName, authorEmail string) (commitOID string, baseOID string, err error) {
	if len(files) == 0 {
		return "", "", errors.New("at least one file change is required")
	}
	if authorName == "" {
		authorName = "yoshih"
	}
	if authorEmail == "" {
		authorEmail = authorName + "@yo-git.local"
	}

	tmpIdx, err := os.CreateTemp("", "yo-git-idx-*")
	if err != nil {
		return "", "", err
	}
	idxPath := tmpIdx.Name()
	_ = tmpIdx.Close()
	_ = os.Remove(idxPath) // git read-tree / update-index expects either absent or valid index file
	defer os.Remove(idxPath)

	idxEnv := []string{"GIT_INDEX_FILE=" + idxPath}

	if !IsEmpty(ctx, repoPath) {
		baseOID, err = ResolveRef(ctx, repoPath, baseRef)
		if err != nil {
			return "", "", fmt.Errorf("resolve base ref %q: %w", baseRef, err)
		}
		if _, err := runGit(ctx, repoPath, idxEnv, "read-tree", baseOID); err != nil {
			return "", "", fmt.Errorf("read-tree %s: %w", baseOID, err)
		}
	}

	for _, fc := range files {
		cleanP := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(strings.TrimSpace(fc.Path))), "/")
		if cleanP == "" || cleanP == "." || strings.HasPrefix(cleanP, "..") {
			return "", "", fmt.Errorf("invalid file path: %q", fc.Path)
		}
		if fc.Delete {
			if _, err := runGit(ctx, repoPath, idxEnv, "update-index", "--force-remove", cleanP); err != nil {
				return "", "", fmt.Errorf("remove %s: %w", cleanP, err)
			}
			continue
		}
		blobOut, err := runGitInput(ctx, repoPath, idxEnv, []byte(fc.Content), "hash-object", "-w", "--stdin")
		if err != nil {
			return "", "", fmt.Errorf("hash-object %s: %w", cleanP, err)
		}
		blobOID := strings.TrimSpace(string(blobOut))
		if _, err := runGit(ctx, repoPath, idxEnv, "update-index", "--add", "--cacheinfo", "100644,"+blobOID+","+cleanP); err != nil {
			return "", "", fmt.Errorf("update-index %s: %w", cleanP, err)
		}
	}

	treeOut, err := runGit(ctx, repoPath, idxEnv, "write-tree")
	if err != nil {
		return "", "", fmt.Errorf("write-tree: %w", err)
	}
	treeOID := strings.TrimSpace(string(treeOut))

	now := time.Now().UTC().Format(time.RFC3339)
	commitEnv := []string{
		"GIT_AUTHOR_NAME=" + authorName,
		"GIT_AUTHOR_EMAIL=" + authorEmail,
		"GIT_AUTHOR_DATE=" + now,
		"GIT_COMMITTER_NAME=" + authorName,
		"GIT_COMMITTER_EMAIL=" + authorEmail,
		"GIT_COMMITTER_DATE=" + now,
	}
	commitArgs := []string{"commit-tree", treeOID}
	if baseOID != "" {
		commitArgs = append(commitArgs, "-p", baseOID)
	}
	commitArgs = append(commitArgs, "-m", message)
	commitOut, err := runGit(ctx, repoPath, commitEnv, commitArgs...)
	if err != nil {
		return "", "", fmt.Errorf("commit-tree: %w", err)
	}
	commitOID = strings.TrimSpace(string(commitOut))

	if targetRef != "" {
		if _, err := runGit(ctx, repoPath, nil, "update-ref", targetRef, commitOID); err != nil {
			return "", "", fmt.Errorf("update-ref %s: %w", targetRef, err)
		}
	}
	return commitOID, baseOID, nil
}

// LandChangeset performs a lock-free server-side 3-way merge of csCommitOID onto refs/heads/<baseBranch>
// using `git merge-tree --write-tree` and an optimistic compare-and-swap (CAS) `update-ref` retry loop.
// Concurrent agents landing disjoint files never block or require client-side rebases.
func LandChangeset(ctx context.Context, repoPath, baseBranch, csCommitOID, message, authorName, authorEmail string) (string, error) {
	if authorName == "" {
		authorName = "yoshih"
	}
	if authorEmail == "" {
		authorEmail = authorName + "@yo-git.local"
	}
	targetRef := "refs/heads/" + baseBranch

	const maxAttempts = 8
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		baseOIDBytes, err := runGit(ctx, repoPath, nil, "rev-parse", "--verify", targetRef)
		if err != nil {
			// Branch does not exist yet (e.g. empty repo): fast-forward create via CAS from zero OID.
			zeroOID := strings.Repeat("0", 40)
			if _, err2 := runGit(ctx, repoPath, nil, "update-ref", targetRef, csCommitOID, zeroOID); err2 != nil {
				lastErr = err2
				continue
			}
			return csCommitOID, nil
		}
		baseOID := strings.TrimSpace(string(baseOIDBytes))

		// In-memory 3-way merge without touching any working tree
		treeOut, err := runGit(ctx, repoPath, nil, "merge-tree", "--write-tree", baseOID, csCommitOID)
		if err != nil {
			return "", fmt.Errorf("merge conflict landing onto %s: %w", baseBranch, err)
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
		commitOut, err := runGit(ctx, repoPath, env, "commit-tree", treeOID, "-p", baseOID, "-p", csCommitOID, "-m", message)
		if err != nil {
			return "", err
		}
		newOID := strings.TrimSpace(string(commitOut))

		// Atomic CAS: only succeeds if baseBranch is still at baseOID.
		// If another agent landed concurrently, retry seamlessly on the fresh baseOID.
		if _, err := runGit(ctx, repoPath, nil, "update-ref", targetRef, newOID, baseOID); err != nil {
			lastErr = err
			time.Sleep(time.Duration(attempt+1) * 5 * time.Millisecond)
			continue
		}
		return newOID, nil
	}
	return "", fmt.Errorf("CAS contention landing onto %s after %d attempts: %w", baseBranch, maxAttempts, lastErr)
}

// DiffCommits computes the file diffs and live mergeability between baseRef and headCommit.
func DiffCommits(ctx context.Context, repoPath, baseRef, headCommit string) ([]DiffFile, string, bool, error) {
	baseOID, err := ResolveRef(ctx, repoPath, baseRef)
	if err != nil {
		// Repo might be empty; show commit against empty tree
		diffOut, err2 := runGit(ctx, repoPath, nil, "show", "--format=", "--patch", headCommit)
		if err2 != nil {
			return nil, "", false, err2
		}
		raw := string(diffOut)
		return parseDiffFiles(raw), raw, true, nil
	}
	diffOut, err := runGit(ctx, repoPath, nil, "diff", baseOID+"..."+headCommit)
	if err != nil {
		return nil, "", false, err
	}
	mergeable := true
	if _, err := runGit(ctx, repoPath, nil, "merge-tree", "--write-tree", baseOID, headCommit); err != nil {
		mergeable = false
	}
	raw := string(diffOut)
	return parseDiffFiles(raw), raw, mergeable, nil
}
