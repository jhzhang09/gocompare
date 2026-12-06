package script

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScriptProperties(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	_ = os.WriteFile(a, []byte("hello\n"), 0o644)
	_ = os.WriteFile(b, []byte("world\n"), 0o644)

	var out bytes.Buffer
	code, err := Execute(ctx, "# comment\n\ncompare "+a+" "+a+"\n", &out)
	if err != nil || code != 0 {
		t.Fatalf("identical compare: code=%d err=%v", code, err)
	}
	out.Reset()
	code, err = Execute(ctx, "compare "+a+" "+b+"\n", &out)
	if err != nil || code != 1 {
		t.Fatalf("diff compare: code=%d err=%v", code, err)
	}
	out.Reset()
	code, err = Execute(ctx, "hex "+a+" "+b+"\n", &out)
	if err != nil || code != 1 {
		t.Fatalf("hex diff: code=%d err=%v", code, err)
	}
	// Oversized hex (>16 MiB) must fail with code 2.
	big := filepath.Join(dir, "big.bin")
	_ = os.WriteFile(big, make([]byte, maxHexBytes+1), 0o644)
	if code, err := Execute(ctx, "hex "+big+" "+a+"\n", &out); code != 2 || err == nil {
		t.Fatalf("oversized hex accepted: code=%d err=%v", code, err)
	}
}
