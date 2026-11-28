package taskmd_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/kitagry/htask/taskmd"
)

func TestParse(t *testing.T) {
	src := "# demo\n" +
		"created: 2026-11-29\n" +
		"\n" +
		"## Goal\n" +
		"Compare with ~/go/src/github.com/example/other first.\n" +
		"\n" +
		"## Repos\n" +
		"<!-- task-add-repo.sh appends here -->\n" +
		"- `fix`: /home/me/go/src/github.com/example/widget (branch: `x`, base: `main`) — see /home/me/go/src/github.com/example/other\n" +
		"  - 状態: review\n" +
		"- `notes`: a directory that is not a repo\n" +
		"\n" +
		"## Repos extra\n" +
		"- `no`: /home/me/go/src/github.com/example/no\n" +
		"\n" +
		"## Done\n" +
		"- `old`: ~/go/src/github.com/example/gadget (branch: `y`, base: `main`)\n"
	want := taskmd.TaskMD{
		Repos: []taskmd.Entry{
			{
				Label:   "fix",
				Path:    "/home/me/go/src/github.com/example/widget",
				Text:    "/home/me/go/src/github.com/example/widget (branch: `x`, base: `main`) — see /home/me/go/src/github.com/example/other",
				Details: []string{"状態: review"},
			},
			{Label: "notes", Text: "a directory that is not a repo"},
		},
		Done: []taskmd.Entry{
			{Label: "old", Path: "~/go/src/github.com/example/gadget", Text: "~/go/src/github.com/example/gadget (branch: `y`, base: `main`)"},
		},
	}
	if diff := cmp.Diff(want, taskmd.Parse(src)); diff != "" {
		t.Errorf("Parse mismatch (-want +got):\n%s", diff)
	}
}

func TestEntryGitHubRepo(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/home/me/go/src/github.com/example/widget", "example/widget"},
		{"~/go/src/github.com/example/widget.nvim", "example/widget.nvim"},
		// A directory under a repo is not the repo: a worktree's place may be
		// named after one.
		{"/home/me/go/src/github.com/example/widget/sub/dir", ""},
		{"/home/me/go/src/github.com/goccy/wasmify-wt/feature/status-value-elements", ""},
		{"/srv/ghq/github.com/example/widget/", "example/widget"},
		{"github.com/example/widget", "example/widget"},
		{"/home/me/notgithub.com/example/widget", ""},
		{"~/go/src/github.com/example/widget,", "example/widget"},
		{"~/go/src/github.com/example/widget（branch:", "example/widget"},
		{"/home/me/tasks/notes", ""},
		{"/home/me/go/src/gitlab.com/example/widget", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := (taskmd.Entry{Path: tt.path}).GitHubRepo(); got != tt.want {
			t.Errorf("GitHubRepo(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}
