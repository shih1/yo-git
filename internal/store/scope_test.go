package store_test

import (
	"testing"

	"yo-git/internal/store"
)

func TestNormalizeScopePattern(t *testing.T) {
	cases := map[string]string{
		"src/auth":          "src/auth/**",
		"src/auth/":         "src/auth/**",
		"./src/auth/":       "src/auth/**",
		"/internal/store":   "internal/store/**",
		"README.md":         "README.md",
		"experiments/*.py":  "experiments/*.py",
		"src/evals/**":      "src/evals/**",
	}
	for in, want := range cases {
		if got := store.NormalizeScopePattern(in); got != want {
			t.Errorf("NormalizeScopePattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEvaluateScopeWithChurn(t *testing.T) {
	rep := store.EvaluateScopeWithChurn(
		[]string{"src/auth"},
		[]store.ScopedFileStat{
			{Path: "src/auth/login.go", Additions: 80, Deletions: 10},
			{Path: "src/auth/sub/jwt.go", Additions: 10, Deletions: 0},
			{Path: "infra/deploy.yml", Additions: 10, Deletions: 0},
		},
	)
	if rep == nil {
		t.Fatal("expected non-nil ScopeReport")
	}
	if !rep.HasDrift {
		t.Fatal("expected HasDrift = true")
	}
	if len(rep.InScope) != 2 || len(rep.OutOfScope) != 1 || rep.OutOfScope[0] != "infra/deploy.yml" {
		t.Fatalf("unexpected split: in=%v out=%v", rep.InScope, rep.OutOfScope)
	}
	// 100 in-scope lines out of 110 total lines = 91%
	if rep.InScopeLines != 100 || rep.OutOfScopeLines != 10 || rep.InScopeLinePct != 91 {
		t.Fatalf("unexpected churn metrics: in=%d out=%d pct=%d", rep.InScopeLines, rep.OutOfScopeLines, rep.InScopeLinePct)
	}

	if nilRep := store.EvaluateScope(nil, []string{"a.go"}); nilRep != nil {
		t.Fatalf("expected nil report when scope is empty, got %+v", nilRep)
	}
}
