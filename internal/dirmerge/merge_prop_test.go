package dirmerge

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestDirMergeProperties(t *testing.T) {
	ctx := context.Background()
	rng := rand.New(rand.NewSource(7))

	genTree := func(dir string, files map[string][]byte) {
		for rel, data := range files {
			full := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Property 1: One-sided changes in Three(base, side, base) and Three(base, base, side) never conflict.
	for trial := 0; trial < 40; trial++ {
		root := t.TempDir()
		baseDir := filepath.Join(root, "base")
		sideDir := filepath.Join(root, "side")
		_ = os.MkdirAll(baseDir, 0o755)
		_ = os.MkdirAll(sideDir, 0o755)

		baseFiles := map[string][]byte{}
		sideFiles := map[string][]byte{}
		for i := 0; i < 6; i++ {
			rel := fmt.Sprintf("sub%d/f%d.txt", rng.Intn(2), i)
			if rng.Intn(3) != 0 {
				baseFiles[rel] = []byte(fmt.Sprintf("line1\nbase-%d\n", rng.Intn(3)))
			}
			if rng.Intn(3) != 0 {
				sideFiles[rel] = []byte(fmt.Sprintf("line1\nside-%d\n", rng.Intn(3)))
			}
		}
		genTree(baseDir, baseFiles)
		genTree(sideDir, sideFiles)

		for _, dirs := range [][3]string{{baseDir, sideDir, baseDir}, {baseDir, baseDir, sideDir}} {
			decs, err := Three(ctx, dirs[0], dirs[1], dirs[2])
			if err != nil {
				t.Fatalf("trial %d Three: %v", trial, err)
			}
			for _, d := range decs {
				if d.Kind == KindConflict {
					t.Fatalf("trial %d unexpected conflict on one-sided change: %+v", trial, d)
				}
			}
			outDir := t.TempDir()
			if err := Write(ctx, outDir, decs); err != nil {
				t.Fatalf("trial %d Write: %v", trial, err)
			}
		}
	}

	// Property 2: Traversal / non-local paths are always rejected before writing anything.
	for _, bad := range []string{"../escape", ".", "/abs/path", "a/../../b"} {
		dest := t.TempDir()
		err := Write(ctx, dest, []Decision{
			{Path: "good.txt", Kind: KindLeft, Data: []byte("ok")},
			{Path: bad, Kind: KindLeft, Data: []byte("bad")},
		})
		if err == nil {
			t.Fatalf("expected error for non-local path %q", bad)
		}
		entries, _ := os.ReadDir(dest)
		if len(entries) != 0 {
			t.Fatalf("partial write on invalid path %q: %v", bad, entries)
		}
	}

	// Property 3: Prefix file/directory collisions are rejected before creating any file.
	{
		dest := t.TempDir()
		err := Write(ctx, dest, []Decision{
			{Path: "a", Kind: KindLeft, Data: []byte("file")},
			{Path: "a/b", Kind: KindRight, Data: []byte("nested")},
		})
		if err == nil {
			t.Fatal("expected file/dir collision error")
		}
		entries, _ := os.ReadDir(dest)
		if len(entries) != 0 {
			t.Fatalf("half-written output on collision: %v", entries)
		}
	}

	// Property 4: Two-way merge of identical trees produces no conflicts and preserves exact bytes.
	{
		root := t.TempDir()
		l := filepath.Join(root, "l")
		r := filepath.Join(root, "r")
		files := map[string][]byte{"a.txt": []byte("hello\n"), "bin.dat": {0, 1, 2, 3}}
		genTree(l, files)
		genTree(r, files)
		decs, err := Two(ctx, l, r)
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		if err := Write(ctx, out, decs); err != nil {
			t.Fatal(err)
		}
		for rel, want := range files {
			got, err := os.ReadFile(filepath.Join(out, rel))
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("%s: got %q (%v), want %q", rel, got, err, want)
			}
		}
	}
}
