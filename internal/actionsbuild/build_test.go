package actionsbuild

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/kitagry/htask/internal/herdr"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func gitCheckout(t *testing.T, dir, origin string) {
	t.Helper()
	for _, args := range [][]string{{"init", "-q", dir}, {"-C", dir, "remote", "add", "origin", origin}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

var now = time.Date(2026, 11, 29, 9, 5, 0, 0, time.Local)

func TestBuild(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".master-actions.md"), "- **🟢 M2 master item PR #1**\n- **✅ M1 done**\n")
	// Open tabs decide the default repo: TASK.md's Repos and the checkouts.
	write(t, filepath.Join(root, "alpha/TASK.md"), "## Repos\n- `fix`: /home/me/go/src/github.com/example/widget (branch: `x`) — see /home/me/go/src/github.com/example/other\n\n## Done\n- `up`: /home/me/go/src/github.com/other/gadget (branch: `y`)\n")
	write(t, filepath.Join(root, "alpha/ACTIONS.md"), "- **🟠 3 merge PR #710?**\n  - gadget#4 / #5\n- **✅ 2 done PR #9**\n  - gone\n\n  - not part of an item\n- **🔴 4 urgent**\n")
	// No open tab: the only finished one decides.
	write(t, filepath.Join(root, "beta/TASK.md"), "## Repos\n\n## Done\n- `old`: /home/me/go/src/github.com/other/gadget (branch: `y`)\n")
	write(t, filepath.Join(root, "beta/ACTIONS.md"), "- **⏳ 1 wait for PR #7**\n- **🟢 2 later**\n")
	// Two repos: no default.
	write(t, filepath.Join(root, "gamma/TASK.md"), "## Repos\n- `a`: /home/me/go/src/github.com/example/widget (branch: `x`)\n")
	gitCheckout(t, filepath.Join(root, "gamma/checkout"), "git@github.com:other/gizmo.git")
	write(t, filepath.Join(root, "gamma/ACTIONS.md"), "- **🟠 1 merge PR #757?** gizmo#2\n")
	// A checkout alone decides too.
	gitCheckout(t, filepath.Join(root, "delta/repo"), "https://github.com/other/gizmo.git")
	write(t, filepath.Join(root, "delta/ACTIONS.md"), "- **🟢 CI-9\tPR #8**\n")
	// A directory without TASK.md or ACTIONS.md (like _archive) is skipped.
	write(t, filepath.Join(root, "zz-no-task/notes.txt"), "x")

	b := Builder{TasksRoot: root, Now: func() time.Time { return now }}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}

	want := "# 要対応 — 2026-11-29 09:05\n" +
		"\n" +
		replyHint + "\n" +
		"\n" +
		"## 🔴\n" +
		"- **🔴 alpha#4 urgent**\n" +
		"\n" +
		"## 🟠\n" +
		"- **🟠 alpha#3 merge [widget#710](https://github.com/example/widget/issues/710)?**\n" +
		"  - [gadget#4](https://github.com/other/gadget/issues/4) / [gadget#5](https://github.com/other/gadget/issues/5)\n" +
		"- **🟠 gamma#1 merge PR #757?** [gizmo#2](https://github.com/other/gizmo/issues/2)\n" +
		"\n" +
		"## 🟢\n" +
		"- **🟢 M2 master item PR #1**\n" +
		"- **🟢 beta#2 later**\n" +
		"- **🟢 delta#CI-9\t[gizmo#8](https://github.com/other/gizmo/issues/8)**\n" +
		"\n" +
		"## ⏳\n" +
		"- **⏳ beta#1 wait for [gadget#7](https://github.com/other/gadget/issues/7)**\n"
	if diff := cmp.Diff(want, read(t, filepath.Join(root, "ACTIONS.md"))); diff != "" {
		t.Errorf("ACTIONS.md mismatch (-want +got):\n%s", diff)
	}

	wantCompact := "# 要対応 — 2026-11-29 09:05\n" +
		"## 🔴\n" +
		"- **🔴 alpha#4 urgent**\n" +
		"## 🟠\n" +
		"- **🟠 alpha#3 merge [widget#710](https://github.com/example/widget/issues/710)?**\n" +
		"- **🟠 gamma#1 merge PR #757?** [gizmo#2](https://github.com/other/gizmo/issues/2)\n" +
		"## 🟢\n" +
		"- **🟢 M2 master item PR #1**\n" +
		"- **🟢 beta#2 later**\n" +
		"- **🟢 delta#CI-9\t[gizmo#8](https://github.com/other/gizmo/issues/8)**\n" +
		"## ⏳\n" +
		"- **⏳ beta#1 wait for [gadget#7](https://github.com/other/gadget/issues/7)**\n"
	if diff := cmp.Diff(wantCompact, read(t, filepath.Join(root, "ACTIONS.compact.md"))); diff != "" {
		t.Errorf("ACTIONS.compact.md mismatch (-want +got):\n%s", diff)
	}
}

func TestBuildCompactWithBoardURL(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".master-actions.md"), "- **🟢 M2 master item**\n")
	write(t, filepath.Join(root, "ci/ACTIONS.md"),
		"- **🟠 CI-9 hyphenated**\n"+
			"- **🟢 A266\tletter after a tab**\n"+
			"- **🟢 A266c lowercase suffix**\n"+
			"- **🟢 A266bc two lowercase letters**\n"+
			"- **🟢 GM-24/25 no space after the number**\n")

	b := Builder{TasksRoot: root, BoardURL: "http://board.example:8787/docs/", Now: func() time.Time { return now }}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	board := "http://board.example:8787/docs"
	want := "# 要対応 — 2026-11-29 09:05\n" +
		"## 🟠\n" +
		"- **🟠 [ci#CI-9](" + board + "/ci/ACTIONS.md) hyphenated**\n" +
		"## 🟢\n" +
		"- **🟢 M2 master item**\n" +
		"- **🟢 [ci#A266](" + board + "/ci/ACTIONS.md)\tletter after a tab**\n" +
		"- **🟢 [ci#A266c](" + board + "/ci/ACTIONS.md) lowercase suffix**\n" +
		"- **🟢 A266bc two lowercase letters**\n" +
		"- **🟢 ci#GM-24/25 no space after the number**\n" +
		"\n" +
		"全体の詳細: " + board + "/ACTIONS.md\n"
	if diff := cmp.Diff(want, read(t, filepath.Join(root, "ACTIONS.compact.md"))); diff != "" {
		t.Errorf("ACTIONS.compact.md mismatch (-want +got):\n%s", diff)
	}
}

func TestBuildKeepsFilesWhenOnlyTheTimeChanged(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "alpha/ACTIONS.md"), "- **🟠 1 question**\n")
	b := Builder{TasksRoot: root, Now: func() time.Time { return now }}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "ACTIONS.md")
	compact := filepath.Join(root, "ACTIONS.compact.md")
	before := read(t, out)
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, p := range []string{out, compact} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	b.Now = func() time.Time { return now.Add(time.Hour) }
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, out); got != before {
		t.Errorf("ACTIONS.md was rewritten for the time alone:\n%s", got)
	}
	for _, p := range []string{out, compact} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(old) {
			t.Errorf("%s was rewritten (mtime %v)", filepath.Base(p), info.ModTime())
		}
	}

	write(t, filepath.Join(root, "alpha/ACTIONS.md"), "- **🟠 1 question changed**\n")
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, out); !strings.Contains(got, "10:05") || !strings.Contains(got, "question changed") {
		t.Errorf("ACTIONS.md was not rewritten after a change:\n%s", got)
	}
}

func TestBuildWithoutItems(t *testing.T) {
	root := t.TempDir()
	b := Builder{TasksRoot: root, Now: func() time.Time { return now }}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	want := "# 要対応 — 2026-11-29 09:05\n\n" + replyHint + "\n"
	if diff := cmp.Diff(want, read(t, filepath.Join(root, "ACTIONS.md"))); diff != "" {
		t.Errorf("ACTIONS.md mismatch (-want +got):\n%s", diff)
	}
}

type fakeHerdr struct {
	workspaces []herdr.Workspace
	reports    map[string]string
}

func (f *fakeHerdr) Workspaces(context.Context) ([]herdr.Workspace, error) {
	return f.workspaces, nil
}

func (f *fakeHerdr) ReportActions(_ context.Context, id, value string) error {
	f.reports[id] = value
	return nil
}

func TestReport(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "ACTIONS.md"), "## 🔴\n- **x#1 a**\n## 🟠\n- **y#2 b**\n- **y#3 c**\n")
	write(t, filepath.Join(root, "alpha/ACTIONS.md"), "- **🟢 1 a**\n- **⏳ 2 b**\n")
	write(t, filepath.Join(root, "beta/ACTIONS.md"), "- **✅ 1 a**\n")
	if err := os.MkdirAll(filepath.Join(root, "gamma"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := &fakeHerdr{
		workspaces: []herdr.Workspace{
			{ID: "w1", Label: "master"},
			{ID: "w2", Label: "alpha"},
			{ID: "w3", Label: "beta"},
			{ID: "w4", Label: "gamma"},
			{ID: "w5", Label: "not-a-task"},
			{ID: "w6", Label: ""},
		},
		reports: map[string]string{},
	}
	if err := Report(t.Context(), h, root, "master"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"w1": "🔴1 🟠2",
		"w2": "🟢1",
		"w3": "",
		"w4": "",
	}
	if diff := cmp.Diff(want, h.reports); diff != "" {
		t.Errorf("reports mismatch (-want +got):\n%s", diff)
	}
}

func TestBuildItemsUnderEveryMark(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "alpha/ACTIONS.md"),
		"- **🔴 1 a → ⏳ 返事待ち**\n"+
			"* **🟠 2 star item**\n"+
			"- **🟢 3** bold ID only\n")
	b := Builder{TasksRoot: root, BoardURL: "http://board.example", Now: func() time.Time { return now }}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	// An item whose first line has two marks goes under both, as in the shell
	// script this replaced.
	want := "# 要対応 — 2026-11-29 09:05\n" +
		"## 🔴\n" +
		"- **🔴 [alpha#1](http://board.example/alpha/ACTIONS.md) a → ⏳ 返事待ち**\n" +
		"## 🟠\n" +
		"- **🟠 [alpha#2](http://board.example/alpha/ACTIONS.md) star item**\n" +
		"## 🟢\n" +
		"- **🟢 [alpha#3](http://board.example/alpha/ACTIONS.md)** bold ID only\n" +
		"## ⏳\n" +
		"- **🔴 [alpha#1](http://board.example/alpha/ACTIONS.md) a → ⏳ 返事待ち**\n" +
		"\n" +
		"全体の詳細: http://board.example/ACTIONS.md\n"
	if diff := cmp.Diff(want, read(t, filepath.Join(root, "ACTIONS.compact.md"))); diff != "" {
		t.Errorf("ACTIONS.compact.md mismatch (-want +got):\n%s", diff)
	}
	for _, name := range []string{"ACTIONS.md", "ACTIONS.compact.md"} {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o644 {
			t.Errorf("%s mode = %v, want 0644", name, got)
		}
	}
}

func TestBuildDoesNotLinkTheTaskAsARepo(t *testing.T) {
	root := t.TempDir()
	// The task shares its name with a repo.
	gitCheckout(t, filepath.Join(root, "gadget/repo"), "git@github.com:other/gadget.git")
	write(t, filepath.Join(root, "gadget/ACTIONS.md"), "- **🟠 3 merge**\n")
	b := Builder{TasksRoot: root, Now: func() time.Time { return now }}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(root, "ACTIONS.md")); !strings.Contains(got, "- **🟠 gadget#3 merge**\n") {
		t.Errorf("the task was linked:\n%s", got)
	}
}

func TestRemoteRepo(t *testing.T) {
	tests := map[string]string{
		"git@github.com:owner/repo.git":         "owner/repo",
		"git@github-work:owner/repo":            "owner/repo",
		"https://github.com/owner/repo.git":     "owner/repo",
		"https://github.com/owner/repo/":        "owner/repo",
		"ssh://git@github.com/owner/repo.git":   "owner/repo",
		"ssh://git@github.com:22/owner/repo":    "owner/repo",
		"https://gitlab.com/group/sub/repo.git": "",
		"/local/path/repo":                      "",
	}
	for url, want := range tests {
		got := ""
		if m := remoteRepo.FindStringSubmatch(url); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("remoteRepo(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestBuildLeavesItemsWithoutIDAsTheyAre(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "foo/ACTIONS.md"),
		"- **🟢 Check it**\n"+
			"- **🟢 3: not an ID either**\n"+
			"- **🟠 10・11 merge both**\n"+
			"- **🟠 1〜9 read them**\n")
	b := Builder{TasksRoot: root, Now: func() time.Time { return now }}
	if err := b.Build(); err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(root, "ACTIONS.md"))
	for _, want := range []string{
		"- **🟢 Check it**\n",
		"- **🟢 3: not an ID either**\n",
		"- **🟠 foo#10・11 merge both**\n",
		"- **🟠 foo#1〜9 read them**\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ACTIONS.md does not contain %q:\n%s", want, got)
		}
	}
	// Items without an ID still need the human, so they are counted.
	if got := read(t, filepath.Join(root, "ACTIONS.compact.md")); !strings.Contains(got, "- **🟢 Check it**\n") {
		t.Errorf("ACTIONS.compact.md lost the item without an ID:\n%s", got)
	}
}
