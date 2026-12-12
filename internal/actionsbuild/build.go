// Package actionsbuild rebuilds the master's ACTIONS.md: every task's open
// items, plus the items the master asks itself, under one "## <mark>" section
// per status. It is rebuilt from scratch each time, so closed tasks and
// answered items never linger.
package actionsbuild

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kitagry/htask/actionsmd"
	"github.com/kitagry/htask/ghref"
	"github.com/kitagry/htask/internal/herdr"
	"github.com/kitagry/htask/taskmd"
)

const replyHint = "返事は「<タスク>#<番号> <答え>」の形で。master 自身の項目は M<番号>。"

// sectionMarks are the sections of the built file, in order. Done items are
// dropped.
var sectionMarks = []string{actionsmd.MarkUrgent, actionsmd.MarkWeek, actionsmd.MarkLater, actionsmd.MarkWaiting}

type Builder struct {
	// TasksRoot holds one directory per task, ".master-actions.md" and the
	// built files.
	TasksRoot string
	// BoardURL is where herdr-board serves the tasks' files ("<URL>/<task>/
	// ACTIONS.md"); without it the compact file has no links to the board.
	BoardURL string
	Now      func() time.Time
}

// Build writes ACTIONS.md and ACTIONS.compact.md under TasksRoot, leaving
// each file alone when nothing but its time changed.
func (b Builder) Build() error {
	tasks, err := b.taskDirs()
	if err != nil {
		return err
	}
	repos := make(map[string]taskRepos, len(tasks))
	for _, task := range tasks {
		r, err := readTaskRepos(filepath.Join(b.TasksRoot, task))
		if err != nil {
			return err
		}
		repos[task] = r
	}
	repoMap := buildRepoMap(repos)
	isTask := func(name string) bool { return slices.Contains(tasks, name) }
	resolver := func(defaultRepo string) ghref.Resolver {
		return ghref.Resolver{DefaultRepo: defaultRepo, Repos: repoMap, IsTask: isTask}
	}

	var items []item
	master, err := readActions(filepath.Join(b.TasksRoot, ".master-actions.md"))
	if err != nil {
		return err
	}
	items = append(items, openItems(master, "", resolver(""))...)
	for _, task := range tasks {
		f, err := readActions(filepath.Join(b.TasksRoot, task, "ACTIONS.md"))
		if err != nil {
			return err
		}
		items = append(items, openItems(f, task, resolver(repos[task].defaultRepo()))...)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "# 要対応 — %s\n\n%s\n", b.Now().Format("2006-01-02 15:04"), replyHint)
	for _, mark := range sectionMarks {
		var lines []string
		for _, it := range items {
			// An item goes under every mark its first line has, as in the
			// shell script this replaced.
			if strings.Contains(it.lines[0], mark) {
				lines = append(lines, it.lines...)
			}
		}
		if len(lines) == 0 {
			continue
		}
		fmt.Fprintf(&out, "\n## %s\n%s\n", mark, strings.Join(lines, "\n"))
	}

	actionsPath := filepath.Join(b.TasksRoot, "ACTIONS.md")
	// Viewers such as yourturn reload on every write, which loses the reader's
	// place, so replace the file only when an item changed; the time in the
	// title alone is not a change.
	built, err := writeIfChanged(actionsPath, out.String(), dropFirstLine)
	if err != nil {
		return err
	}
	_, err = writeIfChanged(filepath.Join(b.TasksRoot, "ACTIONS.compact.md"), compact(built, b.BoardURL), nil)
	return err
}

func (b Builder) taskDirs() ([]string, error) {
	entries, err := os.ReadDir(b.TasksRoot)
	if err != nil {
		return nil, err
	}
	var tasks []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		// isDir follows symlinks, so a linked task directory counts too.
		if isDir(filepath.Join(b.TasksRoot, e.Name())) {
			tasks = append(tasks, e.Name())
		}
	}
	return tasks, nil
}

func readActions(path string) (actionsmd.File, error) {
	src, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return actionsmd.File{}, nil
	}
	if err != nil {
		return actionsmd.File{}, err
	}
	return actionsmd.Parse(string(src)), nil
}

// item is an open item's lines.
type item struct {
	lines []string
}

// openItems returns the lines of each item that is not done, with the item
// IDs prefixed by "<task>#" and the references linked.
func openItems(f actionsmd.File, task string, r ghref.Resolver) []item {
	var items []item
	for _, sec := range f.Sections {
		for _, it := range sec.Items {
			if !strings.HasPrefix(it.Head[2:], "**") || strings.Contains(it.Head, actionsmd.MarkDone) {
				continue
			}
			// References are linked before the task is added, so that
			// "<task>#3" can never be taken for "repo#3" of a same-named repo.
			lines := linkRefs(append([]string{it.Head}, it.Body...), r)
			lines[0] = "- " + withTask(lines[0][2:], it, task)
			items = append(items, item{lines: lines})
		}
	}
	return items
}

// withTask puts "<task>#" after the mark of head, the item's first line after
// its list marker: "**🟠 3 ..." becomes "**🟠 <task>#3 ...". An item without an
// ID is left as it is: "<task>#Check it" names no item.
func withTask(head string, it actionsmd.Item, task string) string {
	if task == "" || !it.HasID() {
		return head
	}
	pre := "**" + it.Mark
	rest := strings.TrimPrefix(head, pre)
	trimmed := strings.TrimLeft(rest, " \t")
	pre += rest[:len(rest)-len(trimmed)]
	return pre + task + "#" + trimmed
}

// taskRepos are the "owner/repo" of a task's tabs, sorted.
type taskRepos struct {
	open, done []string
}

// defaultRepo is the repo that "PR #N" in the task's items refers to: the one
// repo of its open tabs, or of its finished tabs when none is open, so that
// one old tab on another repo does not make it ambiguous.
func (r taskRepos) defaultRepo() string {
	repos := r.open
	if len(repos) == 0 {
		repos = r.done
	}
	if len(repos) == 1 {
		return repos[0]
	}
	return ""
}

func readTaskRepos(dir string) (taskRepos, error) {
	var r taskRepos
	entries, err := os.ReadDir(dir)
	if err != nil {
		return r, err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		sub := filepath.Join(dir, e.Name())
		if info, err := os.Stat(sub); err != nil || !info.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(sub, ".git")); err != nil {
			continue
		}
		if repo := originRepo(sub); repo != "" {
			r.open = append(r.open, repo)
		}
	}
	src, err := os.ReadFile(filepath.Join(dir, "TASK.md"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return r, err
	}
	md := taskmd.Parse(string(src))
	r.open = append(r.open, entryRepos(md.Repos)...)
	r.done = entryRepos(md.Done)
	slices.Sort(r.open)
	slices.Sort(r.done)
	r.open = slices.Compact(r.open)
	r.done = slices.Compact(r.done)
	return r, nil
}

func entryRepos(entries []taskmd.Entry) []string {
	var repos []string
	for _, e := range entries {
		if repo := e.GitHubRepo(); e.Label != "" && repo != "" {
			repos = append(repos, repo)
		}
	}
	return repos
}

// remoteRepo reads "owner/repo" from a remote URL in the scp-like form
// ("git@host:owner/repo.git") or the URL form ("https://host/owner/repo",
// "ssh://git@host/owner/repo.git"). Any host is taken, since ssh host aliases
// stand for github.com, but a deeper path (GitLab subgroups) is not a repo.
var remoteRepo = regexp.MustCompile(`^(?:[^@/:]+@[^/:]+:|[a-z][a-z0-9+.-]*://(?:[^@/]+@)?[^/]+/)([^/]+/[^/]+?)(?:\.git)?/?$`)

// originRepo is "owner/repo" of a checkout's origin, "" when it has none.
func originRepo(dir string) string {
	out, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	m := remoteRepo.FindStringSubmatch(strings.TrimSpace(string(out)))
	if m == nil {
		return ""
	}
	return m[1]
}

// buildRepoMap maps a repo's name to "owner/repo" over every task, so that
// "gadget#642" can be linked in any task. A name two owners share is left
// out (see ghref.NewRepos).
func buildRepoMap(repos map[string]taskRepos) map[string]string {
	var all []string
	for _, r := range repos {
		all = append(all, r.open...)
		all = append(all, r.done...)
	}
	return ghref.NewRepos(all)
}

func dropFirstLine(s string) string {
	_, rest, _ := strings.Cut(s, "\n")
	return rest
}

// writeIfChanged writes content to path unless the file already has the same
// content as seen through key (all of it when key is nil), and returns the
// content the file has afterwards.
func writeIfChanged(path, content string, key func(string) string) (string, error) {
	if key == nil {
		key = func(s string) string { return s }
	}
	old, err := os.ReadFile(path)
	if err == nil && key(string(old)) == key(content) {
		return string(old), nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	// CreateTemp makes the file 0600; keep the old file's mode, or make it
	// readable like a file written with os.WriteFile, for viewers such as
	// herdr-board.
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return "", err
	}
	// After a successful rename the temporary name is gone and this fails
	// harmlessly.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	return content, nil
}

var (
	compactLine = regexp.MustCompile(`^(?:# |## |- \*\*)`)
	// compactItemID is "<task>#<ID>" at the head of an item. As in
	// actionsmd, only an ID followed by whitespace or the end of the bold
	// part is one, so "GM-24/25" and "A266bc" are left as they are.
	compactItemID = regexp.MustCompile(`^(- \*\*[^ ]+ )([a-z0-9][a-z0-9._-]*)#((?:[A-Z]+-?)?[0-9]+[a-z]?)(\s|\*\*)`)
)

// compact keeps the headings and each item's first line, for the pane next to
// the master that cannot scroll; the full list is read on herdr-board, which
// the item IDs link to when boardURL is set.
func compact(actions, boardURL string) string {
	boardURL = strings.TrimRight(boardURL, "/")
	var b bytes.Buffer
	for _, line := range strings.Split(actions, "\n") {
		if !compactLine.MatchString(line) {
			continue
		}
		if boardURL != "" {
			line = compactItemID.ReplaceAllString(line, "$1[$2#$3]("+boardURL+"/$2/ACTIONS.md)$4")
		}
		b.WriteString(line + "\n")
	}
	if boardURL != "" {
		fmt.Fprintf(&b, "\n全体の詳細: %s/ACTIONS.md\n", boardURL)
	}
	return b.String()
}

// Herdr is the part of herdr that Report uses.
type Herdr interface {
	Workspaces(ctx context.Context) ([]herdr.Workspace, error)
	ReportActions(ctx context.Context, workspaceID, value string) error
}

// Report shows the count of open items on each workspace's sidebar: a task
// workspace counts its own ACTIONS.md, the master workspace the built one.
func Report(ctx context.Context, h Herdr, tasksRoot, masterLabel string) error {
	workspaces, err := h.Workspaces(ctx)
	if err != nil {
		return err
	}
	for _, ws := range workspaces {
		var path string
		switch {
		case ws.Label == masterLabel:
			path = filepath.Join(tasksRoot, "ACTIONS.md")
		case ws.Label != "" && isDir(filepath.Join(tasksRoot, ws.Label)):
			path = filepath.Join(tasksRoot, ws.Label, "ACTIONS.md")
		default:
			continue
		}
		f, err := readActions(path)
		if err != nil {
			return err
		}
		if err := h.ReportActions(ctx, ws.ID, f.Count().String()); err != nil {
			return err
		}
	}
	return nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
