package ghref

import (
	"regexp"
	"strconv"
	"strings"
)

// Resolver tells which repository a reference found by Find points to.
type Resolver struct {
	// DefaultRepo is "owner/repo" for "PR #N", "Closes #N", ...; "" for none.
	DefaultRepo string
	// Repos maps a repository's name to "owner/repo", for "name#N". See
	// NewRepos.
	Repos map[string]string
	// IsTask reports names that are tasks: "<task>#N" is an ACTIONS item,
	// not a reference, even when a repository has the same name. nil for none.
	IsTask func(name string) bool
}

// Link is a resolved reference in the text given to Resolve.
type Link struct {
	Ref
	// Repo is "owner/repo".
	Repo string
	// Start and End are byte offsets of the part to make a link of: the
	// whole "repo#N" / "owner/repo#N", but only "#N" of "PR #N" or of a
	// keyword glued to it ("closes#N").
	Start, End int
	// RefStart is where the reference starts including its prefix word
	// ("PR #N"), for callers that replace the whole reference. A closing
	// keyword is not part of it, glued or not.
	RefStart int
}

// URL links to /issues/N, which GitHub redirects to /pull/N for a pull
// request, so one form covers both.
func (l Link) URL() string {
	return "https://github.com/" + l.Repo + "/issues/" + strconv.Itoa(l.Number)
}

// closingKeywords may be written right before "#N", glued or not.
const closingKeywords = `closes|fixes|refs`

var (
	// keyword ends the text right before a "#N" it says is a PR or issue of
	// the default repo. Neither it nor chain goes over a line break: herdr-board
	// reads a line at a time.
	keyword = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_./-])(?:PRs?|issues?|` + closingKeywords + `|part of):?[\t\f\r ]{0,3}$`)
	// gluedKeyword is a closing keyword written right before "#N".
	gluedKeyword = regexp.MustCompile(`(?i)^(?:` + closingKeywords + `)$`)
	// chain joins a "#N" to the link before it: "#1 / #2", "#1, #2".
	chain = regexp.MustCompile(`^[\t\f\r ]*(?:/|,|、|and|と)[\t\f\r ]*$`)
	// githubOwner is a GitHub user or organization name: no "." or "_", so
	// "1.2/x#3" is not taken for one.
	githubOwner = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	// existingLink is a Markdown inline link, with its destination.
	existingLink   = regexp.MustCompile(`!?\[(?:[^\[\]]|\[[^\[\]]*\])*\]\(([^)\s]*)[^)]*\)`)
	githubIssueURL = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/(?:issues|pull)/[0-9]+`)
)

// Resolve returns the references in src that resolve to a repository, in
// order. seed is the repository of a link right before src ("" for none),
// which a "/ #N" at the start of src continues; a GitHub issue or PR link
// inside src does the same for the "#N" after it.
func (r Resolver) Resolve(src, seed string) []Link {
	lineStart := []int{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			lineStart = append(lineStart, i+1)
		}
	}
	links := existingLink.FindAllStringSubmatchIndex(src, -1)

	var out []Link
	prevEnd, prevRepo := -1, ""
	if seed != "" {
		prevEnd, prevRepo = 0, seed
	}
	for _, ref := range Find(src) {
		line := lineStart[ref.Line-1]
		start := line + ref.Col - 1
		end := start + len(ref.Text)
		// A link written in src between the last reference and this one is
		// what this one may continue.
		for len(links) > 0 && links[0][1] <= start {
			l := links[0]
			links = links[1:]
			if l[1] <= prevEnd {
				continue
			}
			prevEnd, prevRepo = l[1], ""
			if m := githubIssueURL.FindStringSubmatch(src[l[2]:l[3]]); m != nil {
				prevRepo = m[1]
			}
		}
		if !wholeNumber(src, end) {
			continue
		}
		hash := start + strings.IndexByte(ref.Text, '#')
		link := Link{Ref: ref, Start: start, End: end, RefStart: start}
		// Find reads "closes#5" as "repo#N" of a repo named closes; for a
		// link it is the keyword, as "PR#5" is, unless a task has that name.
		isTask := ref.Kind == Repo && r.IsTask != nil && r.IsTask(ref.Repo)
		glued := ref.Kind == Repo && !isTask && gluedKeyword.MatchString(ref.Repo)
		switch {
		case ref.Kind == OwnerRepo:
			if githubOwner.MatchString(ref.Owner) {
				link.Repo = ref.Owner + "/" + ref.Repo
			}
		case ref.Kind == Repo && !glued:
			if !isTask {
				link.Repo = r.Repos[ref.Repo]
			}
		case ref.Kind == Prefixed, ref.Kind == Bare, glued:
			link.Start = hash
			switch {
			case r.DefaultRepo != "" && keyword.MatchString(src[line:hash]):
				link.Repo = r.DefaultRepo
			case prevRepo != "" && prevEnd >= 0 && chain.MatchString(src[prevEnd:hash]):
				link.Repo = prevRepo
			}
			// Only "PR #N" and "issue #N" are replaced whole; a closing
			// keyword stays as written.
			if ref.Kind != Prefixed {
				link.RefStart = hash
			}
		}
		if link.Repo == "" {
			continue
		}
		out = append(out, link)
		prevEnd, prevRepo = end, link.Repo
	}
	return out
}

// wholeNumber is whether a "#N" ending at src[end] is a whole reference: a
// "." or "-" right after it ends a sentence or clause ("#1.", "#1...",
// "#3 --") unless a word goes on ("#1.2", "#3-x").
func wholeNumber(src string, end int) bool {
	if end < len(src) && (src[end] == '.' || src[end] == '-') {
		end++
	}
	return end >= len(src) || !isWordByte(src[end])
}

// NewRepos maps names to "owner/repo", dropping a name two owners share:
// "name#N" could be either, and no link is better than a wrong one.
func NewRepos(fullNames []string) map[string]string {
	repos := map[string]string{}
	ambiguous := map[string]bool{}
	for _, full := range fullNames {
		_, name, ok := strings.Cut(full, "/")
		if !ok {
			continue
		}
		if known, ok := repos[name]; ok && known != full {
			ambiguous[name] = true
		}
		repos[name] = full
	}
	for name := range ambiguous {
		delete(repos, name)
	}
	return repos
}
