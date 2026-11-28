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
