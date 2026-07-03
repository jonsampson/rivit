package usecase

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jonsampson/rivit/internal/domain"
)

var ErrDirtyWorkspaceNameRequired = errors.New("workspace name is required")

type dirtyConfigReader interface {
	Load(context.Context) (domain.Config, error)
}

type dirtyPathOps interface {
	PathExists(context.Context, string) (bool, error)
}

type dirtyGitOps interface {
	HasUncommittedChanges(context.Context, string) (bool, error)
	HasStashes(context.Context, string) (bool, error)
}

type WorkspaceDirtyInput struct {
	WorkspaceName string
}

type WorkspaceDirtyOutput struct {
	Dirty   []DirtyRepository
	Skipped int
}

type DirtyRepository struct {
	Workspace             string
	URL                   string
	Path                  string
	HasUncommittedChanges bool
	HasStashes            bool
}

type WorkspaceDirty struct {
	store dirtyConfigReader
	paths dirtyPathOps
	git   dirtyGitOps
}

func NewWorkspaceDirty(store dirtyConfigReader, paths dirtyPathOps, git dirtyGitOps) WorkspaceDirty {
	return WorkspaceDirty{store: store, paths: paths, git: git}
}

func (u WorkspaceDirty) Execute(ctx context.Context, input WorkspaceDirtyInput) (WorkspaceDirtyOutput, error) {
	workspaceName := strings.TrimSpace(input.WorkspaceName)
	if workspaceName == "" {
		return WorkspaceDirtyOutput{}, ErrDirtyWorkspaceNameRequired
	}

	cfg, err := u.store.Load(ctx)
	if err != nil {
		return WorkspaceDirtyOutput{}, fmt.Errorf("load config: %w", err)
	}

	ws, ok := cfg.Workspaces[workspaceName]
	if !ok {
		return WorkspaceDirtyOutput{}, fmt.Errorf("%w: %s", ErrWorkspaceNotFound, workspaceName)
	}

	out := WorkspaceDirtyOutput{}
	seen := map[string]string{}
	for _, repo := range ws.Repos {
		checkoutPath, err := domain.CheckoutPathFromRemoteURL(repo.URL)
		if err != nil {
			return WorkspaceDirtyOutput{}, err
		}
		repoPath := filepath.Join(ws.Path, checkoutPath)
		if existing, ok := seen[repoPath]; ok {
			return WorkspaceDirtyOutput{}, RepositoryPathCollisionError{Path: repoPath, URLs: []string{existing, repo.URL}}
		}
		seen[repoPath] = repo.URL

		exists, err := u.paths.PathExists(ctx, repoPath)
		if err != nil {
			return WorkspaceDirtyOutput{}, fmt.Errorf("check repository path: %w", err)
		}
		if !exists {
			out.Skipped++
			continue
		}

		hasChanges, err := u.git.HasUncommittedChanges(ctx, repoPath)
		if err != nil {
			return WorkspaceDirtyOutput{}, fmt.Errorf("check uncommitted changes: %w", err)
		}
		hasStashes, err := u.git.HasStashes(ctx, repoPath)
		if err != nil {
			return WorkspaceDirtyOutput{}, fmt.Errorf("check stashes: %w", err)
		}
		if hasChanges || hasStashes {
			out.Dirty = append(out.Dirty, DirtyRepository{
				Workspace:             workspaceName,
				URL:                   repo.URL,
				Path:                  repoPath,
				HasUncommittedChanges: hasChanges,
				HasStashes:            hasStashes,
			})
		}
	}

	sort.Slice(out.Dirty, func(i, j int) bool {
		return out.Dirty[i].URL < out.Dirty[j].URL
	})
	return out, nil
}
