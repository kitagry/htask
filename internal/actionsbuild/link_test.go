package actionsbuild

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/kitagry/htask/ghref"
)

func TestLinkRefs(t *testing.T) {
	repoMap := map[string]string{"widget": "example/widget", "gadget": "other/gadget"}
	isTask := func(name string) bool { return name == "t" || name == "widget-task" }
	tests := []struct {
		name        string
		lines       []string
		defaultRepo string
		want        []string
	}{
		{
			name:        "PR #N uses the default repo and drops the word",
			lines:       []string{"- **🟠 t#1 merge PR #710?**"},
			defaultRepo: "example/widget",
			want:        []string{"- **🟠 t#1 merge [widget#710](https://github.com/example/widget/issues/710)?**"},
		},
		{
			name:        "issue #N and Issues #N",
			lines:       []string{"  - issue #3 and Issues #4"},
			defaultRepo: "example/widget",
			want:        []string{"  - [widget#3](https://github.com/example/widget/issues/3) and [widget#4](https://github.com/example/widget/issues/4)"},
		},
		{
			name:  "PR #N without a default repo stays",
			lines: []string{"- **🟠 t#1 merge PR #757?**"},
			want:  []string{"- **🟠 t#1 merge PR #757?**"},
		},
		{
			name:        "lowercase pr and PR: are prefixes too",
			lines:       []string{"  - pr #3, PR: #4, fixes  #5"},
			defaultRepo: "example/widget",
			want:        []string{"  - [widget#3](https://github.com/example/widget/issues/3), PR: [widget#4](https://github.com/example/widget/issues/4), fixes  [widget#5](https://github.com/example/widget/issues/5)"},
		},
		{
			name:        "a keyword glued to the number stays, apart from the link",
			lines:       []string{"  - closes#5"},
			defaultRepo: "example/widget",
			want:        []string{"  - closes [widget#5](https://github.com/example/widget/issues/5)"},
		},
		{
			name:        "a dotted or hyphenated number is not a reference",
			lines:       []string{"  - PR #1.2 and gadget#3-x"},
			defaultRepo: "example/widget",
			want:        []string{"  - PR #1.2 and gadget#3-x"},
		},
		{
			name:  "an owner GitHub would not allow",
			lines: []string{"  - v1.2/thing#3"},
			want:  []string{"  - v1.2/thing#3"},
		},
		{
			name:  "a task named like a repo is an item",
			lines: []string{"  - widget-task#3 and t#4"},
			want:  []string{"  - widget-task#3 and t#4"},
		},
		{
			name:        "Fixes #N keeps the word",
			lines:       []string{"  - Closes #5, Part of #6"},
			defaultRepo: "example/widget",
			want:        []string{"  - Closes [widget#5](https://github.com/example/widget/issues/5), Part of [widget#6](https://github.com/example/widget/issues/6)"},
		},
		{
			name:        "bare #N is never guessed",
			lines:       []string{"- **🟠 t#2 bare #723 is not guessed**"},
			defaultRepo: "example/widget",
			want:        []string{"- **🟠 t#2 bare #723 is not guessed**"},
		},
		{
			name:  "owner/repo#N is always linked",
			lines: []string{"  - see someone/thing#9"},
			want:  []string{"  - see [thing#9](https://github.com/someone/thing/issues/9)"},
		},
		{
			name:  "known repo#N",
			lines: []string{"  - gadget#2 and unknown#3"},
			want:  []string{"  - [gadget#2](https://github.com/other/gadget/issues/2) and unknown#3"},
		},
		{
			name:        "a chain continues the repo of the link before it",
			lines:       []string{"- **🟠 t#4 chain gadget#1 / #2, #3、#4 and #5 と #6**"},
			defaultRepo: "example/widget",
			want: []string{"- **🟠 t#4 chain " +
				"[gadget#1](https://github.com/other/gadget/issues/1) / [gadget#2](https://github.com/other/gadget/issues/2), " +
				"[gadget#3](https://github.com/other/gadget/issues/3)、[gadget#4](https://github.com/other/gadget/issues/4) and " +
				"[gadget#5](https://github.com/other/gadget/issues/5) と [gadget#6](https://github.com/other/gadget/issues/6)**"},
		},
		{
			name:  "a chain needs the separator right after the link",
			lines: []string{"  - gadget#1 then #2"},
			want:  []string{"  - [gadget#1](https://github.com/other/gadget/issues/1) then #2"},
		},
		{
			name:  "an existing link starts a chain",
			lines: []string{"  - [gadget#1](https://github.com/other/gadget/pull/1) / #2"},
			want:  []string{"  - [gadget#1](https://github.com/other/gadget/pull/1) / [gadget#2](https://github.com/other/gadget/issues/2)"},
		},
		{
			name:        "the item ID is not a reference even when the task is named like a repo",
			lines:       []string{"- **🟠 widget#3 question**"},
			defaultRepo: "example/widget",
			want:        []string{"- **🟠 widget#3 question**"},
		},
		{
			name:        "code and URLs are left alone",
			lines:       []string{"  - `PR #1` https://example.com/a#PR-2 widget#3"},
			defaultRepo: "example/widget",
			want:        []string{"  - `PR #1` https://example.com/a#PR-2 [widget#3](https://github.com/example/widget/issues/3)"},
		},
		{
			name: "lines, indents and code blocks come back as they were",
			lines: []string{
				"- **🟠 t#1 gadget#1**",
				"\t- tab gadget#2",
				"    - deep PR #3",
				"  ```",
				"  gadget#4",
				"  ```",
				"  - gadget#5 / ",
				"    #6",
				"",
			},
			defaultRepo: "example/widget",
			want: []string{
				"- **🟠 t#1 [gadget#1](https://github.com/other/gadget/issues/1)**",
				"\t- tab [gadget#2](https://github.com/other/gadget/issues/2)",
				"    - deep [widget#3](https://github.com/example/widget/issues/3)",
				"  ```",
				"  gadget#4",
				"  ```",
				// A chain does not go on to the next line, as on the board.
				"  - [gadget#5](https://github.com/other/gadget/issues/5) / ",
				"    #6",
				"",
			},
		},
		{
			name:  "references on several lines",
			lines: []string{"- **🟢 t#1 gadget#1**", "  - gadget#2"},
			want: []string{
				"- **🟢 t#1 [gadget#1](https://github.com/other/gadget/issues/1)**",
				"  - [gadget#2](https://github.com/other/gadget/issues/2)",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := linkRefs(tt.lines, ghref.Resolver{DefaultRepo: tt.defaultRepo, Repos: repoMap, IsTask: isTask})
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("linkRefs mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
