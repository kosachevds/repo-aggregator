package aggregator

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"
)

type RepoInfo struct {
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	URL           string `json:"html_url"`
	Description   string `json:"description"`
	Language      string `json:"language"`
	Stars         int    `json:"stargazers_count"`
	Forks         int    `json:"forks_count"`
	OpenIssues    int    `json:"open_issues_count"`
	DefaultBranch string `json:"default_branch"`
}

const envParallelLimit = "REPO_AGGREGATOR_PARALLEL_LIMIT"

func GetRepoInfo(ctx context.Context, urls ...string) ([]RepoInfo, error) {
	if len(urls) == 0 {
		return nil, nil
	}
	limit, err := parallelLimit()
	if err != nil {
		return nil, err
	}

	group, gCtx := errgroup.WithContext(ctx)
	group.SetLimit(limit)

	resultsCh := make(chan RepoInfo, len(urls))
	for _, u := range urls {
		group.Go(func() error {
			res, err := getGithubRepoInfo(gCtx, u)
			if err != nil {
				return fmt.Errorf("url %q: %w", u, err)
			}
			resultsCh <- res
			return nil
		})
	}

	err = group.Wait()
	if err != nil {
		return nil, err
	}

	results := make([]RepoInfo, 0, len(urls))
	for range urls {
		results = append(results, <-resultsCh)
	}

	return results, nil
}

func parallelLimit() (int, error) {
	value := strings.TrimSpace(os.Getenv(envParallelLimit))
	if value == "" {
		return max(runtime.NumCPU()/2, 1), nil
	}

	limit, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", envParallelLimit, err)
	}
	if limit < 1 {
		return 0, fmt.Errorf("%s must be greater than zero", envParallelLimit)
	}

	return limit, nil
}

func getGithubRepoInfo(ctx context.Context, repoURL string) (RepoInfo, error) {
	owner, repo, err := parseGitHubURL(repoURL)
	if err != nil {
		return RepoInfo{}, err
	}

	apiURL := fmt.Sprintf(
		"https://api.github.com/repos/%s/%s",
		url.PathEscape(owner),
		url.PathEscape(repo),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return RepoInfo{}, fmt.Errorf("create GitHub API request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return RepoInfo{}, fmt.Errorf("request GitHub API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		message := strings.TrimSpace(string(body))
		if message == "" {
			message = resp.Status
		}
		return RepoInfo{}, fmt.Errorf("GitHub API returned %s: %s", resp.Status, message)
	}

	var info RepoInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info); err != nil {
		return RepoInfo{}, fmt.Errorf("decode GitHub API response: %w", err)
	}

	return info, nil
}

func parseGitHubURL(repoURL string) (owner, repo string, err error) {
	parsed, err := url.Parse(repoURL)
	if err != nil {
		return "", "", fmt.Errorf("parse repository URL: %w", err)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", "", fmt.Errorf("unsupported repository URL scheme %q", parsed.Scheme)
	}
	if strings.EqualFold(parsed.Hostname(), "github.com") == false {
		return "", "", fmt.Errorf("unsupported repository host %q", parsed.Hostname())
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("expected GitHub URL in format https://github.com/owner/repository")
	}

	repo = strings.TrimSuffix(parts[1], ".git")
	if repo == "" {
		return "", "", fmt.Errorf("repository name is empty")
	}

	return parts[0], repo, nil
}
