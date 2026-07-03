package domain

import "testing"

func TestRepoIDFromRemoteURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "github ssh", in: "git@github.com:jonsampson/rivit.git", want: "github.com/jonsampson/rivit"},
		{name: "github https", in: "https://github.com/jonsampson/rivit.git", want: "github.com/jonsampson/rivit"},
		{name: "github ssh url", in: "ssh://git@github.com/jonsampson/rivit.git", want: "github.com/jonsampson/rivit"},
		{name: "arbitrary ssh user", in: "deploy@github.com:jonsampson/rivit.git", want: "github.com/jonsampson/rivit"},
		{name: "drops ssh url port", in: "ssh://deploy@gitlab.ncci.com:2222/JS004/infra-shell.git", want: "gitlab.ncci.com/JS004/infra-shell"},
		{name: "lowercases host", in: "https://GitHub.com/jonsampson/rivit.git", want: "github.com/jonsampson/rivit"},
		{name: "azure https", in: "https://dev.azure.com/org/project/_git/repo", want: "dev.azure.com/org/project/repo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RepoIDFromRemoteURL(tt.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckoutPathFromRemoteURL(t *testing.T) {
	got, err := CheckoutPathFromRemoteURL("ssh://git@gitlab.ncci.com:2222/JS004/infra:shell.git")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "gitlab.ncci.com/JS004/infra_shell" {
		t.Fatalf("got %q", got)
	}
}

func TestSecretSourceFromRemoteURL(t *testing.T) {
	got, err := SecretSourceFromRemoteURL("ssh://git@gitlab.ncci.com:2222/JS004/infra-shell.git", ".env")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "gitlab.ncci.com/JS004/infra-shell/.env.sops" {
		t.Fatalf("got %q", got)
	}
}

func TestRepoIDFromRemoteURLInvalid(t *testing.T) {
	inputs := []string{
		"git@github.com",
		"://not-a-url",
		"https://github.com",
	}

	for _, in := range inputs {
		t.Run(in, func(t *testing.T) {
			if _, err := RepoIDFromRemoteURL(in); err == nil {
				t.Fatalf("expected error for %q", in)
			}
		})
	}
}
