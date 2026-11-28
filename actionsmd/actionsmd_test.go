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
	want := actionsmd.File{Sections: []actionsmd.Section{{Items: []actionsmd.Item{
		{Line: 1, Head: "- **🟠 3 merge してよい?**", Body: []string{"  - 背景", "\t- tab で字下げ"}, Mark: "🟠", ID: "3"},
		{Line: 4, Head: "- **✅ 16a 済み**", Mark: "✅", ID: "16a"},
		{Line: 7, Head: "- **M1 マークなし**", ID: "M1"},
		{Line: 8, Head: "- plain list item"},
		{Line: 10, Head: "- **🟢 CI-9\tタブ区切り**", Mark: "🟢", ID: "CI-9"},
	}}}}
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
		Title: "要対応 — 2026-11-29 10:00",
		Sections: []actionsmd.Section{
			{},
			{Heading: "🔴", Items: []actionsmd.Item{
				{Line: 6, Head: "- **🔴 bqls-issues#1 A・B のどれ?**", Body: []string{"  - 背景"}, Mark: "🔴", Task: "bqls-issues", ID: "1"},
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
