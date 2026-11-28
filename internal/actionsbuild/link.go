package actionsbuild

import (
	"strconv"
	"strings"

	"github.com/kitagry/htask/ghref"
)

// linkRefs turns the references in one item's lines into links where r knows
// the repo (see ghref.Resolver). The lines are resolved together so that a
// code block in the item is seen as one, and come back split as they were.
func linkRefs(lines []string, r ghref.Resolver) []string {
	src := strings.Join(lines, "\n")
	var b strings.Builder
	pos := 0
	for _, l := range r.Resolve(src, "") {
		// The whole reference is replaced, "PR " too: the link's text names
		// the repo instead.
		b.WriteString(src[pos:l.RefStart])
		// "closes#5" keeps its keyword; the link's text starts with the repo
		// name, which would otherwise run into it ("closeswidget#5").
		if l.RefStart > 0 && isWordByte(src[l.RefStart-1]) {
			b.WriteByte(' ')
		}
		b.WriteString(mdLink(l))
		pos = l.End
	}
	b.WriteString(src[pos:])
	return strings.Split(b.String(), "\n")
}

func mdLink(l ghref.Link) string {
	name := l.Repo[strings.LastIndex(l.Repo, "/")+1:]
	return "[" + name + "#" + strconv.Itoa(l.Number) + "](" + l.URL() + ")"
}

func isWordByte(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
