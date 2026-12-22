package git

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Commit is one commit in the history.
type Commit struct {
	Hash    string
	Short   string
	Author  string
	Time    time.Time
	Refs    []string // as git prints them: "HEAD -> main", "origin/main", "tag: v1"
	Subject string

	Unpushed bool // no remote has it, as far as the last fetch or push knows
}

// GraphLine is one line of the commit graph. Lines that only connect
// branches have no commit.
type GraphLine struct {
	Graph  string
	Commit *Commit
}

// Log is the commit graph, newest first.
type Log struct {
	Lines     []GraphLine
	Count     int  // number of commits in Lines
	Truncated bool // there are older commits that are not in Lines
	HasRemote bool // the repository has a remote to push to
	Unpushed  int  // number of commits in Lines that no remote has
}

// CommitDetail is everything shown when a commit is opened.
type CommitDetail struct {
	Hash      string
	Author    string
	Email     string
	Time      time.Time
	Refs      []string
	Parents   []string
	Message   string
	Changes   []string // file summary, then the patch
	Truncated bool     // the patch was cut because it is very large
}

const (
	fieldSep  = "\x1f"
	commitSep = "\x1e"

	// commitFormat is read by parseLog.
	commitFormat = "%x1e%H%x1f%h%x1f%an%x1f%aI%x1f%D%x1f%s"

	// maxCommitBytes caps how much of one commit is read.
	maxCommitBytes = 1 << 20
)

// GetLog returns the newest commits of all branches, with git's own graph.
// A repository without commits gives an empty Log and no error.
func (p *ShellProvider) GetLog(ctx context.Context, limit int) (Log, error) {
	// Read-only and without optional locks, so it doesn't need p.mu:
	// a slow log must not hold up staging or the status refresh.
	args := []string{
		"--no-optional-locks", "log", "--graph", "--no-color", "--no-show-signature",
		"--format=" + commitFormat,
		// One extra commit tells us whether there are more.
		"-n", strconv.Itoa(limit + 1),
		"--branches", "--tags", "--remotes",
	}
	head := exec.CommandContext(ctx, "git", "rev-parse", "--verify", "--quiet", "HEAD")
	head.Dir = p.workDir
	hasHead := head.Run() == nil
	if hasHead {
		args = append(args, "HEAD") // also covers a detached HEAD
	}
	args = append(args, "--")

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = p.workDir
	out, err := cmd.Output()
	if err != nil {
		return Log{}, err
	}
	log := parseLog(string(out), limit)

	remotes, err := p.GetRemotes(ctx)
	if err != nil {
		return Log{}, err
	}
	if log.HasRemote = len(remotes.Names) > 0; !log.HasRemote {
		return log, nil
	}
	unpushed, err := p.unpushed(ctx, hasHead)
	if err != nil {
		return Log{}, err
	}
	for _, l := range log.Lines {
		if l.Commit != nil && unpushed[l.Commit.Hash] {
			l.Commit.Unpushed = true
			log.Unpushed++
		}
	}
	return log, nil
}

func parseLog(out string, limit int) Log {
	var log Log
	for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		graph, rest, isCommit := strings.Cut(line, commitSep)
		if !isCommit {
			if strings.TrimSpace(graph) != "" {
				log.Lines = append(log.Lines, GraphLine{Graph: strings.TrimRight(graph, " ")})
			}
			continue
		}
		f := strings.SplitN(rest, fieldSep, 6)
		if len(f) < 6 {
			continue
		}
		if log.Count == limit {
			log.Truncated = true
			break
		}
		when, _ := time.Parse(time.RFC3339, f[3])
		log.Count++
		log.Lines = append(log.Lines, GraphLine{
			Graph: strings.TrimRight(graph, " "),
			Commit: &Commit{
				Hash: f[0], Short: f[1], Author: f[2], Time: when,
				Refs: parseRefs(f[4]), Subject: f[5],
			},
		})
	}
	return log
}

// parseRefs splits git's ref list. origin/HEAD is only an alias of the
// default branch, so it is left out.
func parseRefs(s string) []string {
	var refs []string
	for _, r := range strings.Split(s, ", ") {
		if r != "" && !strings.HasSuffix(r, "/HEAD") {
			refs = append(refs, r)
		}
	}
	return refs
}

// GetCommit returns one commit with its message, file summary and patch.
// A merge is compared with its first parent: what the merge brought in.
func (p *ShellProvider) GetCommit(ctx context.Context, hash string) (CommitDetail, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "-c", "core.quotepath=off",
		"show", "--no-color", "--no-show-signature", "--no-ext-diff", "--no-textconv",
		"-m", "--first-parent", "--stat=100", "--patch",
		"--format="+strings.Join([]string{"%H", "%an", "%ae", "%aI", "%D", "%P", "%B"}, "%x1f")+"%x1e",
		hash, "--")
	cmd.Dir = p.workDir
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return CommitDetail{}, err
	}
	if err := cmd.Start(); err != nil {
		return CommitDetail{}, err
	}

	out, readErr := io.ReadAll(io.LimitReader(stdout, maxCommitBytes+1))
	truncated := len(out) > maxCommitBytes
	if truncated {
		out = out[:maxCommitBytes]
		cancel() // enough: stop git instead of reading the rest
	}
	waitErr := cmd.Wait()
	if !truncated {
		if err := errors.Join(readErr, waitErr); err != nil {
			return CommitDetail{}, err
		}
	}
	return parseCommit(string(out), truncated)
}

func parseCommit(out string, truncated bool) (CommitDetail, error) {
	header, changes, ok := strings.Cut(out, commitSep)
	f := strings.SplitN(header, fieldSep, 7)
	if !ok || len(f) < 7 {
		return CommitDetail{}, errors.New("unexpected git show output")
	}
	when, _ := time.Parse(time.RFC3339, f[3])
	d := CommitDetail{
		Hash: f[0], Author: f[1], Email: f[2], Time: when,
		Refs: parseRefs(f[4]), Parents: strings.Fields(f[5]),
		Message:   strings.TrimSpace(strings.ReplaceAll(f[6], "\r\n", "\n")),
		Truncated: truncated,
	}
	// git prints "---" between the message and the file summary.
	changes = strings.TrimPrefix(strings.TrimLeft(changes, "\r\n"), "---\n")
	if changes = strings.Trim(changes, "\r\n"); changes != "" {
		d.Changes = strings.Split(changes, "\n")
	}
	return d, nil
}
