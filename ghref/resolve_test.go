package ghref_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/kitagry/htask/ghref"
)

// linkBoardStyle links src[Start:End] of each Link, the way herdr-board shows
// them.
func linkBoardStyle(r ghref.Resolver, src, seed string) string {
	var b strings.Builder
	pos := 0
	for _, l := range r.Resolve(src, seed) {
		b.WriteString(src[pos:l.Start] + "[" + src[l.Start:l.End] + "](" + l.URL() + ")")
		pos = l.End
	}
	return b.String() + src[pos:]
}

func TestResolve(t *testing.T) {
	known := map[string]string{"gokart": "m3dev/gokart", "bqls": "kitagry/bqls"}
	isTask := func(name string) bool { return name == "gokart-improvements" }
	withDefault := ghref.Resolver{DefaultRepo: "m3dev/gokart", Repos: known, IsTask: isTask}
	noDefault := ghref.Resolver{Repos: known, IsTask: isTask}
	tests := []struct {
		name string
		r    ghref.Resolver
		in   string
		seed string
		want string
	}{
		{name: "owner/repo#N", r: noDefault, in: "see goccy/go-googlesql#9 first",
			want: "see [goccy/go-googlesql#9](https://github.com/goccy/go-googlesql/issues/9) first"},
		{name: "known repo name#N", r: noDefault, in: "bqls#498 と gokart#715",
			want: "[bqls#498](https://github.com/kitagry/bqls/issues/498) と [gokart#715](https://github.com/m3dev/gokart/issues/715)"},
		{name: "unknown name#N is left", r: noDefault, in: "foo#12", want: "foo#12"},
		{name: "item ID is left", r: withDefault, in: "gokart-improvements#103 の件", want: "gokart-improvements#103 の件"},
		{name: "task named like a repo is an item ID", r: ghref.Resolver{Repos: known, IsTask: func(n string) bool { return n == "bqls" }}, in: "bqls#1 gokart#2",
			want: "bqls#1 [gokart#2](https://github.com/m3dev/gokart/issues/2)"},
		{name: "nil IsTask", r: ghref.Resolver{Repos: known}, in: "bqls#1",
			want: "[bqls#1](https://github.com/kitagry/bqls/issues/1)"},
		{name: "path before owner/repo is left", r: noDefault, in: "github.com/m3dev/gokart#1", want: "github.com/m3dev/gokart#1"},
		{name: "PR #N with a default", r: withDefault, in: "PR #722 (APPROVED)",
			want: "PR [#722](https://github.com/m3dev/gokart/issues/722) (APPROVED)"},
		{name: "PR#N without a space", r: withDefault, in: "このPR#722",
			want: "このPR[#722](https://github.com/m3dev/gokart/issues/722)"},
		{name: "issue and Closes", r: withDefault, in: "issue #726 作成 (Closes #713)",
			want: "issue [#726](https://github.com/m3dev/gokart/issues/726) 作成 (Closes [#713](https://github.com/m3dev/gokart/issues/713))"},
		{name: "Part of / Fixes / Refs in any case", r: withDefault, in: "Part of #1, fixes #2, Refs #3, pr #4",
			want: "Part of [#1](https://github.com/m3dev/gokart/issues/1), fixes [#2](https://github.com/m3dev/gokart/issues/2), Refs [#3](https://github.com/m3dev/gokart/issues/3), pr [#4](https://github.com/m3dev/gokart/issues/4)"},
		{name: "keyword glued to the number", r: withDefault, in: "closes#5, Fixes#6 REFS#7",
			want: "closes[#5](https://github.com/m3dev/gokart/issues/5), Fixes[#6](https://github.com/m3dev/gokart/issues/6) REFS[#7](https://github.com/m3dev/gokart/issues/7)"},
		{name: "glued keyword without a default is left", r: noDefault, in: "closes#5", want: "closes#5"},
		{name: "task named like a glued keyword is an item ID", r: ghref.Resolver{DefaultRepo: "m3dev/gokart", IsTask: func(n string) bool { return n == "refs" }},
			in: "refs#3", want: "refs#3"},
		{name: "glued keyword continues a chain", r: withDefault, in: "fixes#5 / #6",
			want: "fixes[#5](https://github.com/m3dev/gokart/issues/5) / [#6](https://github.com/m3dev/gokart/issues/6)"},
		{name: "PR: #N", r: withDefault, in: "PR: #12 / 状態: merged",
			want: "PR: [#12](https://github.com/m3dev/gokart/issues/12) / 状態: merged"},
		{name: "spaces after the keyword", r: withDefault, in: "PR   #12 Fixes:  #13",
			want: "PR   [#12](https://github.com/m3dev/gokart/issues/12) Fixes:  [#13](https://github.com/m3dev/gokart/issues/13)"},
		{name: "too many spaces after the keyword", r: withDefault, in: "PR    #12", want: "PR    #12"},
		{name: "keyword glued to a path", r: withDefault, in: "CI/PR #3", want: "CI/PR #3"},
		{name: "PR #N without a default is left", r: noDefault, in: "PR #722", want: "PR #722"},
		{name: "chain after a link", r: withDefault, in: "PR #646 / #647, #649 と #650",
			want: "PR [#646](https://github.com/m3dev/gokart/issues/646) / [#647](https://github.com/m3dev/gokart/issues/647), [#649](https://github.com/m3dev/gokart/issues/649) と [#650](https://github.com/m3dev/gokart/issues/650)"},
		{name: "chain without spaces", r: withDefault, in: "PR #1/#2",
			want: "PR [#1](https://github.com/m3dev/gokart/issues/1)/[#2](https://github.com/m3dev/gokart/issues/2)"},
		{name: "a/#N is not a chain", r: withDefault, in: "x/#2", want: "x/#2"},
		{name: "chain keeps the linked repo", r: noDefault, in: "bqls#1 / #2",
			want: "[bqls#1](https://github.com/kitagry/bqls/issues/1) / [#2](https://github.com/kitagry/bqls/issues/2)"},
		{name: "bare #N is left", r: withDefault, in: "#715 dump (#42)", want: "#715 dump (#42)"},
		{name: "#N followed by a word is left", r: withDefault, in: "PR #12abc", want: "PR #12abc"},
		{name: "#N ending a sentence", r: withDefault, in: "Closes #713. bqls#2.",
			want: "Closes [#713](https://github.com/m3dev/gokart/issues/713). [bqls#2](https://github.com/kitagry/bqls/issues/2)."},
		{name: "#N before an ellipsis or a dash", r: withDefault, in: "Closes #713... PR #3-- x",
			want: "Closes [#713](https://github.com/m3dev/gokart/issues/713)... PR [#3](https://github.com/m3dev/gokart/issues/3)-- x"},
		{name: "#N followed by a dotted or hyphenated word is left", r: withDefault, in: "PR #1.2 PR #3-x bqls#4.x", want: "PR #1.2 PR #3-x bqls#4.x"},
		{name: "owner not valid on GitHub is left", r: noDefault, in: "1.2/bqls#3 a_b/c#4", want: "1.2/bqls#3 a_b/c#4"},
		{name: "code and links are left", r: withDefault, in: "`PR #1` [PR #2](https://example.com/x) PR #3",
			want: "`PR #1` [PR #2](https://example.com/x) PR [#3](https://github.com/m3dev/gokart/issues/3)"},
		{name: "chain after an existing link", r: noDefault, in: "[bqls#1](https://github.com/kitagry/bqls/pull/1) / #2",
			want: "[bqls#1](https://github.com/kitagry/bqls/pull/1) / [#2](https://github.com/kitagry/bqls/issues/2)"},
		{name: "no chain after a link elsewhere", r: noDefault, in: "[x](https://example.com/x) / #2", want: "[x](https://example.com/x) / #2"},
		{name: "an existing link breaks a chain", r: noDefault, in: "bqls#1 [x](https://example.com/x) / #2",
			want: "[bqls#1](https://github.com/kitagry/bqls/issues/1) [x](https://example.com/x) / #2"},
		{name: "stray [ before a link", r: withDefault, in: "[PR #1 [x](https://example.com/x)",
			want: "[PR [#1](https://github.com/m3dev/gokart/issues/1) [x](https://example.com/x)"},
		{name: "URL fragment is left", r: withDefault, in: "https://example.com/PR#3 x", want: "https://example.com/PR#3 x"},
		{name: "bold is linked inside", r: withDefault, in: "**PR #3**",
			want: "**PR [#3](https://github.com/m3dev/gokart/issues/3)**"},
		{name: "after & or # is left", r: withDefault, in: "&gokart#5 ##6", want: "&gokart#5 ##6"},
		{name: "seed continues a chain at the start", r: noDefault, in: " / #2 and #3", seed: "kitagry/bqls",
			want: " / [#2](https://github.com/kitagry/bqls/issues/2) and [#3](https://github.com/kitagry/bqls/issues/3)"},
		{name: "seed only at the start", r: noDefault, in: "x / #2", seed: "kitagry/bqls", want: "x / #2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := linkBoardStyle(tt.r, tt.in, tt.seed); got != tt.want {
				t.Errorf("Resolve(%q)\n got %q\nwant %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestResolveLinkFields(t *testing.T) {
	r := ghref.Resolver{DefaultRepo: "m3dev/gokart", Repos: map[string]string{"bqls": "kitagry/bqls"}}
	src := "x PR #5\n  bqls#6"
	want := []ghref.Link{
		{
			Ref:  ghref.Ref{Line: 1, Col: 3, Text: "PR #5", Kind: ghref.Prefixed, Number: 5},
			Repo: "m3dev/gokart", Start: 5, End: 7, RefStart: 2,
		},
		{
			Ref:  ghref.Ref{Line: 2, Col: 3, Text: "bqls#6", Kind: ghref.Repo, Repo: "bqls", Number: 6},
			Repo: "kitagry/bqls", Start: 10, End: 16, RefStart: 10,
		},
	}
	got := r.Resolve(src, "")
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Resolve mismatch (-want +got):\n%s", diff)
	}
	if u := got[0].URL(); u != "https://github.com/m3dev/gokart/issues/5" {
		t.Errorf("URL() = %q", u)
	}
}

func TestResolveGluedKeywordLink(t *testing.T) {
	r := ghref.Resolver{DefaultRepo: "m3dev/gokart", Repos: map[string]string{"closes": "o/closes"}}
	got := r.Resolve("x closes#5", "")
	want := []ghref.Link{{
		Ref:  ghref.Ref{Line: 1, Col: 3, Text: "closes#5", Kind: ghref.Repo, Repo: "closes", Number: 5},
		Repo: "m3dev/gokart", Start: 8, End: 10, RefStart: 8,
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Resolve mismatch (-want +got):\n%s", diff)
	}
}

func TestNewRepos(t *testing.T) {
	got := ghref.NewRepos([]string{"o/gokart", "o/bqls", "p/bqls", "o/pavise", "o/pavise", "no-slash"})
	want := map[string]string{"gokart": "o/gokart", "pavise": "o/pavise"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("NewRepos mismatch (-want +got):\n%s", diff)
	}
}

func TestResolveDoesNotCrossLines(t *testing.T) {
	r := ghref.Resolver{DefaultRepo: "m3dev/gokart", Repos: map[string]string{"bqls": "kitagry/bqls"}}
	src := "PR\n#1 bqls#2 /\n#3"
	if got := linkBoardStyle(r, src, ""); got != "PR\n#1 [bqls#2](https://github.com/kitagry/bqls/issues/2) /\n#3" {
		t.Errorf("Resolve(%q) = %q", src, got)
	}
}
