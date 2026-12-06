package document

import (
	"bytes"
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestDocumentEncodingAndConcurrencyProperties(t *testing.T) {
	ctx := context.Background()
	rng := rand.New(rand.NewSource(99))
	encodings := []string{"utf-8", "utf-16le", "utf-16be", "gbk", "latin1"}
	alphabet := []rune("abcABC123 \t!@#中文测试")

	// Property 1: Lossless round-trip across encodings x BOM x CRLF.
	for trial := 0; trial < 100; trial++ {
		enc := encodings[rng.Intn(len(encodings))]
		bom := (enc == "utf-8" || enc == "utf-16le" || enc == "utf-16be") && rng.Intn(2) == 0
		crlf := rng.Intn(2) == 0
		if enc == "latin1" {
			alphabet = []rune("abcABC123 \t!@#\u00e4\u00f6\u00fc")
		} else {
			alphabet = []rune("abcABC123 \t!@#中文测试")
		}
		nLines := 1 + rng.Intn(5)
		var buf bytes.Buffer
		for i := 0; i < nLines; i++ {
			nRunes := rng.Intn(12)
			for j := 0; j < nRunes; j++ {
				buf.WriteRune(alphabet[rng.Intn(len(alphabet))])
			}
			if i < nLines-1 || rng.Intn(2) == 0 {
				if crlf {
					buf.WriteString("\r\n")
				} else {
					buf.WriteByte('\n')
				}
			}
		}
		normText := string(bytes.ReplaceAll(buf.Bytes(), []byte("\r\n"), []byte("\n")))
		raw, err := encodeText(buf.String(), enc, bom)
		if err != nil {
			t.Fatalf("trial %d encode %s: %v", trial, enc, err)
		}
		p := filepath.Join(t.TempDir(), "doc.txt")
		if err := os.WriteFile(p, raw, 0o640); err != nil {
			t.Fatal(err)
		}

		var f *File
		if enc == "latin1" || (!bom && (enc == "utf-16le" || enc == "utf-16be")) {
			f, err = ReadEncoded(ctx, p, enc)
		} else {
			f, err = ReadDetected(ctx, p)
		}
		if err != nil {
			t.Fatalf("trial %d read %s: %v", trial, enc, err)
		}
		if f.Text != normText {
			t.Fatalf("trial %d text mismatch (%s): got %q want %q", trial, enc, f.Text, normText)
		}
		if _, err := f.Save(ctx, f.Text); err != nil {
			t.Fatalf("trial %d save %s: %v", trial, enc, err)
		}
		after, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(after, raw) {
			t.Fatalf("trial %d round-trip byte mismatch (%s): got %x want %x", trial, enc, after, raw)
		}
	}

	// Property 2: Unpaired UTF-16 surrogates are always rejected.
	for _, bad := range [][]byte{
		{0xff, 0xfe, 0x00, 0xd8},             // lone high LE
		{0xff, 0xfe, 0x00, 0xdc},             // lone low LE
		{0xfe, 0xff, 0xd8, 0x00},             // lone high BE
		{0xff, 0xfe, 0x00, 0xd8, 0x41, 0x00}, // high followed by 'A'
	} {
		p := filepath.Join(t.TempDir(), "bad16.txt")
		_ = os.WriteFile(p, bad, 0o600)
		if _, err := ReadDetected(ctx, p); err == nil {
			t.Fatalf("accepted unpaired UTF-16 surrogate: %x", bad)
		}
	}

	// Property 3: External modification causes ErrChanged; Backup preserves exact raw bytes; SaveAs never overwrites.
	for _, useHardlink := range []bool{true, false} {
		origLink := linkFile
		if !useHardlink {
			linkFile = func(string, string) error { return errors.New("unsupported") }
		}
		dir := t.TempDir()
		src := filepath.Join(dir, "src.txt")
		origBytes := []byte("hello\r\nworld\r\n")
		_ = os.WriteFile(src, origBytes, 0o640)
		f, err := ReadDetected(ctx, src)
		if err != nil {
			linkFile = origLink
			t.Fatal(err)
		}
		existing := filepath.Join(dir, "existing.txt")
		_ = os.WriteFile(existing, []byte("keep"), 0o600)
		if _, err := f.SaveAs(ctx, existing, "new"); err == nil {
			linkFile = origLink
			t.Fatal("SaveAs overwrote existing file")
		}
		if b, _ := os.ReadFile(existing); string(b) != "keep" {
			linkFile = origLink
			t.Fatal("existing file modified")
		}
		bakDir := filepath.Join(dir, "bakdir")
		bakPath, err := f.Backup(ctx, bakDir)
		if err != nil {
			linkFile = origLink
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(bakPath); !bytes.Equal(b, origBytes) {
			linkFile = origLink
			t.Fatalf("Backup mismatch: %q vs %q", b, origBytes)
		}
		_ = os.WriteFile(src, []byte("external"), 0o640)
		if _, err := f.Save(ctx, "mine"); !errors.Is(err, ErrChanged) {
			linkFile = origLink
			t.Fatalf("expected ErrChanged, got %v", err)
		}
		linkFile = origLink
	}
}
