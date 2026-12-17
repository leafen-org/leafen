package canvasdoc

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// Markdown written to be heavy is read in time proportional to it, or
// refused for why, never taking the server's memory or stack: ::: blocks
// nested ten thousand deep, lists two thousand deep, a paragraph of a
// hundred thousand lines, a table of fifty thousand cells; a column within
// a column, and one standing alone, are refused as the screens can't hold
// them.
func TestMarkdownBounds(t *testing.T) {
	for name, given := range map[string]struct {
		source  string
		refused string
	}{
		"nested blocks":      {strings.Repeat(":::column\n", 10_000) + strings.Repeat(":::\n", 10_000), "a column stands in a layout"},
		"nested layouts":     {strings.Repeat(":::layout\n:::column\n", 5_000) + strings.Repeat(":::\n", 10_000), "within column"},
		"deep lists":         {strings.Repeat("+ ", 2_000) + "x", "deep"},
		"a long paragraph":   {strings.Repeat("word\n", 100_000), ""},
		"a large table":      {"|a|b|\n|-|-|\n" + strings.Repeat("|x|y|\n", 25_000), "at most 300 cells"},
		"a column in column": {":::layout\n:::column\n:::column\nx\n:::\n:::\n:::\n", "within column"},
		"a column alone":     {":::column\nx\n:::\n", "a column stands in a layout"},
		"a long rule":        {strings.Repeat("- ", 40) + "\n\nwords", ""},
		"markers as code":    {"```\n" + strings.Repeat("+ ", 40) + "\n```", ""},
		"one-line lists":     {strings.Repeat("+ ", 500_000) + "x", "deep"},
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		start := time.Now()
		_, err := FromMarkdown(given.source, Places{})
		took := time.Since(start)
		runtime.ReadMemStats(&after)
		grew := int64(after.TotalAlloc - before.TotalAlloc)
		switch {
		case given.refused == "" && err != nil:
			t.Errorf("%s: refused: %v", name, err)
		case given.refused != "" && (err == nil || !strings.Contains(err.Error(), given.refused)):
			t.Errorf("%s: %v, want %q", name, err, given.refused)
		case took > 2*time.Second:
			t.Errorf("%s took %v", name, took)
		case grew > 200*int64(len(given.source))+(64<<20):
			t.Errorf("%s took %d MB for %d KB", name, grew>>20, len(given.source)>>10)
		}
	}
}
