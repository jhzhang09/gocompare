package compare

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkCompareDirectories200Files(b *testing.B) {
	root := b.TempDir()
	left := filepath.Join(root, "left")
	right := filepath.Join(root, "right")
	if err := os.MkdirAll(left, 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.MkdirAll(right, 0o755); err != nil {
		b.Fatal(err)
	}
	payload := bytes.Repeat([]byte("0123456789abcdef"), 1024) // 16 KiB
	for i := 0; i < 200; i++ {
		name := fmt.Sprintf("file_%03d.bin", i)
		if err := os.WriteFile(filepath.Join(left, name), payload, 0o644); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(right, name), payload, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, err := Directories(ctx, left, right)
		if err != nil || len(rows) != 200 {
			b.Fatalf("unexpected: %v %d", err, len(rows))
		}
	}
}
