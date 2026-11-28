// Package taskmd reads a task's TASK.md: the "## Repos" section lists the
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
	// ghqPath is a checkout under ghq's root, which names the repo.
	ghqPath = regexp.MustCompile(`/go/src/github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
)

// GitHubRepo is "<owner>/<repo>" of the entry's path, read from the ghq layout
// (".../go/src/github.com/<owner>/<repo>"); "" when the path is not one.
// Repos named in the rest of the text are not the tab's, so they are not read.
func (e Entry) GitHubRepo() string {
	all := ghqPath.FindAllStringSubmatch(e.Path, -1)
	if all == nil {
		return ""
	}
	return all[len(all)-1][1]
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
