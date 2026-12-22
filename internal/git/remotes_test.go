package git

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/ada/app.git":            "https://github.com/ada/app",
		"https://ada:secret@github.com/ada/app.git": "https://github.com/ada/app",
		"git@github.com:ada/app.git":                "https://github.com/ada/app",
		"ssh://git@github.com:22/ada/app.git":       "https://github.com/ada/app",
		"https://git.example.com:8443/ada/app":      "https://git.example.com:8443/ada/app",
		`C:\repos\app.git`:                          "",
		"C:/repos/app.git":                          "",
		"/srv/git/app.git":                          "",
		"../app":                                    "",
		"file:///srv/git/app.git":                   "",
		"":                                          "",
	} {
		assert.Equal(t, want, WebURL(in), in)
	}
	assert.Equal(t, "https://gitlab.com/a/b/-/commit/abc", commitURL("git@gitlab.com:a/b.git", "abc"))
	assert.Equal(t, "https://bitbucket.org/a/b/commits/abc", commitURL("git@bitbucket.org:a/b.git", "abc"))
}

func TestGetRemotes(t *testing.T) {
	root, run := logRepo(t)
	p := NewShellProvider(root)

	r, err := p.GetRemotes(context.Background())
	require.NoError(t, err)
	assert.Empty(t, r.Names)

	run("remote", "add", "fork.x", "https://github.com/eve/app.git")
	run("remote", "add", "origin", "https://github.com/ada/app.git")
	run("config", "branch.feat/a.b.remote", "origin")
	run("config", "branch.feat/a.b.merge", "refs/heads/main")
	run("config", "branch.local.remote", ".")
	run("config", "branch.local.merge", "refs/heads/main")
	r, err = p.GetRemotes(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"origin", "fork.x"}, r.Names)
	assert.Equal(t, map[string]Upstream{"feat/a.b": {"origin", "main"}}, r.Upstreams)
}

func TestUnpushedAndCommitLink(t *testing.T) {
	root, run := logRepo(t)
	p := NewShellProvider(root)
	ctx := context.Background()
	hash := func(rev string) string {
		cmd := exec.Command("git", "rev-parse", rev)
		cmd.Dir = root
		out, err := cmd.Output()
		require.NoError(t, err)
		return strings.TrimSpace(string(out))
	}

	run("commit", "-q", "--allow-empty", "-m", "one")
	log, err := p.GetLog(ctx, 10)
	require.NoError(t, err)
	assert.False(t, log.HasRemote)
	assert.False(t, log.Lines[0].Commit.Unpushed, "without a remote nothing is waiting to be pushed")

	run("remote", "add", "origin", "https://github.com/ada/app.git")
	run("update-ref", "refs/remotes/origin/main", "HEAD") // as after a push
	run("commit", "-q", "--allow-empty", "-m", "two")
	log, err = p.GetLog(ctx, 10)
	require.NoError(t, err)
	assert.True(t, log.HasRemote)
	assert.Equal(t, 1, log.Unpushed)
	assert.True(t, log.Lines[0].Commit.Unpushed)
	assert.False(t, log.Lines[1].Commit.Unpushed)

	link, err := p.CommitLink(ctx, hash("HEAD~1"))
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/ada/app/commit/"+hash("HEAD~1"), link)
	link, err = p.CommitLink(ctx, hash("HEAD"))
	require.NoError(t, err)
	assert.Empty(t, link)
}
