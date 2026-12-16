package winocr

import (
	"cmp"
	"slices"
	"strings"
)

// word is one word the recognizer found: its left edge in the picture's
// pixels, and its text.
type word struct {
	left float32
	text string
}

// lineOf is the one line of text a picture holds: every word the
// recognizer found, of every line it found, sorted by its left edge (the
// ones with the same edge kept in the order they came) and joined with
// spaces, as adapters/vision joins the pieces Vision finds. A picture is
// taken for a single line, so a line the recognizer split in two is put
// back together left to right. Empty words are left out.
func lineOf(words []word) string {
	sorted := slices.Clone(words)

	slices.SortStableFunc(sorted, func(a, b word) int {
		return cmp.Compare(a.left, b.left)
	})

	parts := make([]string, 0, len(sorted))

	for i := range sorted {
		if text := strings.TrimSpace(sorted[i].text); len(text) != 0 {
			parts = append(parts, text)
		}
	}

	return strings.Join(parts, " ")
}
