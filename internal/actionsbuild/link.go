package actionsbuild

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/kitagry/htask/ghref"
)

var (
	// prefixWord is the case PR and issue are written in; "pr #3" may be
	// anything.
	prefixWord = regexp.MustCompile(`^(?:PRs?|[Ii]ssues?)\b`)
	// closingWord is a GitHub keyword right before a bare "#N"; it stays and
	// the number becomes a link.
	closingWord = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])(?:Fixes|Closes|Refs|Part of)\s*$`)
	// chainSeparator joins "#A / #B, #C": the rest of a chain belongs to the
	// repo of the link before it.
	chainSeparator = regexp.MustCompile(`^\s*(?:/|,|、|and|と)\s*$`)
)

// linkRefs turns the references in one item's lines into links where the repo
// is known: "owner/repo#N" always, "repo#N" when repo is one of the tasks'
// repos, "PR #N" / "issue #N" / "Fixes #N" when the task has a single repo,
// and "#N" right after a link made here ("gadget#1 / #2"). Any other bare "#N"
// is left: it may be an item number, and a wrong link is worse than none.
func linkRefs(lines []string, defaultRepo string, repoMap map[string]string) []string {
	byLine := map[int][]ghref.Ref{}
	for _, r := range ghref.Find(strings.Join(lines, "\n")) {
		byLine[r.Line] = append(byLine[r.Line], r)
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = linkLine(line, byLine[i+1], defaultRepo, repoMap)
	}
	return out
}

func linkLine(line string, refs []ghref.Ref, defaultRepo string, repoMap map[string]string) string {
	var b strings.Builder
	pos := 0
	// lastRepo and lastEnd are of the link made last on this line, for chains.
	lastRepo, lastEnd := "", -1
	for _, r := range refs {
		start := r.Col - 1
		end := start + len(r.Text)
		repo := ""
		switch r.Kind {
		case ghref.OwnerRepo:
			repo = r.Owner + "/" + r.Repo
		case ghref.Repo:
			repo = repoMap[r.Repo]
		case ghref.Prefixed:
			if defaultRepo != "" && prefixWord.MatchString(r.Text) {
				repo = defaultRepo
			}
		case ghref.Bare:
			switch {
			case lastEnd >= 0 && chainSeparator.MatchString(line[lastEnd:start]):
				repo = lastRepo
			case defaultRepo != "" && closingWord.MatchString(line[:start]):
				repo = defaultRepo
			}
		}
		if repo == "" {
			continue
		}
		b.WriteString(line[pos:start])
		b.WriteString(mdLink(repo, r.Number))
		pos = end
		lastRepo, lastEnd = repo, end
	}
	b.WriteString(line[pos:])
	return b.String()
}

// mdLink links to /issues/N, which GitHub redirects to /pull/N for a pull
// request, so one form covers both.
func mdLink(repo string, n int) string {
	name := repo[strings.LastIndex(repo, "/")+1:]
	num := strconv.Itoa(n)
	return "[" + name + "#" + num + "](https://github.com/" + repo + "/issues/" + num + ")"
}
