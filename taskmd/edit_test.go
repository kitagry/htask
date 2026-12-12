package taskmd_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/kitagry/htask/taskmd"
)

func TestAddRepo(t *testing.T) {
	const line = "- `new`: /src/new (branch: `b`, base: `main`)"
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "end of the section, above the blank line before the next heading",
			src:  "# t\n\n## Repos\n<!-- c -->\n- `a`: /src/a\n\n## Decisions\n- x\n",
			want: "# t\n\n## Repos\n<!-- c -->\n- `a`: /src/a\n" + line + "\n\n## Decisions\n- x\n",
		},
		{
			name: "blank lines inside the section stay where they are",
			src:  "## Repos\n- `a`: /src/a\n\n- `b`: /src/b\n\n\n## Done\n",
			want: "## Repos\n- `a`: /src/a\n\n- `b`: /src/b\n" + line + "\n\n\n## Done\n",
		},
		{
			name: "last section",
			src:  "## Goal\ng\n\n## Repos\n- `a`: /src/a\n\n",
			want: "## Goal\ng\n\n## Repos\n- `a`: /src/a\n" + line + "\n\n",
		},
		{
			name: "empty section",
			src:  "## Repos\n## Done\n",
			want: "## Repos\n" + line + "\n## Done\n",
		},
		{
			name: "no Repos section leaves the file as it is",
			src:  "## Goal\ng\n",
			want: "## Goal\ng\n",
		},
		{
			name: "missing final newline is added",
			src:  "## Repos\n- `a`: /src/a",
			want: "## Repos\n- `a`: /src/a\n" + line + "\n",
		},
		{
			name: "a heading that starts with Repos counts, as in the awk it replaced",
			src:  "## Repos (open)\n- `a`: /src/a\n",
			want: "## Repos (open)\n- `a`: /src/a\n" + line + "\n",
		},
		{
			name: "only ## headings end the section",
			src:  "## Repos\n- `a`: /src/a\n### sub\n- `b`: /src/b\n",
			want: "## Repos\n- `a`: /src/a\n### sub\n- `b`: /src/b\n" + line + "\n",
		},
		{
			name: "empty file",
			src:  "",
			want: "",
		},
		{
			name: "only the first Repos section gets the line",
			src:  "## Repos\n- `a`: /src/a\n## Repos notes\nn\n",
			want: "## Repos\n- `a`: /src/a\n" + line + "\n## Repos notes\nn\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, taskmd.AddRepo(tt.src, line)); diff != "" {
				t.Errorf("AddRepo mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestAddRepoKeepsBackslashes(t *testing.T) {
	// awk -v read "\t" as a tab; the line is now written as given.
	got := taskmd.AddRepo("## Repos\n", `- `+"`a`"+`: C:\tmp\new`)
	if want := "## Repos\n- `a`: C:\\tmp\\new\n"; got != want {
		t.Errorf("AddRepo = %q, want %q", got, want)
	}
}

func TestMoveToDone(t *testing.T) {
	tests := []struct {
		name  string
		src   string
		label string
		want  string
	}{
		{
			name:  "to the end of Done",
			src:   "## Repos\n- `a`: /src/a\n- `b`: /src/b\n\n## Done\n<!-- c -->\n- `old`: /src/old\n",
			label: "a",
			want:  "## Repos\n- `b`: /src/b\n\n## Done\n<!-- c -->\n- `old`: /src/old\n- `a`: /src/a\n",
		},
		{
			name:  "above the blank lines before the next heading",
			src:   "## Repos\n- `a`: /src/a\n\n## Done\n- `old`: /src/old\n\n\n## Notes\nn\n",
			label: "a",
			want:  "## Repos\n\n## Done\n- `old`: /src/old\n- `a`: /src/a\n\n\n## Notes\nn\n",
		},
		{
			name:  "Done before Repos",
			src:   "## Done\n- `old`: /src/old\n\n## Repos\n- `a`: /src/a\n",
			label: "a",
			want:  "## Done\n- `old`: /src/old\n- `a`: /src/a\n\n## Repos\n",
		},
		{
			name:  "empty Done right under its heading",
			src:   "## Repos\n- `a`: /src/a\n\n## Done\n\n",
			label: "a",
			want:  "## Repos\n\n## Done\n- `a`: /src/a\n\n",
		},
		{
			name:  "no Done is made at the end",
			src:   "## Repos\n- `a`: /src/a\n- `b`: /src/b\n",
			label: "a",
			want:  "## Repos\n- `b`: /src/b\n\n## Done\n- `a`: /src/a\n",
		},
		{
			name:  "no Done after trailing blank lines",
			src:   "## Repos\n- `a`: /src/a\n\n",
			label: "a",
			want:  "## Repos\n\n\n## Done\n- `a`: /src/a\n",
		},
		{
			name:  "only the first of two lines with the label moves",
			src:   "## Repos\n- `a`: first\n- `a`: second\n\n## Done\n",
			label: "a",
			want:  "## Repos\n- `a`: second\n\n## Done\n- `a`: first\n",
		},
		{
			name:  "the label must be followed by a colon",
			src:   "## Repos\n- `a-b`: /src/ab\n- `a`: /src/a\n## Done\n",
			label: "a",
			want:  "## Repos\n- `a-b`: /src/ab\n## Done\n- `a`: /src/a\n",
		},
		{
			name:  "a label with symbols is matched literally",
			src:   "## Repos\n- `bqls#671`: /src/bqls\n- `x.y*`: /src/x\n## Done\n",
			label: "x.y*",
			want:  "## Repos\n- `bqls#671`: /src/bqls\n## Done\n- `x.y*`: /src/x\n",
		},
		{
			name:  "unknown label leaves the file as it is",
			src:   "## Repos\n- `a`: /src/a\n",
			label: "zzz",
			want:  "## Repos\n- `a`: /src/a\n",
		},
		{
			name:  "the last heading that starts with Done is used, as in the awk it replaced",
			src:   "## Done\n- `x`: /src/x\n## Repos\n- `a`: /src/a\n## Done later\n- `y`: /src/y\n",
			label: "a",
			want:  "## Done\n- `x`: /src/x\n## Repos\n## Done later\n- `y`: /src/y\n- `a`: /src/a\n",
		},
		{
			name:  "the indented lines under the line move with it",
			src:   "## Repos\n- `a`: /src/a\n  - PR 1\n\t- note\n- `b`: /src/b\n  - PR 2\n## Done\n",
			label: "a",
			want:  "## Repos\n- `b`: /src/b\n  - PR 2\n## Done\n- `a`: /src/a\n  - PR 1\n\t- note\n",
		},
		{
			name:  "the indented lines end at a heading",
			src:   "## Repos\n- `a`: /src/a\n  - PR 1\n## Done\n- `old`: /src/old\n",
			label: "a",
			want:  "## Repos\n## Done\n- `old`: /src/old\n- `a`: /src/a\n  - PR 1\n",
		},
		{
			name:  "the indented lines end at a line that is not indented",
			src:   "## Repos\n- `a`: /src/a\n  - PR 1\nnot a detail\n## Done\n",
			label: "a",
			want:  "## Repos\nnot a detail\n## Done\n- `a`: /src/a\n  - PR 1\n",
		},
		{
			// As in Parse, indented lines after a blank line are still the
			// entry's; the blank lines after its last one are not.
			name:  "blank lines between indented lines move, those after them stay",
			src:   "## Repos\n- `a`: /src/a\n  - PR 1\n\n  - PR 2\n\n## Done\n",
			label: "a",
			want:  "## Repos\n\n## Done\n- `a`: /src/a\n  - PR 1\n\n  - PR 2\n",
		},
		{
			name:  "missing final newline is added",
			src:   "## Repos\n- `a`: /src/a\n## Done\n- `old`: /src/old",
			label: "a",
			want:  "## Repos\n## Done\n- `old`: /src/old\n- `a`: /src/a\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, taskmd.MoveToDone(tt.src, tt.label)); diff != "" {
				t.Errorf("MoveToDone mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResolveLabel(t *testing.T) {
	src := "## Repos\n" +
		"- `bqls#671`: /src/bqls\n" +
		"- `bqls-671`: /src/other\n" +
		"- `日本語`: /src/ja\n" +
		"- `plain`: /src/plain\n" +
		"## Done\n" +
		"- `old/x`: /src/old\n" +
		"- `no colon` /src/x\n"
	tests := []struct {
		name, want string
	}{
		{"plain", "plain"},
		// The first line that matches wins, whether by label or by dir name.
		{"bqls-671", "bqls#671"},
		{"bqls#671", "bqls#671"},
		{"---", "日本語"},
		{"old-x", "old/x"},
		{"no colon", "no colon"},
		{"unknown", "unknown"},
	}
	for _, tt := range tests {
		if got := taskmd.ResolveLabel(src, tt.name); got != tt.want {
			t.Errorf("ResolveLabel(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestDirName(t *testing.T) {
	tests := []struct {
		label, want string
	}{
		{"bqls#671", "bqls-671"},
		{"a.b_c-D9", "a.b_c-D9"},
		{"x/y z", "x-y-z"},
		{"日本語", "---"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := taskmd.DirName(tt.label); got != tt.want {
			t.Errorf("DirName(%q) = %q, want %q", tt.label, got, tt.want)
		}
	}
}

func TestClose(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "under created:",
			src:  "# t\ncreated: 2026-11-27\n\n## Goal\n",
			want: "# t\ncreated: 2026-11-27\nclosed: 2026-12-12\n\n## Goal\n",
		},
		{
			name: "under the title when there is no created:",
			src:  "# t\n\n## Goal\n",
			want: "# t\nclosed: 2026-12-12\n\n## Goal\n",
		},
		{
			name: "created: further down is not used",
			src:  "# t\n\ncreated: 2026-11-27\n",
			want: "# t\nclosed: 2026-12-12\n\ncreated: 2026-11-27\n",
		},
		{
			name: "a one-line file is left as it is",
			src:  "# t\n",
			want: "# t\n",
		},
		{
			name: "empty file",
			src:  "",
			want: "",
		},
		{
			name: "missing final newline is added",
			src:  "# t\ncreated: 2026-11-27",
			want: "# t\ncreated: 2026-11-27\nclosed: 2026-12-12\n",
		},
		{
			name: "an already closed task is left as it is",
			src:  "# t\ncreated: 2026-11-27\nclosed: 2026-12-01\n",
			want: "# t\ncreated: 2026-11-27\nclosed: 2026-12-01\n",
		},
		{
			name: "an already closed task without created: is left as it is",
			src:  "# t\nclosed: 2026-12-01\n",
			want: "# t\nclosed: 2026-12-01\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, taskmd.Close(tt.src, "2026-12-12")); diff != "" {
				t.Errorf("Close mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
