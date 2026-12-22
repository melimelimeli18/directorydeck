package github

import (
	"encoding/json"
	"errors"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadPRs(t *testing.T) {
	// Shape as printed by gh 2.106.
	var prs []PR
	require.NoError(t, json.Unmarshal([]byte(`[{"number":7,"title":"Add login","state":"OPEN","isDraft":true,
		"reviewDecision":"CHANGES_REQUESTED","url":"https://github.com/a/b/pull/7","author":{"login":"ada"},
		"updatedAt":"2026-12-21T22:09:49Z","headRefName":"login","baseRefName":"main","statusCheckRollup":[
		{"__typename":"CheckRun","name":"build","workflowName":"CI","status":"COMPLETED","conclusion":"SUCCESS"},
		{"__typename":"CheckRun","name":"lint","status":"COMPLETED","conclusion":"FAILURE"},
		{"__typename":"CheckRun","name":"e2e","status":"IN_PROGRESS","conclusion":""},
		{"__typename":"CheckRun","name":"label","status":"COMPLETED","conclusion":"SKIPPED"},
		{"__typename":"CheckRun","name":"old","status":"COMPLETED","conclusion":"CANCELLED"},
		{"__typename":"StatusContext","context":"deploy","state":"PENDING"},
		{"__typename":"StatusContext","context":"docs","state":"SUCCESS"}]}]`), &prs))
	require.Len(t, prs, 1)
	assert.Equal(t, "ada", prs[0].Author.Login)
	assert.Equal(t, []Check{
		{"CI / build", CheckPassed}, {"lint", CheckFailed}, {"e2e", CheckRunning}, {"label", CheckSkipped},
		{"old", CheckFailed}, {"deploy", CheckRunning}, {"docs", CheckPassed},
	}, prs[0].Checks)
	assert.Equal(t, 2, CountChecks(prs[0].Checks)[CheckFailed])
}

func TestClassify(t *testing.T) {
	failed := errors.New("exit status 1")
	assert.Equal(t, ErrNoCLI, classify(&exec.Error{Name: "gh", Err: exec.ErrNotFound}, ""))
	assert.Equal(t, ErrAuth, classify(failed, "To get started with GitHub CLI, please run:  gh auth login"))
	assert.Equal(t, ErrNotFound, classify(failed, "GraphQL: Could not resolve to a Repository with the name 'a/b'."))
	assert.Equal(t, ErrOffline, classify(failed, "error connecting to api.github.com"))
	assert.Equal(t, failed, classify(failed, "something else"))
}

func TestRepoOf(t *testing.T) {
	assert.Equal(t, "github.com/ada/app", RepoOf("https://github.com/ada/app"))
	assert.Empty(t, RepoOf("https://gitlab.com/ada/app"))
	assert.Empty(t, RepoOf(""))
}
