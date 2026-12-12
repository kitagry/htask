package taskmd

import (
	"regexp"
	"slices"
	"strings"
)

// The edits below are those the herdr-task scripts made with awk and sed, and
// they give the same result: headings are matched by prefix ("## Repos (open)"
// is Repos too), and every line is written back with a newline, including a
// last line that had none.

// AddRepo appends line at the end of the first "## Repos" section, so entries
// stay in added order. Blank lines at the end of the section are kept below
// it, as the gap before the next heading. Without a Repos section src is
// returned as it is.
func AddRepo(src, line string) string {
	var out []string
	inRepos, added, blanks := false, false, 0
	for _, l := range splitLines(src) {
		if inRepos && l == "" {
			blanks++
			continue
		}
		if inRepos && strings.HasPrefix(l, "## ") {
			out = append(out, line)
			inRepos, added = false, true
		}
		for ; blanks > 0; blanks-- {
			out = append(out, "")
		}
		out = append(out, l)
		// Only the first section gets the line: a later heading that also
		// starts with "## Repos" would otherwise get a copy of it.
		if !added && strings.HasPrefix(l, "## Repos") {
			inRepos = true
		}
	}
	if inRepos {
		out = append(out, line)
	}
	for ; blanks > 0; blanks-- {
		out = append(out, "")
	}
	return joinLines(out)
}

// MoveToDone moves the first "- `<label>`: ..." line, with the indented lines
// under it, to the end of the "## Done" section, which is added at the end
// when there is none. src is returned as it is when no line has the label.
func MoveToDone(src, label string) string {
	prefix := "- `" + label + "`:"
	var lines, moved []string
	found, moving := false, false
	// blanks are the blank lines seen while moving: they go with the entry
	// only when another indented line follows.
	blanks := 0
	doneAt := -1
	for _, l := range splitLines(src) {
		if !found && strings.HasPrefix(l, prefix) {
			moved, found, moving = []string{l}, true, true
			continue
		}
		// The indented bullets under an entry are its details (see Parse),
		// also after a blank line; left behind, they would be read as the
		// previous entry's.
		if moving && l == "" {
			blanks++
			continue
		}
		if moving && (l[0] == ' ' || l[0] == '\t') {
			for ; blanks > 0; blanks-- {
				moved = append(moved, "")
			}
			moved = append(moved, l)
			continue
		}
		moving = false
		for ; blanks > 0; blanks-- {
			lines = append(lines, "")
		}
		lines = append(lines, l)
		if strings.HasPrefix(l, "## Done") {
			doneAt = len(lines) - 1
		}
	}
	for ; blanks > 0; blanks-- {
		lines = append(lines, "")
	}
	if !found {
		return joinLines(lines)
	}
	if doneAt < 0 {
		lines = append(lines, "", "## Done")
		doneAt = len(lines) - 1
	}
	endAt := len(lines) - 1
	for i := doneAt + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			endAt = i - 1
			break
		}
	}
	for endAt > doneAt && lines[endAt] == "" {
		endAt--
	}
	return joinLines(slices.Insert(lines, endAt+1, moved...))
}

var labelLine = regexp.MustCompile("^- `([^`]*)`:")

// ResolveLabel returns the label of the first "- `<label>`: ..." line that
// name refers to, either by the label itself or by its DirName, so that
// "example-123" finds "example#123". It returns name when no line matches.
func ResolveLabel(src, name string) string {
	for _, l := range splitLines(src) {
		if m := labelLine.FindStringSubmatch(l); m != nil && (m[1] == name || DirName(m[1]) == name) {
			return m[1]
		}
	}
	return name
}

// DirName is the name of a tab's worktree directory: each character of label
// other than [A-Za-z0-9._-] becomes "-", so "bqls#671" is "bqls-671".
func DirName(label string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case 'A' <= r && r <= 'Z', 'a' <= r && r <= 'z', '0' <= r && r <= '9', r == '.', r == '_', r == '-':
			return r
		}
		return '-'
	}, label)
}

// Close adds "closed: <date>" under "created:" on the second line, or as the
// second line for tasks made before "created:" existed. A file of one line or
// none, or one already closed, is returned as it is.
func Close(src, date string) string {
	lines := splitLines(src)
	if len(lines) < 2 {
		return joinLines(lines)
	}
	at := 1
	if strings.HasPrefix(lines[1], "created:") {
		at = 2
	}
	// A retried close must not stack a second "closed:" line.
	if at < len(lines) && strings.HasPrefix(lines[at], "closed:") {
		return joinLines(lines)
	}
	return joinLines(slices.Insert(lines, at, "closed: "+date))
}

// splitLines splits src into lines the way awk reads records: a final newline
// does not start another line.
func splitLines(src string) []string {
	if src == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(src, "\n"), "\n")
}

func joinLines(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String()
}
