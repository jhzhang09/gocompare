package htmlview

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"
)

func TestHTMLViewProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(88))
	tags := []string{"h1", "p", "li", "td"}
	frags := []string{"hello", "A&B", "1 < 2 > 0", `"quoted"`, "İ", "K", "中文", "🚀"}

	// Property 1: WriteReport -> Blocks round-trips order, tag, and unescaped text.
	for trial := 0; trial < 100; trial++ {
		n := 1 + rng.Intn(8)
		want := make([]Block, n)
		for i := 0; i < n; i++ {
			want[i] = Block{
				Tag:  tags[rng.Intn(len(tags))],
				Text: frags[rng.Intn(len(frags))] + " " + frags[rng.Intn(len(frags))],
			}
		}
		var buf bytes.Buffer
		if err := WriteReport(&buf, "Title <İ> & 1", want); err != nil {
			t.Fatalf("trial %d WriteReport: %v", trial, err)
		}
		got := Blocks(buf.String())
		if len(got) != len(want) {
			t.Fatalf("trial %d len(got)=%d, want %d\nhtml:\n%s", trial, len(got), len(want), buf.String())
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("trial %d block %d: got %+v, want %+v", trial, i, got[i], want[i])
			}
		}
	}

	// Property 2: Unicode case-expansion (e.g. 'İ') never panics Blocks.
	for _, s := range []string{
		"İ<p>hi</p>",
		"İİİ<H1>x</H1><P>y</P>",
		strings.Repeat("İ", 50) + "<td class='a'>ok</td>",
		"<p>unclosed",
		"<div><pre>ignored</pre></div>",
	} {
		_ = Blocks(s)
	}

	// Property 3: WriteReport sanitizes unsafe Block.Tag values.
	var out bytes.Buffer
	_ = WriteReport(&out, "safe", []Block{{Tag: "p><script>alert(1)</script><p", Text: "x"}})
	if strings.Contains(out.String(), "<script>") {
		t.Fatalf("raw script tag injected via Block.Tag: %s", out.String())
	}
}
