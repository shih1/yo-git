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

type PullRequest struct {
	Number      int       `json:"number"`
	RepoKey     string    `json:"repo_key"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	Author      string    `json:"author"`
	HeadBranch  string    `json:"head_branch"`
	BaseBranch  string    `json:"base_branch"`
	State       string    `json:"state"` // "open" | "closed" | "merged"
	Labels      []string  `json:"labels"`
	Comments    []Comment `json:"comments"`
	MergeCommit string    `json:"merge_commit,omitempty"`
	MergedBy    string    `json:"merged_by,omitempty"`
	MergedAt    *time.Time `json:"merged_at,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Token struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Owner     string    `json:"owner"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at"`
}

type stateFile struct {
	Repos        map[string]*Repo                 `json:"repos"`
	Issues       map[string]map[int]*Issue        `json:"issues"`
	PullRequests map[string]map[int]*PullRequest  `json:"pull_requests"`
	Tokens       []*Token                         `json:"tokens"`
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

func (s *Store) CreatePR(owner, name, title, body, author, head, base string, labels []string) (*PullRequest, error) {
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
	pr := &PullRequest{
		Number:     num,
		RepoKey:    key,
		Title:      title,
		Body:       body,
		Author:     author,
		HeadBranch: head,
		BaseBranch: base,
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

func (s *Store) CreateToken(owner, name string) (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw := make([]byte, 20)
	_, _ = rand.Read(raw)
	tok := &Token{
		ID:        newID("tok"),
		Name:      name,
		Owner:     owner,
		Value:     "yogit_" + hex.EncodeToString(raw),
		CreatedAt: time.Now().UTC(),
	}
	s.state.Tokens = append(s.state.Tokens, tok)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *tok
	return &cp, nil
}

func (s *Store) ListTokens() []*Token {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Token, 0, len(s.state.Tokens))
	for _, t := range s.state.Tokens {
		cp := *t
		if len(cp.Value) > 12 {
			cp.Value = cp.Value[:10] + "••••••••"
		}
		out = append(out, &cp)
	}
	return out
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
