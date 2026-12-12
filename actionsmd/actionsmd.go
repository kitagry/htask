// Package actionsmd reads ACTIONS.md, the list of what the human has to answer
// or do, both in the form each task keeps and in the aggregated form that
// collects every task under "## <mark>" sections.
//
// An item is a list item at the start of a line; its first line is
// "- **<mark> <ID> <question>**" (aggregated: "<task>#<ID>"), and the indented
// lines right under it are its body.
package actionsmd

import (
	"regexp"
	"strconv"
	"strings"
)

// Status marks, in order of priority.
const (
	MarkUrgent  = "🔴"
	MarkWeek    = "🟠"
	MarkLater   = "🟢"
	MarkWaiting = "⏳"
	MarkDone    = "✅"
)

var marks = []string{MarkUrgent, MarkWeek, MarkLater, MarkWaiting, MarkDone}

type File struct {
	// Title is the "# " heading above the first section.
	Title string
	// Preface is the text above the first section other than Title: each
	// line trimmed, a blank line between them kept as a paragraph break
	// ("\n\n"). List items there are part of it, though they are also in
	// Sections[0].
	Preface string
	// Sections[0] holds the items above the first "## " heading, so it has
	// an empty Heading and is there even when it has no items.
	Sections []Section
}

type Section struct {
	// Heading is the text after "## ".
	Heading string
	// Note is the section's text before its first item, joined as Preface.
	Note  string
	Items []Item
}

type Item struct {
	// Line is the 1-based line of Head.
	Line int
	// Head is the item's first line as written.
	Head string
	// Body is the indented lines right under Head, as written. An empty line
	// ends the item; a line of only spaces or tabs, as in a code block, does
	// not.
	Body []string
	// Text is every line after Head up to the next item or "## " heading,
	// blank lines and unindented lines too, joined as Preface.
	Text string
	// Mark is the status mark at the start of the bold part, "" if none.
	Mark string
	// Task is "<task>" of an aggregated item's "<task>#<ID>", "" otherwise.
	Task string
	// ID is the item's own ID ("3", "16a", "M1", "CI-9"), "" if none.
	ID string
}

var (
	listItem = regexp.MustCompile(`^[-*+] `)
	// itemID is how yourturn tells an item ID: an optional uppercase prefix,
	// digits and at most one lowercase letter, followed by whitespace.
	itemID = regexp.MustCompile(`^(?:([a-z0-9][a-z0-9._-]*)#)?(` + id + `)(?:\s|\*\*|$)`)
	// itemIDs also takes several IDs joined by "・", "〜", "~", "," or "/"
	// ("10・11"), which ID leaves empty.
	itemIDs = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9._-]*#)?` + idList + `(?:\s|\*\*|$)`)
)

const (
	id     = `(?:[A-Z]+-?)?[0-9]+[a-z]?`
	idList = id + `(?:\s*[・〜~,/]\s*` + id + `)*`
)

// Parse reads ACTIONS.md.
func Parse(src string) File {
	f := File{Sections: []Section{{}}}
	// item takes Body lines, and textItem Text lines.
	var item, textItem *Item
	// blank is whether a blank line came since the last text, so a text's
	// paragraphs stay apart instead of running into one.
	blank := false
	for i, line := range strings.Split(src, "\n") {
		sec := &f.Sections[len(f.Sections)-1]
		trimmed := strings.TrimSpace(line)
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		para := blank
		blank = false
		switch {
		case strings.HasPrefix(line, "## "):
			f.Sections = append(f.Sections, Section{Heading: strings.TrimSpace(line[3:])})
			item, textItem = nil, nil
			continue
		case strings.HasPrefix(line, "# ") && len(f.Sections) == 1 && f.Title == "":
			f.Title = strings.TrimSpace(line[2:])
			item, textItem = nil, nil
			continue
		case trimmed == "":
			blank = true
			// Cutting Body at a line of only spaces inside a code block would
			// leave the fence open where the item is copied.
			if item != nil && indented {
				item.Body = append(item.Body, line)
			} else {
				item = nil
			}
			continue
		}

		inPreface := len(f.Sections) == 1
		if inPreface {
			f.Preface = joinLine(f.Preface, trimmed, para)
		}
		switch {
		case listItem.MatchString(line):
			sec.Items = append(sec.Items, parseHead(line, i+1))
			item = &sec.Items[len(sec.Items)-1]
			textItem = item
			continue
		case item != nil && indented:
			item.Body = append(item.Body, line)
		default:
			item = nil
		}
		switch {
		case textItem != nil:
			textItem.Text = joinLine(textItem.Text, trimmed, para)
		case !inPreface:
			sec.Note = joinLine(sec.Note, trimmed, para)
		}
	}
	return f
}

// joinLine adds line to text, as a new paragraph when para is set.
func joinLine(text, line string, para bool) string {
	switch {
	case text == "":
		return line
	case para:
		return text + "\n\n" + line
	default:
		return text + "\n" + line
	}
}

func parseHead(line string, lineNo int) Item {
	it := Item{Line: lineNo, Head: line}
	rest, ok := strings.CutPrefix(line[2:], "**")
	if !ok {
		return it
	}
	for _, m := range marks {
		if after, ok := strings.CutPrefix(rest, m); ok {
			it.Mark = m
			rest = strings.TrimLeft(after, " \t")
			break
		}
	}
	if m := itemID.FindStringSubmatch(rest); m != nil {
		it.Task, it.ID = m[1], m[2]
	}
	return it
}

// HasID reports whether the bold part starts with an ID or a list of IDs
// ("10・11"), after the mark. The human answers an item by its ID, so one
// without it cannot be answered.
func (it Item) HasID() bool {
	rest, ok := strings.CutPrefix(it.Head[2:], "**")
	if !ok {
		return false
	}
	rest = strings.TrimLeft(strings.TrimPrefix(rest, it.Mark), " \t")
	return itemIDs.MatchString(rest)
}

// Counts is the number of open items by mark; waiting and done items are not
// counted, since they need nothing from the human.
type Counts struct {
	Urgent, Week, Later int
}

// String is "🔴1 🟠2 🟢3", leaving out the zeros.
func (c Counts) String() string {
	var parts []string
	for _, p := range []struct {
		mark string
		n    int
	}{{MarkUrgent, c.Urgent}, {MarkWeek, c.Week}, {MarkLater, c.Later}} {
		if p.n > 0 {
			parts = append(parts, p.mark+strconv.Itoa(p.n))
		}
	}
	return strings.Join(parts, " ")
}

// Status is the one mark an item is filed under, judged from its first line
// or, when that has none of 🔴🟠🟢, from heading (the aggregated form's
// section): ✅ or ⏳ anywhere wins, since "→ ✅ 済み" is appended to an item
// that is otherwise left as it was; then 🔴, 🟠, 🟢. "" when there is none.
func (it Item) Status(heading string) string {
	text := it.Head
	if !containsAny(text, MarkUrgent, MarkWeek, MarkLater) {
		text = heading + " " + text
	}
	for _, m := range []string{MarkDone, MarkWaiting, MarkUrgent, MarkWeek, MarkLater} {
		if strings.Contains(text, m) {
			return m
		}
	}
	return ""
}

// Count counts the items by their Status in their section; done and waiting
// items are not counted.
func (f File) Count() Counts {
	var c Counts
	for _, sec := range f.Sections {
		for _, it := range sec.Items {
			switch it.Status(sec.Heading) {
			case MarkUrgent:
				c.Urgent++
			case MarkWeek:
				c.Week++
			case MarkLater:
				c.Later++
			}
		}
	}
	return c
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
