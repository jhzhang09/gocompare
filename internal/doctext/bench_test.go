package doctext

import (
	"strings"
	"testing"
)

func BenchmarkRTFLarge(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`{\rtf1\ansi `)
	for i := 0; i < 5000; i++ {
		sb.WriteString(`\par hello world `)
	}
	sb.WriteByte('}')
	data := []byte(sb.String())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := RTF(data)
		if err != nil || len(out) == 0 {
			b.Fatalf("unexpected: %v", err)
		}
	}
}
