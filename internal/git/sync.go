package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Reasons why a pull or push stopped. Any other error is unexpected.
var (
	ErrNoUpstream = errors.New("the branch follows no remote branch")
	ErrNoRemote   = errors.New("no remote to push to")
	ErrNoBranch   = errors.New("not on a branch with commits")
	ErrMoved      = errors.New("the branch changed since the preview")
	ErrBehind     = errors.New("the remote has commits this branch lacks")
	ErrRefused    = errors.New("the remote refused the push")
	ErrAccess     = errors.New("no access to the remote")
	ErrOffline    = errors.New("the remote can't be reached")
)

// syncListLimit caps the commits listed in a preview; the counts are exact.
const syncListLimit = 200

// SyncPlan is what a pull or push would do, worked out right after a fetch.
type SyncPlan struct {
	Branch string // local branch
	Remote string
	Target string // branch on the remote
	New    bool   // push only: the remote doesn't have the branch yet

	Ahead, Behind int      // commits only here, commits only on the remote
	Commits       []Commit // the commits that would move, newest first
	Overlap       []string // pull only: uncommitted files the pull would change

	head, tip string // exact commits the plan was made for
}

// TargetName is the remote branch as git writes it, e.g. "origin/main".
func (s SyncPlan) TargetName() string { return s.Remote + "/" + s.Target }

// Moving is how many commits the plan moves.
func (s SyncPlan) moving(pull bool) int {
	if pull {
		return s.Behind
	}
	return s.Ahead
}

// CanPull reports whether the pull only adds commits, without a merge.
func (s SyncPlan) CanPull() bool {
	return s.moving(true) > 0 && s.Ahead == 0 && len(s.Overlap) == 0
}

// CanPush reports whether the push only adds commits to the remote branch.
func (s SyncPlan) CanPush() bool { return s.Behind == 0 && (s.moving(false) > 0 || s.New) }

// PlanPull fetches and works out what a pull would bring in. Nothing in the
// working tree or the local branches changes.
func (p *ShellProvider) PlanPull(ctx context.Context) (SyncPlan, error) {
	plan, remotes, err := p.planBase(ctx)
	if err != nil {
		return plan, err
	}
	up, ok := remotes.Upstreams[plan.Branch]
	if !ok {
		return plan, ErrNoUpstream
	}
	plan.Remote, plan.Target = up.Remote, up.Branch
	if _, err := p.net(ctx, "fetch", plan.Remote); err != nil {
		return plan, err
	}
	if plan.tip = p.revision(ctx, "refs/remotes/"+plan.TargetName()); plan.tip == "" {
		return plan, ErrNoUpstream // deleted on the remote, or never fetched
	}
	if err := p.countBoth(ctx, &plan); err != nil {
		return plan, err
	}
	if plan.Commits, err = p.commits(ctx, plan.head+".."+plan.tip); err != nil {
		return plan, err
	}
	if plan.Behind > 0 && plan.Ahead == 0 {
		plan.Overlap, err = p.overlap(ctx, plan.head, plan.tip)
	}
	return plan, err
}

// PlanPush fetches and works out what a push would send. A branch is always
// pushed to the branch with the same name, even if it follows another one
// (a branch made from origin/main follows origin/main).
func (p *ShellProvider) PlanPush(ctx context.Context) (SyncPlan, error) {
	plan, remotes, err := p.planBase(ctx)
	if err != nil {
		return plan, err
	}
	if plan.Remote = remotes.PushRemote(plan.Branch); plan.Remote == "" {
		return plan, ErrNoRemote
	}
	plan.Target = plan.Branch
	if _, err := p.net(ctx, "fetch", plan.Remote); err != nil {
		return plan, err
	}
	plan.tip = p.revision(ctx, "refs/remotes/"+plan.TargetName())
	if plan.tip != "" {
		if err := p.countBoth(ctx, &plan); err != nil {
			return plan, err
		}
		plan.Commits, err = p.commits(ctx, plan.tip+".."+plan.head)
		return plan, err
	}

	plan.New = true
	unsent := []string{plan.head, "--not", "--remotes=" + plan.Remote}
	out, err := p.read(ctx, append([]string{"rev-list", "--count"}, unsent...)...)
	if err != nil {
		return plan, err
	}
	plan.Ahead, _ = strconv.Atoi(strings.TrimSpace(out))
	plan.Commits, err = p.commits(ctx, unsent...)
	return plan, err
}

// Pull moves the branch forward to the commit shown in the plan. It never
// merges, and git leaves everything as it was when it can't do it.
func (p *ShellProvider) Pull(plan SyncPlan) error {
	if !plan.CanPull() {
		return ErrMoved
	}
	p.mu.Lock() // changes the index and files: keep staging out
	defer p.mu.Unlock()
	// No timeout: stopping git halfway could leave files half updated.
	ctx := context.Background()
	if err := p.stillAt(ctx, plan); err != nil {
		return err
	}
	_, err := p.net(ctx, "merge", "--ff-only", "--no-overwrite-ignore", plan.tip)
	return err
}

// Push sends the commits shown in the plan. It never forces: if the remote
// moved in the meantime, the remote refuses and nothing changes.
func (p *ShellProvider) Push(ctx context.Context, plan SyncPlan) error {
	if !plan.CanPush() {
		return ErrMoved
	}
	if err := p.stillAt(ctx, plan); err != nil {
		return err
	}
	args := []string{"push"}
	if plan.New {
		args = append(args, "--set-upstream")
	}
	ref := "refs/heads/" + plan.Branch
	_, err := p.net(ctx, append(args, plan.Remote, ref+":"+ref)...)
	return err
}

// PushRemote is the remote a branch is pushed to, or "" without remotes.
func (r Remotes) PushRemote(branch string) string {
	for _, name := range []string{r.pushRemote[branch], r.pushDefault, r.Upstreams[branch].Remote} {
		if _, known := r.URLs[name]; known {
			return name
		}
	}
	if len(r.Names) == 0 {
		return ""
	}
	return r.Names[0] // origin, if there is one
}

func (p *ShellProvider) planBase(ctx context.Context) (SyncPlan, Remotes, error) {
	branch, err := p.read(ctx, "branch", "--show-current")
	if err != nil {
		return SyncPlan{}, Remotes{}, err
	}
	plan := SyncPlan{Branch: strings.TrimSpace(branch), head: p.revision(ctx, "HEAD")}
	if plan.Branch == "" || plan.head == "" {
		return plan, Remotes{}, ErrNoBranch
	}
	remotes, err := p.GetRemotes(ctx)
	return plan, remotes, err
}

// stillAt fails when the branch is not where it was when the plan was made,
// for example because an agent committed in another pane.
func (p *ShellProvider) stillAt(ctx context.Context, plan SyncPlan) error {
	branch, err := p.read(ctx, "branch", "--show-current")
	if err != nil {
		return err
	}
	if strings.TrimSpace(branch) != plan.Branch || p.revision(ctx, "HEAD") != plan.head {
		return ErrMoved
	}
	return nil
}

func (p *ShellProvider) countBoth(ctx context.Context, plan *SyncPlan) error {
	out, err := p.read(ctx, "rev-list", "--left-right", "--count", plan.head+"..."+plan.tip)
	if err != nil {
		return err
	}
	if n := strings.Fields(out); len(n) == 2 {
		plan.Ahead, _ = strconv.Atoi(n[0])
		plan.Behind, _ = strconv.Atoi(n[1])
		return nil
	}
	return errors.New("unexpected git rev-list output")
}

func (p *ShellProvider) commits(ctx context.Context, revs ...string) ([]Commit, error) {
	args := append([]string{"log", "--no-color", "--no-show-signature", "-n", strconv.Itoa(syncListLimit),
		"--format=" + commitFormat}, revs...)
	out, err := p.read(ctx, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	var list []Commit
	for _, l := range parseLog(out, syncListLimit).Lines {
		if l.Commit != nil {
			list = append(list, *l.Commit)
		}
	}
	return list, nil
}

// overlap lists files with uncommitted changes that differ between two commits.
func (p *ShellProvider) overlap(ctx context.Context, from, to string) ([]string, error) {
	changed, err := p.read(ctx, "diff", "--name-only", "--no-renames", "-z", from, to, "--")
	if err != nil {
		return nil, err
	}
	incoming := map[string]bool{}
	for _, f := range strings.Split(changed, "\x00") {
		incoming[f] = f != ""
	}
	status, err := p.read(ctx, "status", "--porcelain=v1", "--no-renames", "-z", "-uall")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range strings.Split(status, "\x00") {
		if len(entry) > 3 && incoming[entry[3:]] {
			files = append(files, entry[3:])
		}
	}
	return files, nil
}

// revision returns the commit a name points to, or "".
func (p *ShellProvider) revision(ctx context.Context, name string) string {
	out, err := p.read(ctx, "rev-parse", "--verify", "--quiet", name+"^{commit}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (p *ShellProvider) read(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = p.workDir
	out, err := cmd.Output()
	return string(out), err
}

// net runs a git command that may talk to a remote. It never asks for a
// password in the terminal, because dk is drawing there.
func (p *ShellProvider) net(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = p.workDir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	if ssh, _ := p.read(ctx, "config", "core.sshCommand"); ssh == "" && os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	cmd.WaitDelay = 2 * time.Second
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ErrOffline
		}
		return "", classifySync(err, stderr.String())
	}
	return out.String(), nil
}

// classifySync turns a git failure into one of the reasons above.
func classifySync(err error, stderr string) error {
	s := strings.ToLower(stderr)
	for _, c := range []struct {
		reason error
		words  []string
	}{
		{ErrBehind, []string{"(fetch first)", "(non-fast-forward)"}},
		{ErrRefused, []string{"[remote rejected]", "protected branch", "pre-receive hook declined"}},
		{ErrAccess, []string{"permission denied", "permission to", "authentication failed", "could not read username",
			"could not read password", "repository not found", "error: 403", "error: 401", "terminal prompts disabled",
			"host key verification failed", "does not appear to be a git repository"}},
		{ErrOffline, []string{"could not resolve host", "failed to connect", "couldn't connect", "timed out",
			"connection refused", "network is unreachable", "connection reset"}},
	} {
		for _, w := range c.words {
			if strings.Contains(s, w) {
				return c.reason
			}
		}
	}
	return err
}
