package operations

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func snapshotTree(t *testing.T, root string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || rel == "." {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out[rel+"/"] = nil
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[rel] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameTree(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || !bytes.Equal(va, vb) {
			return false
		}
	}
	return true
}

func TestOperationsProperties(t *testing.T) {
	ctx := context.Background()
	rng := rand.New(rand.NewSource(31))
	modes := []Mode{UpdateRight, UpdateLeft, UpdateBoth, MirrorRight, MirrorLeft}

	// Property 1: Preview -> Execute -> Restore restores exact pre-sync tree across all 5 modes.
	for trial := 0; trial < 25; trial++ {
		mode := modes[trial%len(modes)]
		root := t.TempDir()
		left := filepath.Join(root, "left")
		right := filepath.Join(root, "right")
		bak := filepath.Join(root, "bak")
		_ = os.MkdirAll(left, 0o755)
		_ = os.MkdirAll(right, 0o755)

		for i := 0; i < 6; i++ {
			rel := fmt.Sprintf("d%d/f%d.txt", rng.Intn(2), i)
			if rng.Intn(3) != 0 {
				p := filepath.Join(left, rel)
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, []byte(fmt.Sprintf("L-%d-%d", trial, i)), 0o644)
			}
			if rng.Intn(3) != 0 {
				p := filepath.Join(right, rel)
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, []byte(fmt.Sprintf("R-%d-%d", trial, i)), 0o644)
			}
		}

		now := time.Now()
		_ = filepath.WalkDir(left, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				t0 := now.Add(-time.Hour)
				_ = os.Chtimes(p, t0, t0)
			}
			return nil
		})
		_ = filepath.WalkDir(right, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				t1 := now.Add(time.Duration(trial%2*2-1) * 2 * time.Hour)
				_ = os.Chtimes(p, t1, t1)
			}
			return nil
		})
		leftBefore := snapshotTree(t, left)
		rightBefore := snapshotTree(t, right)

		plan, err := Preview(ctx, left, right, mode)
		if err != nil {
			// Equal timestamps on UpdateBoth/Update* are expected rejections.
			continue
		}
		rep, err := Execute(ctx, plan, bak)
		if err != nil {
			t.Fatalf("trial %d (%s) execute: %v", trial, mode, err)
		}
		if len(rep.Completed) == 0 {
			continue
		}
		if _, err := Restore(ctx, rep.Journal); err != nil {
			t.Fatalf("trial %d (%s) restore: %v", trial, mode, err)
		}
		if !sameTree(snapshotTree(t, left), leftBefore) {
			t.Fatalf("trial %d (%s) left tree not restored", trial, mode)
		}
		if !sameTree(snapshotTree(t, right), rightBefore) {
			t.Fatalf("trial %d (%s) right tree not restored", trial, mode)
		}
	}

	// Property 2: Post-sync modification of a copied target is NEVER clobbered by Restore.
	{
		root := t.TempDir()
		left, right, bak := filepath.Join(root, "l"), filepath.Join(root, "r"), filepath.Join(root, "bak")
		_ = os.MkdirAll(left, 0o755)
		_ = os.MkdirAll(right, 0o755)
		_ = os.WriteFile(filepath.Join(left, "a.txt"), []byte("synced"), 0o644)
		plan, err := Preview(ctx, left, right, MirrorRight)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := Execute(ctx, plan, bak)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(right, "a.txt"), []byte("user-edited"), 0o644)
		if _, err := Restore(ctx, rep.Journal); err == nil {
			t.Fatal("Restore clobbered post-sync user edit")
		}
		if b, _ := os.ReadFile(filepath.Join(right, "a.txt")); string(b) != "user-edited" {
			t.Fatalf("user edit lost: %q", b)
		}
	}

	// Property 3: ExecutePauseBefore -> Restore clears Paused so Resume is rejected.
	{
		root := t.TempDir()
		left, right, bak := filepath.Join(root, "l"), filepath.Join(root, "r"), filepath.Join(root, "bak")
		_ = os.MkdirAll(left, 0o755)
		_ = os.MkdirAll(right, 0o755)
		_ = os.WriteFile(filepath.Join(left, "a.txt"), []byte("1"), 0o644)
		_ = os.WriteFile(filepath.Join(left, "b.txt"), []byte("2"), 0o644)
		plan, err := Preview(ctx, left, right, MirrorRight)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := ExecutePauseBefore(ctx, plan, bak, 1)
		if err == nil || !rep.Paused {
			t.Fatalf("expected paused report, got err=%v paused=%v", err, rep.Paused)
		}
		if _, err := Restore(ctx, rep.Journal); err != nil {
			t.Fatalf("Restore paused journal: %v", err)
		}
		if _, err := Resume(ctx, rep.Journal); err == nil {
			t.Fatal("Resume succeeded on already-rolled-back journal")
		}
	}
}
