package paginate

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPaginateProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(808))
	runes := []rune("abc123中文字段")

	for trial := 0; trial < 100; trial++ {
		width := 1 + rng.Intn(15)
		rows := 1 + rng.Intn(6)
		nLines := rng.Intn(10)
		var sb strings.Builder
		for i := 0; i < nLines; i++ {
			lLen := rng.Intn(25)
			for j := 0; j < lLen; j++ {
				sb.WriteRune(runes[rng.Intn(len(runes))])
			}
			if i < nLines-1 {
				sb.WriteByte('\n')
			}
		}
		text := sb.String()
		pages := Pages(text, width, rows)
		if len(pages) == 0 {
			t.Fatalf("trial %d empty pages", trial)
		}
		for pi, p := range pages {
			lines := strings.Split(p, "\n")
			if len(lines) > rows {
				t.Fatalf("trial %d page %d has %d lines > rows=%d", trial, pi, len(lines), rows)
			}
			for li, line := range lines {
				if rc := utf8.RuneCountInString(line); rc > width {
					t.Fatalf("trial %d page %d line %d has %d runes > width=%d", trial, pi, li, rc, width)
				}
			}
		}
		// Concatenating wrapped segments without introduced wraps preserves exact runes.
		joined := strings.ReplaceAll(strings.Join(pages, ""), "\n", "")
		want := strings.ReplaceAll(text, "\n", "")
		if joined != want {
			t.Fatalf("trial %d content lost: got %q want %q", trial, joined, want)
		}
	}
}
