package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
)

type Repo struct {
	Owner         string    `json:"owner"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	DefaultBranch string    `json:"default_branch"`
	Private       bool      `json:"private"`
	MirrorURL     string    `json:"mirror_url"`
	MirrorToken   string    `json:"mirror_token,omitempty"`
	MirrorAuto    bool      `json:"mirror_auto"`
	MirrorStatus  string    `json:"mirror_status"`
	MirrorLastAt  string    `json:"mirror_last_at"`
	MirrorError   string    `json:"mirror_error,omitempty"`
	NextNumber    int       `json:"next_number"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Comment struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type Issue struct {
	Number    int       `json:"number"`
	RepoKey   string    `json:"repo_key"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Author    string    `json:"author"`
	State     string    `json:"state"` // "open" | "closed"
	Labels    []string  `json:"labels"`
	Comments  []Comment `json:"comments"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PRReview struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	State     string    `json:"state"` // "approved" | "changes_requested" | "commented"
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type InlineComment struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Path      string    `json:"path"`
	Line      int       `json:"line"`
	Body      string    `json:"body"`
	Resolved  bool      `json:"resolved"`
	CreatedAt time.Time `json:"created_at"`
}

type Release struct {
	ID        string    `json:"id"`
	RepoKey   string    `json:"repo_key"`
	Tag       string    `json:"tag"`
	Title     string    `json:"title"`
	Notes     string    `json:"notes"`
	Author    string    `json:"author"`
	TargetRef string    `json:"target_ref"`
	CommitSHA string    `json:"commit_sha"`
	CreatedAt time.Time `json:"created_at"`
}

type CIRun struct {
	ID         string    `json:"id"`
	RepoKey    string    `json:"repo_key"`
	Ref        string    `json:"ref"`
	CommitSHA  string    `json:"commit_sha"`
	Command    string    `json:"command"`
	Status     string    `json:"status"` // "running" | "pass" | "fail"
	ExitCode   int       `json:"exit_code"`
	Output     string    `json:"output"`
	DurationMs int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

type ActivityEvent struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"` // "repo_created" | "push" | "pr_opened" | "pr_review" | "pr_merged" | "release" | "ci_run"
	RepoKey   string    `json:"repo_key"`
	Actor     string    `json:"actor"`
	Summary   string    `json:"summary"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

type PullRequest struct {
	Number         int             `json:"number"`
	RepoKey        string          `json:"repo_key"`
	Title          string          `json:"title"`
	Body           string          `json:"body"`
	Author         string          `json:"author"`
	HeadBranch     string          `json:"head_branch"`
	BaseBranch     string          `json:"base_branch"`
	ScopePaths     []string        `json:"scope_paths,omitempty"`
	State          string          `json:"state"` // "open" | "closed" | "merged"
	Labels         []string        `json:"labels"`
	Comments       []Comment       `json:"comments"`
	Reviews        []PRReview      `json:"reviews,omitempty"`
	InlineComments []InlineComment `json:"inline_comments,omitempty"`
	MergeStrategy  string          `json:"merge_strategy,omitempty"`
	MergeCommit    string          `json:"merge_commit,omitempty"`
	MergedBy       string          `json:"merged_by,omitempty"`
	MergedAt       *time.Time      `json:"merged_at,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type CheckRun struct {
	Name       string    `json:"name"`
	Status     string    `json:"status"` // "pass" | "fail" | "pending"
	Summary    string    `json:"summary"`
	DurationMs int64     `json:"duration_ms,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Changeset struct {
	Number       int        `json:"number"`
	RepoKey      string     `json:"repo_key"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	Author       string     `json:"author"`
	AuthorRole   string     `json:"author_role"` // "human" | "agent"
	BaseBranch   string     `json:"base_branch"`
	BaseCommit   string     `json:"base_commit"`
	HeadCommit   string     `json:"head_commit"`
	RefName      string     `json:"ref_name"`
	ChangedPaths []string   `json:"changed_paths"`
	State        string     `json:"state"` // "open" | "landed" | "closed"
	Checks       []CheckRun `json:"checks"`
	LandedCommit string     `json:"landed_commit,omitempty"`
	LandedBy     string     `json:"landed_by,omitempty"`
	LandedAt     *time.Time `json:"landed_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Token struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Owner        string    `json:"owner"`
	Value        string    `json:"value"`
	Role         string    `json:"role"`                    // "human" | "agent"
	AllowedRepos []string  `json:"allowed_repos,omitempty"` // e.g. ["*"] or ["yoshih/demo"]
	AllowPaths   []string  `json:"allow_paths,omitempty"`   // glob patterns e.g. ["experiments/**"]
	DenyPaths    []string  `json:"deny_paths,omitempty"`    // glob patterns e.g. ["infra/**"]
	AllowLand    bool      `json:"allow_land"`
	CreatedAt    time.Time `json:"created_at"`
}

type stateFile struct {
	Repos        map[string]*Repo                `json:"repos"`
	Issues       map[string]map[int]*Issue       `json:"issues"`
	PullRequests map[string]map[int]*PullRequest `json:"pull_requests"`
	Changesets   map[string]map[int]*Changeset   `json:"changesets"`
	BranchScopes map[string]map[string][]string  `json:"branch_scopes,omitempty"`
	Releases     map[string][]*Release           `json:"releases,omitempty"`
	CIRuns       map[string][]*CIRun             `json:"ci_runs,omitempty"`
	Activity     []*ActivityEvent                `json:"activity,omitempty"`
	Tokens       []*Token                        `json:"tokens"`
}

type Store struct {
	mu    sync.RWMutex
	path  string
	state stateFile
}

func RepoKey(owner, name string) string {
	return strings.ToLower(strings.TrimSpace(owner)) + "/" + strings.ToLower(strings.TrimSpace(name))
}

func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		path: filepath.Join(dataDir, "state.json"),
		state: stateFile{
			Repos:        map[string]*Repo{},
			Issues:       map[string]map[int]*Issue{},
			PullRequests: map[string]map[int]*PullRequest{},
			Changesets:   map[string]map[int]*Changeset{},
			BranchScopes: map[string]map[string][]string{},
			Releases:     map[string][]*Release{},
			CIRuns:       map[string][]*CIRun{},
			Activity:     []*ActivityEvent{},
			Tokens:       []*Token{},
		},
	}
	if raw, err := os.ReadFile(s.path); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.state); err != nil {
			return nil, err
		}
		if s.state.Repos == nil {
			s.state.Repos = map[string]*Repo{}
		}
		if s.state.Issues == nil {
			s.state.Issues = map[string]map[int]*Issue{}
		}
		if s.state.PullRequests == nil {
			s.state.PullRequests = map[string]map[int]*PullRequest{}
		}
		if s.state.Changesets == nil {
			s.state.Changesets = map[string]map[int]*Changeset{}
		}
		if s.state.BranchScopes == nil {
			s.state.BranchScopes = map[string]map[string][]string{}
		}
		if s.state.Releases == nil {
			s.state.Releases = map[string][]*Release{}
		}
		if s.state.CIRuns == nil {
			s.state.CIRuns = map[string][]*CIRun{}
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *Store) ListRepos() []*Repo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Repo, 0, len(s.state.Repos))
	for _, r := range s.state.Repos {
		cp := *r
		cp.MirrorToken = ""
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

func (s *Store) GetRepo(owner, name string) (*Repo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.state.Repos[RepoKey(owner, name)]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *r
	return &cp, nil
}

func (s *Store) CreateRepo(r *Repo) (*Repo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(r.Owner, r.Name)
	if _, exists := s.state.Repos[key]; exists {
		return nil, ErrExists
	}
	now := time.Now().UTC()
	if r.DefaultBranch == "" {
		r.DefaultBranch = "main"
	}
	r.NextNumber = 1
	r.CreatedAt = now
	r.UpdatedAt = now
	cp := *r
	s.state.Repos[key] = &cp
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	out := cp
	out.MirrorToken = ""
	return &out, nil
}

func (s *Store) UpdateRepo(owner, name string, fn func(*Repo)) (*Repo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	r, ok := s.state.Repos[key]
	if !ok {
		return nil, ErrNotFound
	}
	fn(r)
	r.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	out := *r
	out.MirrorToken = ""
	return &out, nil
}

func (s *Store) DeleteRepo(owner, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	if _, ok := s.state.Repos[key]; !ok {
		return ErrNotFound
	}
	delete(s.state.Repos, key)
	delete(s.state.Issues, key)
	delete(s.state.PullRequests, key)
	delete(s.state.Changesets, key)
	delete(s.state.BranchScopes, key)
	delete(s.state.Releases, key)
	delete(s.state.CIRuns, key)
	return s.saveLocked()
}

func (s *Store) nextNumLocked(key string) int {
	r := s.state.Repos[key]
	if r == nil {
		return 1
	}
	if r.NextNumber < 1 {
		r.NextNumber = 1
	}
	n := r.NextNumber
	r.NextNumber++
	return n
}

func (s *Store) ListIssues(owner, name string) []*Issue {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.Issues[RepoKey(owner, name)]
	out := make([]*Issue, 0, len(m))
	for _, it := range m {
		cp := *it
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out
}

func (s *Store) CreateIssue(owner, name, title, body, author string, labels []string) (*Issue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	if _, ok := s.state.Repos[key]; !ok {
		return nil, ErrNotFound
	}
	if s.state.Issues[key] == nil {
		s.state.Issues[key] = map[int]*Issue{}
	}
	now := time.Now().UTC()
	num := s.nextNumLocked(key)
	if labels == nil {
		labels = []string{}
	}
	iss := &Issue{
		Number:    num,
		RepoKey:   key,
		Title:     title,
		Body:      body,
		Author:    author,
		State:     "open",
		Labels:    labels,
		Comments:  []Comment{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.state.Issues[key][num] = iss
	s.state.Repos[key].UpdatedAt = now
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *iss
	return &cp, nil
}

func (s *Store) GetIssue(owner, name string, number int) (*Issue, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.Issues[RepoKey(owner, name)]
	if m == nil || m[number] == nil {
		return nil, ErrNotFound
	}
	cp := *m[number]
	return &cp, nil
}

func (s *Store) UpdateIssue(owner, name string, number int, fn func(*Issue)) (*Issue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	m := s.state.Issues[key]
	if m == nil || m[number] == nil {
		return nil, ErrNotFound
	}
	fn(m[number])
	m[number].UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *m[number]
	return &cp, nil
}

func (s *Store) AddIssueComment(owner, name string, number int, author, body string) (*Issue, error) {
	return s.UpdateIssue(owner, name, number, func(iss *Issue) {
		iss.Comments = append(iss.Comments, Comment{
			ID:        newID("ic"),
			Author:    author,
			Body:      body,
			CreatedAt: time.Now().UTC(),
		})
	})
}

func (s *Store) ListPRs(owner, name string) []*PullRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.PullRequests[RepoKey(owner, name)]
	out := make([]*PullRequest, 0, len(m))
	for _, pr := range m {
		cp := *pr
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out
}

func (s *Store) CreatePR(owner, name, title, body, author, head, base string, labels, scopePaths []string) (*PullRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	if _, ok := s.state.Repos[key]; !ok {
		return nil, ErrNotFound
	}
	if s.state.PullRequests[key] == nil {
		s.state.PullRequests[key] = map[int]*PullRequest{}
	}
	now := time.Now().UTC()
	num := s.nextNumLocked(key)
	if labels == nil {
		labels = []string{}
	}
	scopePaths = cleanSlice(scopePaths)
	// Inherit saved branch scope if none explicitly provided on PR creation
	if len(scopePaths) == 0 && s.state.BranchScopes[key] != nil {
		scopePaths = append([]string(nil), s.state.BranchScopes[key][head]...)
	}
	pr := &PullRequest{
		Number:     num,
		RepoKey:    key,
		Title:      title,
		Body:       body,
		Author:     author,
		HeadBranch: head,
		BaseBranch: base,
		ScopePaths: scopePaths,
		State:      "open",
		Labels:     labels,
		Comments:   []Comment{},
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	s.state.PullRequests[key][num] = pr
	s.state.Repos[key].UpdatedAt = now
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *pr
	return &cp, nil
}

func (s *Store) GetPR(owner, name string, number int) (*PullRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.PullRequests[RepoKey(owner, name)]
	if m == nil || m[number] == nil {
		return nil, ErrNotFound
	}
	cp := *m[number]
	return &cp, nil
}

func (s *Store) UpdatePR(owner, name string, number int, fn func(*PullRequest)) (*PullRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	m := s.state.PullRequests[key]
	if m == nil || m[number] == nil {
		return nil, ErrNotFound
	}
	fn(m[number])
	m[number].UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *m[number]
	return &cp, nil
}

func (s *Store) AddPRComment(owner, name string, number int, author, body string) (*PullRequest, error) {
	return s.UpdatePR(owner, name, number, func(pr *PullRequest) {
		pr.Comments = append(pr.Comments, Comment{
			ID:        newID("prc"),
			Author:    author,
			Body:      body,
			CreatedAt: time.Now().UTC(),
		})
	})
}

func (s *Store) ListChangesets(owner, name string) []*Changeset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.Changesets[RepoKey(owner, name)]
	out := make([]*Changeset, 0, len(m))
	for _, cs := range m {
		cp := *cs
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out
}

func (s *Store) ReserveChangesetNumber(owner, name string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	if _, ok := s.state.Repos[key]; !ok {
		return 0, ErrNotFound
	}
	num := s.nextNumLocked(key)
	if err := s.saveLocked(); err != nil {
		return 0, err
	}
	return num, nil
}

func (s *Store) SaveChangeset(cs *Changeset) (*Changeset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := cs.RepoKey
	if _, ok := s.state.Repos[key]; !ok {
		return nil, ErrNotFound
	}
	if s.state.Changesets[key] == nil {
		s.state.Changesets[key] = map[int]*Changeset{}
	}
	now := time.Now().UTC()
	if cs.CreatedAt.IsZero() {
		cs.CreatedAt = now
	}
	cs.UpdatedAt = now
	if cs.Checks == nil {
		cs.Checks = []CheckRun{}
	}
	if cs.ChangedPaths == nil {
		cs.ChangedPaths = []string{}
	}
	cp := *cs
	s.state.Changesets[key][cs.Number] = &cp
	s.state.Repos[key].UpdatedAt = now
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	out := cp
	return &out, nil
}

func (s *Store) GetChangeset(owner, name string, number int) (*Changeset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.Changesets[RepoKey(owner, name)]
	if m == nil || m[number] == nil {
		return nil, ErrNotFound
	}
	cp := *m[number]
	return &cp, nil
}

func (s *Store) UpdateChangeset(owner, name string, number int, fn func(*Changeset)) (*Changeset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	m := s.state.Changesets[key]
	if m == nil || m[number] == nil {
		return nil, ErrNotFound
	}
	fn(m[number])
	m[number].UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *m[number]
	return &cp, nil
}

func (s *Store) UpsertChangesetCheck(owner, name string, number int, check CheckRun) (*Changeset, error) {
	if check.UpdatedAt.IsZero() {
		check.UpdatedAt = time.Now().UTC()
	}
	return s.UpdateChangeset(owner, name, number, func(cs *Changeset) {
		for i := range cs.Checks {
			if cs.Checks[i].Name == check.Name {
				cs.Checks[i] = check
				return
			}
		}
		cs.Checks = append(cs.Checks, check)
	})
}

type TokenSpec struct {
	Name         string
	Owner        string
	Role         string   // "human" | "agent"
	AllowedRepos []string
	AllowPaths   []string
	DenyPaths    []string
	AllowLand    bool
}

func (s *Store) CreateToken(owner, name string) (*Token, error) {
	return s.CreateScopedToken(TokenSpec{
		Name:      name,
		Owner:     owner,
		Role:      "human",
		AllowLand: true,
	})
}

func (s *Store) CreateScopedToken(spec TokenSpec) (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw := make([]byte, 20)
	_, _ = rand.Read(raw)
	role := strings.ToLower(strings.TrimSpace(spec.Role))
	if role != "agent" {
		role = "human"
	}
	prefix := "yogit_"
	if role == "agent" {
		prefix = "yoagt_"
	}
	tok := &Token{
		ID:           newID("tok"),
		Name:         spec.Name,
		Owner:        spec.Owner,
		Value:        prefix + hex.EncodeToString(raw),
		Role:         role,
		AllowedRepos: cleanSlice(spec.AllowedRepos),
		AllowPaths:   cleanSlice(spec.AllowPaths),
		DenyPaths:    cleanSlice(spec.DenyPaths),
		AllowLand:    spec.AllowLand,
		CreatedAt:    time.Now().UTC(),
	}
	s.state.Tokens = append(s.state.Tokens, tok)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *tok
	return &cp, nil
}

func cleanSlice(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (s *Store) ListTokens() []*Token {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Token, 0, len(s.state.Tokens))
	for _, t := range s.state.Tokens {
		cp := *t
		if cp.Role == "" {
			cp.Role = "human"
		}
		if len(cp.Value) > 12 {
			cp.Value = cp.Value[:10] + "••••••••"
		}
		out = append(out, &cp)
	}
	return out
}

func (s *Store) LookupToken(val string) (*Token, bool) {
	if val == "" {
		return nil, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.state.Tokens {
		if t.Value == val {
			cp := *t
			if cp.Role == "" {
				cp.Role = "human"
				cp.AllowLand = true
			}
			return &cp, true
		}
	}
	return nil, false
}

func (s *Store) HasTokens() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.state.Tokens) > 0
}

func (s *Store) ValidateToken(val string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.state.Tokens) == 0 {
		return true // Open local/private mode until tokens are created
	}
	for _, t := range s.state.Tokens {
		if t.Value == val {
			return true
		}
	}
	return false
}

// CheckPolicy enforces source-control IAM for a token across repo, paths, and landing privileges.
func (t *Token) CheckPolicy(repoKey string, paths []string, requireLand bool) error {
	if t == nil {
		return nil
	}
	if len(t.AllowedRepos) > 0 {
		repoOK := false
		for _, r := range t.AllowedRepos {
			if r == "*" || strings.EqualFold(r, repoKey) {
				repoOK = true
				break
			}
		}
		if !repoOK {
			return errors.New("IAM denied: token is not scoped for repository " + repoKey)
		}
	}
	if requireLand && !t.AllowLand {
		return errors.New("IAM denied: token " + t.Name + " (" + t.Role + ") is not allowed to land directly to base branch; submit a changeset for review")
	}
	for _, p := range paths {
		cleanP := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(p)), "/")
		for _, deny := range t.DenyPaths {
			if MatchPathPattern(deny, cleanP) {
				return errors.New("IAM denied: path " + cleanP + " matches deny rule " + deny)
			}
		}
		if len(t.AllowPaths) > 0 {
			allowed := false
			for _, allow := range t.AllowPaths {
				if MatchPathPattern(allow, cleanP) {
					allowed = true
					break
				}
			}
			if !allowed {
				return errors.New("IAM denied: path " + cleanP + " is outside allowed scopes [" + strings.Join(t.AllowPaths, ", ") + "]")
			}
		}
	}
	return nil
}

// MatchPathPattern matches repo-relative paths against glob patterns including "**" recursive wildcards.
func MatchPathPattern(pattern, target string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(pattern)), "/")
	target = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(target)), "/")
	if pattern == "" || pattern == "*" || pattern == "**" {
		return true
	}
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		return target == prefix || strings.HasPrefix(target, prefix+"/")
	}
	if strings.Contains(pattern, "**") {
		parts := strings.SplitN(pattern, "**", 2)
		return strings.HasPrefix(target, parts[0]) && strings.HasSuffix(target, strings.TrimPrefix(parts[1], "/"))
	}
	ok, err := filepath.Match(pattern, target)
	return err == nil && ok
}

// ScopedFileStat carries a changed file path and its line churn for scope-bulk evaluation.
type ScopedFileStat struct {
	Path      string
	Additions int
	Deletions int
}

// ScopeReport summarizes whether changed files stay within the declared folder scope (soft warning).
type ScopeReport struct {
	ScopePaths      []string `json:"scope_paths"`
	InScope         []string `json:"in_scope"`
	OutOfScope      []string `json:"out_of_scope"`
	TotalFiles      int      `json:"total_files"`
	InScopeRatio    float64  `json:"in_scope_ratio"`
	InScopeLines    int      `json:"in_scope_lines"`
	OutOfScopeLines int      `json:"out_of_scope_lines"`
	InScopeLinePct  int      `json:"in_scope_line_pct"`
	HasDrift        bool     `json:"has_drift"`
}

// NormalizeScopePattern turns user-friendly folder inputs like "src/auth" or "src/auth/"
// into recursive folder globs ("src/auth/**"), while leaving explicit globs or filenames intact.
func NormalizeScopePattern(raw string) string {
	p := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(raw)), "./")
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return ""
	}
	if strings.ContainsAny(p, "*?") {
		return p
	}
	if strings.HasSuffix(p, "/") {
		return strings.TrimSuffix(p, "/") + "/**"
	}
	// If it looks like a folder (no dot in basename), match the folder recursively
	base := filepath.Base(p)
	if !strings.Contains(base, ".") {
		return p + "/**"
	}
	return p
}

// EvaluateScope checks changed files against declared folder scope(s).
func EvaluateScope(scopePaths, changedFiles []string) *ScopeReport {
	stats := make([]ScopedFileStat, 0, len(changedFiles))
	for _, f := range changedFiles {
		stats = append(stats, ScopedFileStat{Path: f})
	}
	return EvaluateScopeWithChurn(scopePaths, stats)
}

// EvaluateScopeWithChurn checks changed files and line churn against declared folder scope(s).
func EvaluateScopeWithChurn(scopePaths []string, files []ScopedFileStat) *ScopeReport {
	cleaned := cleanSlice(scopePaths)
	if len(cleaned) == 0 {
		return nil
	}
	norms := make([]string, 0, len(cleaned))
	for _, s := range cleaned {
		if n := NormalizeScopePattern(s); n != "" {
			norms = append(norms, n)
		}
	}
	inScope := make([]string, 0, len(files))
	outOfScope := make([]string, 0)
	inLines, outLines := 0, 0
	for _, f := range files {
		cf := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(f.Path)), "/")
		churn := f.Additions + f.Deletions
		matched := false
		for _, pat := range norms {
			if MatchPathPattern(pat, cf) {
				matched = true
				break
			}
		}
		if matched {
			inScope = append(inScope, cf)
			inLines += churn
		} else {
			outOfScope = append(outOfScope, cf)
			outLines += churn
		}
	}
	ratio := 1.0
	if len(files) > 0 {
		ratio = float64(len(inScope)) / float64(len(files))
	}
	linePct := int(ratio*100 + 0.5)
	if totalLines := inLines + outLines; totalLines > 0 {
		linePct = int(float64(inLines)/float64(totalLines)*100 + 0.5)
	}
	return &ScopeReport{
		ScopePaths:      cleaned,
		InScope:         inScope,
		OutOfScope:      outOfScope,
		TotalFiles:      len(files),
		InScopeRatio:    ratio,
		InScopeLines:    inLines,
		OutOfScopeLines: outLines,
		InScopeLinePct:  linePct,
		HasDrift:        len(outOfScope) > 0,
	}
}

func (s *Store) SetBranchScope(owner, name, branch string, scopePaths []string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := RepoKey(owner, name)
	if _, ok := s.state.Repos[key]; !ok {
		return nil, ErrNotFound
	}
	if s.state.BranchScopes[key] == nil {
		s.state.BranchScopes[key] = map[string][]string{}
	}
	cleaned := cleanSlice(scopePaths)
	if len(cleaned) == 0 {
		delete(s.state.BranchScopes[key], branch)
	} else {
		s.state.BranchScopes[key][branch] = cleaned
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return append([]string(nil), cleaned...), nil
}

func (s *Store) GetBranchScope(owner, name, branch string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.BranchScopes[RepoKey(owner, name)]
	if m == nil {
		return nil
	}
	return append([]string(nil), m[branch]...)
}

func (s *Store) ListBranchScopes(owner, name string) map[string][]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.state.BranchScopes[RepoKey(owner, name)]
	out := make(map[string][]string, len(m))
	for b, paths := range m {
		out[b] = append([]string(nil), paths...)
	}
	return out
}

func (s *Store) AddPRReview(owner, name string, number int, author, state, body string) (*PullRequest, error) {
	if state != "approved" && state != "changes_requested" {
		state = "commented"
	}
	return s.UpdatePR(owner, name, number, func(pr *PullRequest) {
		pr.Reviews = append(pr.Reviews, PRReview{
			ID:        newID("rev"),
			Author:    author,
			State:     state,
			Body:      body,
			CreatedAt: time.Now().UTC(),
		})
	})
}

func (s *Store) AddPRInlineComment(owner, name string, number int, author, path string, line int, body string) (*PullRequest, error) {
	return s.UpdatePR(owner, name, number, func(pr *PullRequest) {
		pr.InlineComments = append(pr.InlineComments, InlineComment{
			ID:        newID("ilc"),
			Author:    author,
			Path:      path,
			Line:      line,
			Body:      body,
			Resolved:  false,
			CreatedAt: time.Now().UTC(),
		})
	})
}

func (s *Store) SetPRInlineCommentResolved(owner, name string, number int, commentID string, resolved bool) (*PullRequest, error) {
	return s.UpdatePR(owner, name, number, func(pr *PullRequest) {
		for i := range pr.InlineComments {
			if pr.InlineComments[i].ID == commentID {
				pr.InlineComments[i].Resolved = resolved
				return
			}
		}
	})
}

func (s *Store) CreateRelease(rel *Release) (*Release, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Repos[rel.RepoKey]; !ok {
		return nil, ErrNotFound
	}
	if rel.ID == "" {
		rel.ID = newID("rel")
	}
	if rel.CreatedAt.IsZero() {
		rel.CreatedAt = time.Now().UTC()
	}
	cp := *rel
	s.state.Releases[rel.RepoKey] = append([]*Release{&cp}, s.state.Releases[rel.RepoKey]...)
	s.state.Repos[rel.RepoKey].UpdatedAt = rel.CreatedAt
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	out := cp
	return &out, nil
}

func (s *Store) ListReleases(owner, name string) []*Release {
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.state.Releases[RepoKey(owner, name)]
	out := make([]*Release, 0, len(src))
	for _, r := range src {
		cp := *r
		out = append(out, &cp)
	}
	return out
}

func (s *Store) AddCIRun(run *CIRun) (*CIRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Repos[run.RepoKey]; !ok {
		return nil, ErrNotFound
	}
	if run.ID == "" {
		run.ID = newID("ci")
	}
	if run.CreatedAt.IsZero() {
		run.CreatedAt = time.Now().UTC()
	}
	cp := *run
	list := append([]*CIRun{&cp}, s.state.CIRuns[run.RepoKey]...)
	if len(list) > 50 {
		list = list[:50]
	}
	s.state.CIRuns[run.RepoKey] = list
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	out := cp
	return &out, nil
}

func (s *Store) ListCIRuns(owner, name string, ref string) []*CIRun {
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.state.CIRuns[RepoKey(owner, name)]
	out := make([]*CIRun, 0, len(src))
	for _, r := range src {
		if ref != "" && r.Ref != ref {
			continue
		}
		cp := *r
		out = append(out, &cp)
	}
	return out
}

func (s *Store) RecordActivity(evType, repoKey, actor, summary, urlPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := &ActivityEvent{
		ID:        newID("act"),
		Type:      evType,
		RepoKey:   repoKey,
		Actor:     actor,
		Summary:   summary,
		URL:       urlPath,
		CreatedAt: time.Now().UTC(),
	}
	s.state.Activity = append([]*ActivityEvent{ev}, s.state.Activity...)
	if len(s.state.Activity) > 100 {
		s.state.Activity = s.state.Activity[:100]
	}
	_ = s.saveLocked()
}

func (s *Store) ListActivity(limit int) []*ActivityEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.state.Activity) {
		limit = len(s.state.Activity)
	}
	out := make([]*ActivityEvent, 0, limit)
	for i := 0; i < limit; i++ {
		cp := *s.state.Activity[i]
		out = append(out, &cp)
	}
	return out
}
