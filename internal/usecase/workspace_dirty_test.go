package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/jonsampson/rivit/internal/domain"
)

type memoryDirtyGitOps struct {
	changes map[string]bool
	stashes map[string]bool
	err     error
}

func (m memoryDirtyGitOps) HasUncommittedChanges(_ context.Context, path string) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.changes[path], nil
}

func (m memoryDirtyGitOps) HasStashes(_ context.Context, path string) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	return m.stashes[path], nil
}

func TestWorkspaceDirtyExecute(t *testing.T) {
	t.Run("reports repositories with changes or stashes", func(t *testing.T) {
		store := &memoryConfigStore{config: domain.Config{Version: 1, Workspaces: map[string]domain.Workspace{
			"personal": {Path: "/ws", Repos: []domain.Repository{
				{URL: "git@github.com:org/changed.git"},
				{URL: "git@github.com:org/stashed.git"},
				{URL: "git@github.com:org/clean.git"},
			}},
		}}}
		paths := &memoryPathOps{exists: map[string]bool{
			"/ws/github.com/org/changed": true,
			"/ws/github.com/org/stashed": true,
			"/ws/github.com/org/clean":   true,
		}}
		git := memoryDirtyGitOps{
			changes: map[string]bool{"/ws/github.com/org/changed": true},
			stashes: map[string]bool{"/ws/github.com/org/stashed": true},
		}

		out, err := NewWorkspaceDirty(store, paths, git).Execute(context.Background(), WorkspaceDirtyInput{WorkspaceName: "personal"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(out.Dirty) != 2 || out.Skipped != 0 {
			t.Fatalf("unexpected output: %+v", out)
		}
		if out.Dirty[0].URL != "git@github.com:org/changed.git" || !out.Dirty[0].HasUncommittedChanges || out.Dirty[0].HasStashes {
			t.Fatalf("unexpected changed repo: %+v", out.Dirty[0])
		}
		if out.Dirty[1].URL != "git@github.com:org/stashed.git" || out.Dirty[1].HasUncommittedChanges || !out.Dirty[1].HasStashes {
			t.Fatalf("unexpected stashed repo: %+v", out.Dirty[1])
		}
	})

	t.Run("skips missing checkouts", func(t *testing.T) {
		store := &memoryConfigStore{config: domain.Config{Version: 1, Workspaces: map[string]domain.Workspace{
			"personal": {Path: "/ws", Repos: []domain.Repository{{URL: "git@github.com:org/missing.git"}}},
		}}}

		out, err := NewWorkspaceDirty(store, &memoryPathOps{exists: map[string]bool{}}, memoryDirtyGitOps{}).Execute(context.Background(), WorkspaceDirtyInput{WorkspaceName: "personal"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(out.Dirty) != 0 || out.Skipped != 1 {
			t.Fatalf("unexpected output: %+v", out)
		}
	})

	t.Run("validates required input", func(t *testing.T) {
		uc := NewWorkspaceDirty(&memoryConfigStore{}, &memoryPathOps{exists: map[string]bool{}}, memoryDirtyGitOps{})
		if _, err := uc.Execute(context.Background(), WorkspaceDirtyInput{WorkspaceName: " "}); !errors.Is(err, ErrDirtyWorkspaceNameRequired) {
			t.Fatalf("expected ErrDirtyWorkspaceNameRequired, got %v", err)
		}
	})

	t.Run("workspace missing", func(t *testing.T) {
		store := &memoryConfigStore{config: domain.Config{Version: 1, Workspaces: map[string]domain.Workspace{}}}
		_, err := NewWorkspaceDirty(store, &memoryPathOps{exists: map[string]bool{}}, memoryDirtyGitOps{}).Execute(context.Background(), WorkspaceDirtyInput{WorkspaceName: "personal"})
		if !errors.Is(err, ErrWorkspaceNotFound) {
			t.Fatalf("expected ErrWorkspaceNotFound, got %v", err)
		}
	})
}
