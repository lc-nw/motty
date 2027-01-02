package workbench

import (
	"strings"
	"testing"

	"motty/internal/changelog"
	"motty/internal/update"
)

func TestRussianChangelogUsesInternationalSiteAndLocalDate(t *testing.T) {
	state := newTestState(t, withSystemLanguages(freshOptions(t), "ru"))
	if got := state.changelogWebsiteURL(); got != changelogWebsiteEN {
		t.Errorf("Russian release notes link = %q", got)
	}
	if got := state.changelogDateLabel("2026-03-09"); !strings.HasSuffix(got, " 09.03.2026") {
		t.Errorf("Russian release date = %q", got)
	}
}

// A paragraph paints one text per line, dropping spaces at line breaks.
// Match the whole item across consecutive lines, including breaks within CJK text.
func containsChangelogItem(texts []string, item string) bool {
	for i := range texts {
		rest := item
		for _, line := range texts[i:] {
			next, ok := strings.CutPrefix(rest, line)
			if !ok {
				break
			}
			rest = strings.TrimLeft(next, " ")
			if rest == "" {
				return true
			}
		}
	}
	return false
}

func BenchmarkChangelogLoad(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		changelog.Load(update.Current, true)
	}
}
