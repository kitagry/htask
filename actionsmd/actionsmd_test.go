package actionsmd_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/kitagry/htask/actionsmd"
)

func TestParseTaskFile(t *testing.T) {
	src := "- **🟠 3 merge してよい?**\n" +
		"  - 背景\n" +
		"\t- tab で字下げ\n" +
		"- **✅ 16a 済み**\n" +
		"\n" +
		"  - 空行の後の字下げは項目に入らない\n" +
		"- **M1 マークなし**\n" +
		"- plain list item\n" +
		"text\n" +
		"- **🟢 CI-9\tタブ区切り**\n"
	want := actionsmd.File{
		Preface: "- **🟠 3 merge してよい?**\n- 背景\n- tab で字下げ\n- **✅ 16a 済み**\n\n- 空行の後の字下げは項目に入らない\n" +
			"- **M1 マークなし**\n- plain list item\ntext\n- **🟢 CI-9\tタブ区切り**",
		Sections: []actionsmd.Section{{Items: []actionsmd.Item{
			{Line: 1, Head: "- **🟠 3 merge してよい?**", Body: []string{"  - 背景", "\t- tab で字下げ"}, Text: "- 背景\n- tab で字下げ", Mark: "🟠", ID: "3"},
			{Line: 4, Head: "- **✅ 16a 済み**", Text: "- 空行の後の字下げは項目に入らない", Mark: "✅", ID: "16a"},
			{Line: 7, Head: "- **M1 マークなし**", ID: "M1"},
			{Line: 8, Head: "- plain list item", Text: "text"},
			{Line: 10, Head: "- **🟢 CI-9\tタブ区切り**", Mark: "🟢", ID: "CI-9"},
		}}},
	}
	if diff := cmp.Diff(want, actionsmd.Parse(src)); diff != "" {
		t.Errorf("Parse mismatch (-want +got):\n%s", diff)
	}
}

func TestParseAggregated(t *testing.T) {
	src := "# 要対応 — 2026-11-29 10:00\n" +
		"\n" +
		"返事は <タスク>#<番号> で。\n" +
		"\n" +
		"## 🔴\n" +
		"- **🔴 bqls-issues#1 A・B のどれ?**\n" +
		"  - 背景\n" +
		"\n" +
		"## 🟢\n" +
		"- **🟢 M2 master item**\n" +
		"- **🟢 x#GM-24/25 ID ではない**\n"
	want := actionsmd.File{
		Title:   "要対応 — 2026-11-29 10:00",
		Preface: "返事は <タスク>#<番号> で。",
		Sections: []actionsmd.Section{
			{},
			{Heading: "🔴", Items: []actionsmd.Item{
				{Line: 6, Head: "- **🔴 bqls-issues#1 A・B のどれ?**", Body: []string{"  - 背景"}, Text: "- 背景", Mark: "🔴", Task: "bqls-issues", ID: "1"},
			}},
			{Heading: "🟢", Items: []actionsmd.Item{
				{Line: 10, Head: "- **🟢 M2 master item**", Mark: "🟢", ID: "M2"},
				{Line: 11, Head: "- **🟢 x#GM-24/25 ID ではない**", Mark: "🟢"},
			}},
		},
	}
	if diff := cmp.Diff(want, actionsmd.Parse(src)); diff != "" {
		t.Errorf("Parse mismatch (-want +got):\n%s", diff)
	}
}

func TestCount(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want actionsmd.Counts
	}{
		{
			name: "task file",
			src: "- **🔴 1 a**\n- **🟠 2 b**\n- **🟠 3 c**\n- **🟢 4 d**\n- **⏳ 5 e**\n- **✅ 6 f**\n" +
				"  - 🔴 body lines do not count\n",
			want: actionsmd.Counts{Urgent: 1, Week: 2, Later: 1},
		},
		{
			name: "aggregated file takes the section's mark",
			src:  "## 🔴\n- **x#1 a**\n## ⏳\n- **y#2 b**\n## 🟢\n- **z#3 c**\n* star item\n",
			want: actionsmd.Counts{Urgent: 1, Later: 2},
		},
		{
			name: "own mark wins over the section",
			src:  "## 🟢\n- **🔴 x#1 a**\n",
			want: actionsmd.Counts{Urgent: 1},
		},
		{
			name: "done anywhere in the item head",
			src:  "- **🔴 1 a → ✅ 済み**\n",
			want: actionsmd.Counts{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, actionsmd.Parse(tt.src).Count()); diff != "" {
				t.Errorf("Count mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCountsString(t *testing.T) {
	tests := []struct {
		c    actionsmd.Counts
		want string
	}{
		{actionsmd.Counts{Urgent: 1, Week: 2, Later: 3}, "🔴1 🟠2 🟢3"},
		{actionsmd.Counts{Week: 2}, "🟠2"},
		{actionsmd.Counts{Urgent: 1, Later: 3}, "🔴1 🟢3"},
		{actionsmd.Counts{}, ""},
	}
	for _, tt := range tests {
		if got := tt.c.String(); got != tt.want {
			t.Errorf("%+v.String() = %q, want %q", tt.c, got, tt.want)
		}
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		head, heading, want string
	}{
		{"- **🟠 1 a**", "", actionsmd.MarkWeek},
		{"- **🔴 1 a → ⏳ 待ち**", "", actionsmd.MarkWaiting},
		{"- **🔴 1 a → ✅ 済み**", "", actionsmd.MarkDone},
		{"- **x#1 a**", "🟢", actionsmd.MarkLater},
		{"- **1 a**", "", ""},
	}
	for _, tt := range tests {
		it := actionsmd.Parse(tt.head).Sections[0].Items[0]
		if got := it.Status(tt.heading); got != tt.want {
			t.Errorf("Status(%q, %q) = %q, want %q", tt.head, tt.heading, got, tt.want)
		}
	}
}

func TestParseText(t *testing.T) {
	src := "# 要対応\n" +
		"\n" +
		"返事は番号で。\n" +
		"  二行目\n" +
		"\n" +
		"\n" +
		"- 節の外の項目は文\n" +
		"\n" +
		"## 🔴 急ぎ\n" +
		"節の説明\n" +
		"\n" +
		"二段落目\n" +
		"- **🔴 1 質問** — 頭の続き\n" +
		"  - 背景\n" +
		"字下げの無い行\n" +
		"\n" +
		"  - 空行の後\n" +
		"- **🔴 2 次**\n" +
		"## 🟢\n" +
		"- **🟢 3 最後**\n"
	f := actionsmd.Parse(src)
	if want := "返事は番号で。\n二行目\n\n- 節の外の項目は文"; f.Preface != want {
		t.Errorf("Preface = %q, want %q", f.Preface, want)
	}
	if want := "節の説明\n\n二段落目"; f.Sections[1].Note != want {
		t.Errorf("Note = %q, want %q", f.Sections[1].Note, want)
	}
	var texts, bodies [][]string
	for _, sec := range f.Sections {
		for _, it := range sec.Items {
			texts = append(texts, []string{it.ID, it.Text})
			bodies = append(bodies, append([]string{it.ID}, it.Body...))
		}
	}
	wantTexts := [][]string{
		{"", ""},
		{"1", "- 背景\n字下げの無い行\n\n- 空行の後"},
		{"2", ""},
		{"3", ""},
	}
	if diff := cmp.Diff(wantTexts, texts); diff != "" {
		t.Errorf("Text mismatch (-want +got):\n%s", diff)
	}
	// Body keeps its old meaning: the indented lines up to a blank line.
	wantBodies := [][]string{{""}, {"1", "  - 背景"}, {"2"}, {"3"}}
	if diff := cmp.Diff(wantBodies, bodies); diff != "" {
		t.Errorf("Body mismatch (-want +got):\n%s", diff)
	}
}

func TestParseSpaceOnlyLineStaysInBody(t *testing.T) {
	// A code block in an item often has a line of only spaces; cutting Body
	// there would leave the fence open in the built ACTIONS.md.
	src := "- **🟢 1 a**\n  ```\n  x\n  \n  y\n  ```\n\n  after an empty line\n"
	want := []string{"  ```", "  x", "  ", "  y", "  ```"}
	if diff := cmp.Diff(want, actionsmd.Parse(src).Sections[0].Items[0].Body); diff != "" {
		t.Errorf("Body mismatch (-want +got):\n%s", diff)
	}
}

func TestParseTitleEndsItemText(t *testing.T) {
	f := actionsmd.Parse("- **🟢 1 a**\n# Title\nfoo\n")
	if f.Title != "Title" || f.Sections[0].Items[0].Text != "" {
		t.Errorf("Title = %q, Text = %q; want the title to end the item's text", f.Title, f.Sections[0].Items[0].Text)
	}
}

func TestItemHasID(t *testing.T) {
	tests := []struct {
		head string
		want bool
	}{
		{"- **🟠 3 merge?**", true},
		{"- **🟠 16a merge?**", true},
		{"- **🟠 M1 merge?**", true},
		{"- **🟠 CI-9 merge?**", true},
		{"- **🟢 3** bold ID only", true},
		{"- **🟠 10・11 merge both?**", true},
		{"- **🟠 1〜9 read them**", true},
		{"- **🟠 3, 4 merge?**", true},
		{"- **🟠 alpha#3 merge?**", true},
		{"- **3 no mark**", true},
		{"- **🟢 Check it**", false},
		{"- **🟢 3: colon is not an ID**", false},
		{"- **🟠 #688 merge?**", false},
		{"- **🟠 [gokart#688](https://github.com/m3dev/gokart/pull/688) merge?**", false},
		{"- plain item", false},
	}
	for _, tt := range tests {
		it := actionsmd.Parse(tt.head).Sections[0].Items[0]
		if got := it.HasID(); got != tt.want {
			t.Errorf("HasID(%q) = %v, want %v", tt.head, got, tt.want)
		}
	}
}
