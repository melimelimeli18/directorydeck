// Package github reads pull requests through the GitHub CLI (gh), so dk never
// handles a token itself.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Reasons why gh couldn't answer. Any other error is unexpected.
var (
	ErrNoCLI    = errors.New("gh is not installed")
	ErrAuth     = errors.New("gh is not signed in")
	ErrNotFound = errors.New("repository not found or no access")
	ErrOffline  = errors.New("GitHub can't be reached")
)

// PR is one pull request.
type PR struct {
	Number  int       `json:"number"`
	Title   string    `json:"title"`
	State   string    `json:"state"` // OPEN, CLOSED or MERGED
	IsDraft bool      `json:"isDraft"`
	Review  string    `json:"reviewDecision"` // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED or ""
	URL     string    `json:"url"`
	Head    string    `json:"headRefName"`
	Base    string    `json:"baseRefName"`
	Updated time.Time `json:"updatedAt"`
	Author  struct {
		Login string `json:"login"`
	} `json:"author"`
	Checks []Check `json:"statusCheckRollup"`
}

// Detail is what an opened pull request shows on top of PR.
type Detail struct {
	PR
	Body         string `json:"body"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	ChangedFiles int    `json:"changedFiles"`
	Mergeable    string `json:"mergeable"` // MERGEABLE, CONFLICTING or UNKNOWN
	Comments     []struct {
		ID string `json:"id"`
	} `json:"comments"`
	Reviews []struct {
		State  string `json:"state"`
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
	} `json:"latestReviews"`
}

// CheckState is the outcome of one check.
type CheckState int

const (
	CheckFailed CheckState = iota
	CheckRunning
	CheckPassed
	CheckSkipped
)

// Check is one CI check of a pull request.
type Check struct {
	Name  string
	State CheckState
}

// UnmarshalJSON reads both kinds GitHub has: check runs and commit statuses.
func (c *Check) UnmarshalJSON(b []byte) error {
	var raw struct {
		Name, WorkflowName, Status, Conclusion string // check run
		Context, State                         string // commit status
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	c.Name = raw.Name
	result := raw.Conclusion
	switch {
	case raw.Context != "":
		c.Name, result = raw.Context, raw.State
	case raw.Status != "COMPLETED":
		result = "PENDING"
	}
	if raw.WorkflowName != "" {
		c.Name = raw.WorkflowName + " / " + c.Name
	}
	switch result {
	case "SUCCESS", "NEUTRAL":
		c.State = CheckPassed
	case "SKIPPED":
		c.State = CheckSkipped
	case "PENDING", "EXPECTED", "STALE":
		c.State = CheckRunning
	default:
		c.State = CheckFailed // failure, error, timed out, cancelled, action required
	}
	return nil
}

// CountChecks counts checks by state.
func CountChecks(checks []Check) map[CheckState]int {
	n := map[CheckState]int{}
	for _, c := range checks {
		n[c.State]++
	}
	return n
}

// RepoOf returns "github.com/owner/repo" for the web page of a GitHub
// repository, and "" for other hosts.
func RepoOf(webURL string) string {
	u, err := url.Parse(webURL)
	if err != nil || !strings.Contains(u.Hostname(), "github") {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 {
		return ""
	}
	return u.Host + "/" + parts[0] + "/" + parts[1]
}

const listFields = "number,title,state,isDraft,reviewDecision,url,headRefName,baseRefName,updatedAt,author,statusCheckRollup"

// List returns the newest pull requests, open ones only unless all is set.
func List(ctx context.Context, repo string, all bool, limit int) ([]PR, error) {
	state := "open"
	if all {
		state = "all"
	}
	var prs []PR
	err := run(ctx, &prs, "pr", "list", "-R", repo, "--state", state, "--limit", strconv.Itoa(limit), "--json", listFields)
	return prs, err
}

// View returns one pull request, with failed checks first.
func View(ctx context.Context, repo string, number int) (Detail, error) {
	var d Detail
	err := run(ctx, &d, "pr", "view", strconv.Itoa(number), "-R", repo, "--json",
		listFields+",body,additions,deletions,changedFiles,mergeable,comments,latestReviews")
	sort.SliceStable(d.Checks, func(i, j int) bool { return d.Checks[i].State < d.Checks[j].State })
	return d, err
}

func run(ctx context.Context, into any, args ...string) error {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "NO_COLOR=1", "GH_NO_UPDATE_NOTIFIER=1")
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ErrOffline
		}
		return classify(err, stderr.String())
	}
	return json.Unmarshal(stdout.Bytes(), into)
}

// classify turns a gh failure into one of the reasons above.
func classify(err error, stderr string) error {
	var exit *exec.ExitError
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(strings.ToLower(stderr), w) {
				return true
			}
		}
		return false
	}
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return ErrNoCLI
	case errors.As(err, &exit) && exit.ExitCode() == 4, has("gh auth login", "http 401", "bad credentials"):
		return ErrAuth
	case has("could not resolve to a repository", "http 404"):
		return ErrNotFound
	case has("error connecting to", "no such host", "dial tcp", "timeout"):
		return ErrOffline
	}
	return err
}
