// Package taskmd reads and edits a task's TASK.md: the "## Repos" section lists the
// task's open tabs and "## Done" the finished ones, one
// "- `<label>`: <repo path> (branch: ...)" line each.
package taskmd

import (
	"regexp"
	"strings"
)

type TaskMD struct {
	Repos []Entry
	Done  []Entry
}

// Entry is a "- `<label>`: <text>" line, with the indented bullets under it
// as Details.
type Entry struct {
	Label string
	// Path is the first word of Text when it is a path, "" otherwise.
	Path    string
	Text    string
	Details []string
}

var (
	labeledItem = regexp.MustCompile("^`([^`]+)`:\\s*(.*)$")
	pathWord    = regexp.MustCompile(`^[/~]\S*`)
	// githubPath is a checkout in ghq's layout, wherever its root is, which
	// names the repo. Punctuation right after the repo ("…/repo,") is not
	// part of its name.
	githubPath = regexp.MustCompile(`(?:^|/)github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)(?:/?$|[^A-Za-z0-9_./-])`)
)

// GitHubRepo is "<owner>/<repo>" of the entry's path, read from the ghq layout
// (".../github.com/<owner>/<repo>"); "" when the path is not one. A directory
// under a repo is not read as that repo: worktrees are often kept in a
// directory named after one. Repos named in the rest of the text are not the
// tab's, so they are not read either.
func (e Entry) GitHubRepo() string {
	if m := githubPath.FindStringSubmatch(e.Path); m != nil {
		return m[1]
	}
	return ""
}

func Parse(src string) TaskMD {
	var md TaskMD
	var cur *[]Entry
	for _, line := range strings.Split(src, "\n") {
		if h, ok := strings.CutPrefix(line, "## "); ok {
			switch strings.TrimSpace(h) {
			case "Repos":
				cur = &md.Repos
			case "Done":
				cur = &md.Done
			default:
				cur = nil
			}
			continue
		}
		if cur == nil {
			continue
		}
		if item, ok := strings.CutPrefix(line, "- "); ok {
			e := Entry{Text: item}
			if m := labeledItem.FindStringSubmatch(item); m != nil {
				e.Label, e.Text = m[1], m[2]
			}
			e.Path = pathWord.FindString(e.Text)
			*cur = append(*cur, e)
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		if detail, ok := strings.CutPrefix(trimmed, "- "); ok && trimmed != line && len(*cur) > 0 {
			last := &(*cur)[len(*cur)-1]
			last.Details = append(last.Details, detail)
		}
	}
	return md
}
