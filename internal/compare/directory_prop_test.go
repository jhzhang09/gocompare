package compare

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDirectoryCompareProperties(t *testing.T) {
	ctx := context.Background()
	rng := rand.New(rand.NewSource(404))

	// Property 1: Determinism & Symmetry (LeftOnly <-> RightOnly, Same <-> Same, Different <-> Different).
	for trial := 0; trial < 25; trial++ {
		root := t.TempDir()
		lDir := filepath.Join(root, "l")
		rDir := filepath.Join(root, "r")
		_ = os.MkdirAll(lDir, 0o755)
		_ = os.MkdirAll(rDir, 0o755)
		for i := 0; i < 8; i++ {
			rel := fmt.Sprintf("sub%d/f%d.txt", rng.Intn(2), i)
			if rng.Intn(3) != 0 {
				p := filepath.Join(lDir, rel)
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, []byte(fmt.Sprintf("v-%d", rng.Intn(3))), 0o644)
			}
			if rng.Intn(3) != 0 {
				p := filepath.Join(rDir, rel)
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, []byte(fmt.Sprintf("v-%d", rng.Intn(3))), 0o644)
			}
		}
		lr, err := Directories(ctx, lDir, rDir)
		if err != nil {
			t.Fatal(err)
		}
		lr2, err := Directories(ctx, lDir, rDir)
		if err != nil {
			t.Fatal(err)
		}
		rl, err := Directories(ctx, rDir, lDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(lr) != len(lr2) || len(lr) != len(rl) {
			t.Fatalf("trial %d len mismatch", trial)
		}
		for i := range lr {
			if lr[i].Path != lr2[i].Path || lr[i].Status != lr2[i].Status {
				t.Fatalf("trial %d non-deterministic at %d", trial, i)
			}
			switch lr[i].Status {
			case LeftOnly:
				if rl[i].Status != RightOnly {
					t.Fatalf("trial %d symmetry broken at %s: %s vs %s", trial, lr[i].Path, lr[i].Status, rl[i].Status)
				}
			case RightOnly:
				if rl[i].Status != LeftOnly {
					t.Fatalf("trial %d symmetry broken at %s: %s vs %s", trial, lr[i].Path, lr[i].Status, rl[i].Status)
				}
			default:
				if lr[i].Status != rl[i].Status {
					t.Fatalf("trial %d symmetry broken at %s: %s vs %s", trial, lr[i].Path, lr[i].Status, rl[i].Status)
				}
			}
		}
	}

	// Property 2: Unreadable subdir is never silently dropped under Filter with KeepParents=false.
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		root := t.TempDir()
		lDir := filepath.Join(root, "l")
		rDir := filepath.Join(root, "r")
		secret := filepath.Join(lDir, "secret")
		_ = os.MkdirAll(secret, 0o755)
		_ = os.MkdirAll(filepath.Join(rDir, "secret"), 0o755)
		if err := os.Chmod(secret, 0o000); err == nil {
			defer os.Chmod(secret, 0o755)
			rows, err := CompareDirectories(ctx, lDir, rDir, ScanOptions{Filter: "*.go", KeepParents: false})
			if err != nil {
				t.Fatal(err)
			}
			foundFailed := false
			for _, row := range rows {
				if row.Path == "secret" && row.Status == Failed {
					foundFailed = true
				}
			}
			if !foundFailed {
				t.Fatalf("unreadable subdir silently dropped under filter: %+v", rows)
			}
		}
	}
}
