package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// logRepo creates an empty repository and returns a git runner for it.
func logRepo(t *testing.T) (string, func(args ...string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		base := []string{"-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "commit.gpgsign=false"}
		cmd := exec.Command("git", append(base, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	run("init", "-q", "-b", "main")
	return root, run
}

func TestGetLogEmptyRepo(t *testing.T) {
	root, _ := logRepo(t)
	log, err := NewShellProvider(root).GetLog(context.Background(), 10)
	require.NoError(t, err)
	assert.Zero(t, log.Count)
	assert.Empty(t, log.Lines)
}

func TestGetLogOutsideRepoIsAnError(t *testing.T) {
	_, err := NewShellProvider(t.TempDir()).GetLog(context.Background(), 10)
	assert.Error(t, err)
}

func TestGetLogAndCommit(t *testing.T) {
	root, run := logRepo(t)
	write := func(name, body string) {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(body), 0o644))
		run("add", name)
	}
	write("a.txt", "one\n")
	run("commit", "-qm", "first")
	run("checkout", "-qb", "feature")
	write("b.txt", "bee\n")
	run("commit", "-qm", "add b", "-m", "Because we need b.")
	run("checkout", "-q", "main")
	write("a.txt", "two\n")
	run("commit", "-qm", "change a")
	run("merge", "-q", "--no-ff", "-m", "merge feature", "feature")
	run("checkout", "-qb", "unmerged")
	write("c.txt", "sea\n")
	run("commit", "-qm", "only on another branch")
	run("checkout", "-q", "main")

	p := NewShellProvider(root)
	log, err := p.GetLog(context.Background(), 50)
	require.NoError(t, err)
	assert.False(t, log.Truncated)

	bySubject := map[string]*Commit{}
	connectors := 0
	for _, l := range log.Lines {
		if l.Commit == nil {
			connectors++
			continue
		}
		assert.Contains(t, l.Graph, "*")
		bySubject[l.Commit.Subject] = l.Commit
	}
	assert.Equal(t, 5, log.Count)
	assert.Len(t, bySubject, 5)
	assert.Positive(t, connectors, "branches are drawn")
	require.Contains(t, bySubject, "only on another branch")
	assert.Equal(t, []string{"HEAD -> main"}, bySubject["merge feature"].Refs)
	assert.Equal(t, "Ada", bySubject["first"].Author)
	assert.False(t, bySubject["first"].Time.IsZero())

	t.Run("limit", func(t *testing.T) {
		log, err := p.GetLog(context.Background(), 2)
		require.NoError(t, err)
		assert.Equal(t, 2, log.Count)
		assert.True(t, log.Truncated)
	})

	t.Run("commit detail", func(t *testing.T) {
		d, err := p.GetCommit(context.Background(), bySubject["add b"].Hash)
		require.NoError(t, err)
		assert.Equal(t, "add b\n\nBecause we need b.", d.Message)
		assert.Equal(t, "ada@example.com", d.Email)
		changes := strings.Join(d.Changes, "\n")
		assert.Contains(t, changes, "1 file changed")
		assert.NotEqual(t, "---", d.Changes[0])
		assert.Contains(t, changes, "+bee")
	})

	t.Run("a merge shows what it brought in", func(t *testing.T) {
		d, err := p.GetCommit(context.Background(), bySubject["merge feature"].Hash)
		require.NoError(t, err)
		assert.Len(t, d.Parents, 2)
		changes := strings.Join(d.Changes, "\n")
		assert.Contains(t, changes, "+bee")
		assert.NotContains(t, changes, "+two")
	})

	t.Run("a huge commit is cut and says so", func(t *testing.T) {
		write("big.txt", strings.Repeat("0123456789abcdef\n", maxCommitBytes/16))
		run("commit", "-qm", "big")
		d, err := p.GetCommit(context.Background(), "HEAD")
		require.NoError(t, err)
		assert.True(t, d.Truncated)
		assert.Equal(t, "big", d.Message)
	})

	t.Run("unknown commit is an error", func(t *testing.T) {
		_, err := p.GetCommit(context.Background(), strings.Repeat("0", 40))
		assert.Error(t, err)
	})
}
