package aggregator

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGetGithubRepoInfo(t *testing.T) {
	originalClient := http.DefaultClient
	http.DefaultClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != "https://api.github.com/repos/acme/widgets" {
				t.Fatalf("unexpected API URL: %s", req.URL)
			}
			if req.Header.Get("Accept") != "application/vnd.github+json" {
				t.Fatalf("unexpected Accept header: %q", req.Header.Get("Accept"))
			}
			if req.Header.Get("Authorization") != "Bearer test-token" {
				t.Fatalf("unexpected Authorization header: %q", req.Header.Get("Authorization"))
			}

			body := `{
				"name":"widgets",
				"full_name":"acme/widgets",
				"html_url":"https://github.com/acme/widgets",
				"description":"Widget service",
				"language":"Go",
				"stargazers_count":42,
				"forks_count":7,
				"open_issues_count":3,
				"default_branch":"main"
			}`

			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
				Request:    req,
			}, nil
		}),
	}
	t.Cleanup(func() {
		http.DefaultClient = originalClient
	})
	t.Setenv("GITHUB_TOKEN", "test-token")

	got, err := getGithubRepoInfo(context.Background(), "https://github.com/acme/widgets.git")
	if err != nil {
		t.Fatalf("getGithubRepoInfo() error = %v", err)
	}

	if got.FullName != "acme/widgets" {
		t.Errorf("FullName = %q, want %q", got.FullName, "acme/widgets")
	}
	if got.Language != "Go" {
		t.Errorf("Language = %q, want %q", got.Language, "Go")
	}
	if got.Stars != 42 {
		t.Errorf("Stars = %d, want %d", got.Stars, 42)
	}
	if got.DefaultBranch != "main" {
		t.Errorf("DefaultBranch = %q, want %q", got.DefaultBranch, "main")
	}
}

func TestParallelLimit(t *testing.T) {
	t.Run("from environment", func(t *testing.T) {
		t.Setenv("REPO_AGGREGATOR_PARALLEL_LIMIT", "5")

		limit, err := parallelLimit()
		if err != nil {
			t.Fatalf("parallelLimit() error = %v", err)
		}
		if limit != 5 {
			t.Errorf("parallelLimit() = %d, want 5", limit)
		}
	})

	t.Run("invalid value", func(t *testing.T) {
		t.Setenv("REPO_AGGREGATOR_PARALLEL_LIMIT", "zero")

		if _, err := parallelLimit(); err == nil {
			t.Fatal("parallelLimit() error = nil, want validation error")
		}
	})

	t.Run("zero value", func(t *testing.T) {
		t.Setenv("REPO_AGGREGATOR_PARALLEL_LIMIT", "0")

		if _, err := parallelLimit(); err == nil {
			t.Fatal("parallelLimit() error = nil, want validation error")
		}
	})
}

func TestParseGitHubURL(t *testing.T) {
	tests := []struct {
		name      string
		repoURL   string
		wantOwner string
		wantRepo  string
		wantErr   bool
	}{
		{name: "valid", repoURL: "https://github.com/acme/widgets.git", wantOwner: "acme", wantRepo: "widgets"},
		{name: "without git suffix", repoURL: "https://github.com/acme/widgets", wantOwner: "acme", wantRepo: "widgets"},
		{name: "unsupported host", repoURL: "https://gitlab.com/acme/widgets", wantErr: true},
		{name: "missing repository", repoURL: "https://github.com/acme", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner, repo, err := parseGitHubURL(tt.repoURL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseGitHubURL() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && (owner != tt.wantOwner || repo != tt.wantRepo) {
				t.Errorf("parseGitHubURL() = %q, %q; want %q, %q", owner, repo, tt.wantOwner, tt.wantRepo)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}
