package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syncRepos makes a bare remote with two clones. git and write work in the
// clone given by name.
func syncRepos(t *testing.T) (dir func(string) string, git func(where string, args ...string) string, write func(where, name, body string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	dir = func(name string) string { return filepath.Join(root, name) }
	git = func(where string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Ada", "-c", "user.email=ada@example.com",
			"-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = dir(where)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	write = func(where, name, body string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir(where), name), []byte(body), 0o644))
	}
	git("", "init", "-q", "--bare", "-b", "main", "remote.git")
	git("", "clone", "-q", "remote.git", "me")
	git("me", "checkout", "-q", "-b", "main")
	write("me", "a.txt", "one\n")
	git("me", "add", "a.txt")
	git("me", "commit", "-qm", "first")
	git("me", "push", "-q", "-u", "origin", "main")
	git("", "clone", "-q", "remote.git", "other")
	return dir, git, write
}

func TestPull(t *testing.T) {
	t.Parallel()
	dir, git, write := syncRepos(t)
	p, ctx := NewShellProvider(dir("me")), context.Background()

	plan, err := p.PlanPull(ctx)
	require.NoError(t, err)
	assert.False(t, plan.CanPull(), "nothing new")

	write("other", "a.txt", "two\n")
	git("other", "commit", "-qam", "change a")
	git("other", "push", "-q")
	before := git("me", "rev-parse", "HEAD")

	// An uncommitted change to the same file blocks the pull.
	write("me", "a.txt", "mine\n")
	plan, err = p.PlanPull(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt"}, plan.Overlap)
	assert.False(t, plan.CanPull())
	assert.ErrorIs(t, p.Pull(plan), ErrMoved)
	assert.Equal(t, before, git("me", "rev-parse", "HEAD"))

	// An unrelated one doesn't, and survives.
	git("me", "checkout", "-q", "a.txt")
	write("me", "notes.txt", "keep me")
	plan, err = p.PlanPull(ctx)
	require.NoError(t, err)
	require.True(t, plan.CanPull())
	assert.Equal(t, "origin/main", plan.TargetName())
	assert.Equal(t, "change a", plan.Commits[0].Subject)
	assert.Equal(t, before, git("me", "rev-parse", "HEAD"), "the preview changes nothing")
	require.NoError(t, p.Pull(plan))
	assert.Equal(t, git("other", "rev-parse", "HEAD"), git("me", "rev-parse", "HEAD"))
	assert.FileExists(t, filepath.Join(dir("me"), "notes.txt"))

	// Both sides moved: no merge behind the user's back.
	write("other", "a.txt", "three\n")
	git("other", "commit", "-qam", "again")
	git("other", "push", "-q")
	plan, err = p.PlanPull(ctx)
	require.NoError(t, err)
	stale := plan
	git("me", "commit", "-q", "--allow-empty", "-m", "local")
	assert.ErrorIs(t, p.Pull(stale), ErrMoved, "a commit made after the preview stops the pull")
	plan, err = p.PlanPull(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, plan.Ahead)
	assert.Equal(t, 1, plan.Behind)
	assert.False(t, plan.CanPull())
}

func TestPush(t *testing.T) {
	t.Parallel()
	dir, git, _ := syncRepos(t)
	p, ctx := NewShellProvider(dir("me")), context.Background()

	plan, err := p.PlanPush(ctx)
	require.NoError(t, err)
	assert.False(t, plan.CanPush(), "nothing to push")

	git("me", "commit", "-q", "--allow-empty", "-m", "mine")
	plan, err = p.PlanPush(ctx)
	require.NoError(t, err)
	require.True(t, plan.CanPush())
	assert.False(t, plan.New)
	require.Len(t, plan.Commits, 1)
	assert.Equal(t, "mine", plan.Commits[0].Subject)
	assert.NotEqual(t, git("me", "rev-parse", "HEAD"), git("remote.git", "rev-parse", "main"), "the preview sends nothing")
	require.NoError(t, p.Push(ctx, plan))
	assert.Equal(t, git("me", "rev-parse", "HEAD"), git("remote.git", "rev-parse", "main"))

	// The remote moves after the preview: refused, never forced.
	git("other", "pull", "-q")
	git("me", "commit", "-q", "--allow-empty", "-m", "mine 2")
	plan, err = p.PlanPush(ctx)
	require.NoError(t, err)
	git("other", "commit", "-q", "--allow-empty", "-m", "theirs")
	git("other", "push", "-q")
	assert.ErrorIs(t, p.Push(ctx, plan), ErrBehind)
	assert.Equal(t, git("other", "rev-parse", "HEAD"), git("remote.git", "rev-parse", "main"))
	plan, err = p.PlanPush(ctx)
	require.NoError(t, err)
	assert.False(t, plan.CanPush())
	assert.Equal(t, 1, plan.Behind)
}

func TestPushNewBranch(t *testing.T) {
	t.Parallel()
	dir, git, _ := syncRepos(t)
	p, ctx := NewShellProvider(dir("me")), context.Background()

	// Follows origin/main, but must not be pushed to main.
	git("me", "checkout", "-q", "-b", "feature", "origin/main")
	git("me", "commit", "-q", "--allow-empty", "-m", "work")
	main := git("remote.git", "rev-parse", "main")
	plan, err := p.PlanPush(ctx)
	require.NoError(t, err)
	assert.True(t, plan.New)
	assert.Equal(t, "origin/feature", plan.TargetName())
	assert.Equal(t, 1, plan.Ahead)
	require.NoError(t, p.Push(ctx, plan))
	assert.Equal(t, main, git("remote.git", "rev-parse", "main"))
	assert.Equal(t, git("me", "rev-parse", "HEAD"), git("remote.git", "rev-parse", "feature"))
	assert.Equal(t, "origin/feature", git("me", "rev-parse", "--abbrev-ref", "@{upstream}"))
}

func TestSyncProblems(t *testing.T) {
	t.Parallel()
	root, run := logRepo(t)
	p, ctx := NewShellProvider(root), context.Background()
	_, err := p.PlanPush(ctx)
	assert.ErrorIs(t, err, ErrNoBranch, "no commits yet")
	run("commit", "-q", "--allow-empty", "-m", "one")
	_, err = p.PlanPush(ctx)
	assert.ErrorIs(t, err, ErrNoRemote)
	_, err = p.PlanPull(ctx)
	assert.ErrorIs(t, err, ErrNoUpstream)
	run("remote", "add", "origin", filepath.Join(root, "missing.git"))
	_, err = p.PlanPush(ctx)
	assert.ErrorIs(t, err, ErrAccess)

	failed := errors.New("exit status 128")
	assert.Equal(t, ErrOffline, classifySync(failed, "fatal: unable to access 'https://x/': Could not resolve host: x"))
	assert.Equal(t, ErrAccess, classifySync(failed, "fatal: could not read Username for 'https://x': terminal prompts disabled"))
	assert.Equal(t, ErrRefused, classifySync(failed, " ! [remote rejected] main -> main (protected branch hook declined)"))
	assert.Equal(t, failed, classifySync(failed, "something else"))
}
