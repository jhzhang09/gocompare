package workspace

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceSessionAndBundleProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(66))
	kinds := []string{"", "text", "directory", "merge"}

	for trial := 0; trial < 40; trial++ {
		root := t.TempDir()
		workDir := filepath.Join(root, "work")
		sessDir := filepath.Join(root, "sessions")
		_ = os.MkdirAll(workDir, 0o755)
		_ = os.MkdirAll(sessDir, 0o755)
		t.Chdir(workDir)

		s := Session{
			Kind:            kinds[rng.Intn(len(kinds))],
			Version:         1,
			Left:            "rel/left.txt",
			Right:           filepath.Join(root, "abs_right.txt"),
			Wrap:            rng.Intn(2) == 0,
			IgnoreSpace:     rng.Intn(2) == 0,
			DirectoryFilter: "*.go",
			CompareMode:     rng.Intn(2) == 0,
			CompareTime:     rng.Intn(2) == 0,
			FollowLinks:     rng.Intn(2) == 0,
		}
		if rng.Intn(2) == 0 {
			s.Base = "rel/base.txt"
			s.Output = "rel/out.txt"
		}

		sessPath := filepath.Join(sessDir, "test.gocompare")
		if err := Write(sessPath, s); err != nil {
			t.Fatalf("trial %d Write: %v", trial, err)
		}
		got, err := Read(sessPath)
		if err != nil {
			t.Fatalf("trial %d Read: %v", trial, err)
		}
		wd, _ := os.Getwd()
		if got.Left != filepath.Join(wd, "rel", "left.txt") {
			t.Fatalf("trial %d Left=%q, want under %q", trial, got.Left, wd)
		}
		if s.Base != "" && got.Base != filepath.Join(wd, "rel", "base.txt") {
			t.Fatalf("trial %d Base=%q, want under %q", trial, got.Base, wd)
		}
		if s.Output != "" && got.Output != filepath.Join(wd, "rel", "out.txt") {
			t.Fatalf("trial %d Output=%q, want under %q", trial, got.Output, wd)
		}
		if got.Wrap != s.Wrap || got.IgnoreSpace != s.IgnoreSpace || got.CompareMode != s.CompareMode || got.CompareTime != s.CompareTime || got.FollowLinks != s.FollowLinks {
			t.Fatalf("trial %d options lost: got %+v want %+v", trial, got, s)
		}

		bundlePath := filepath.Join(sessDir, "bundle.gocompare-ws")
		if err := Autosave(bundlePath, []Session{s}); err != nil {
			t.Fatalf("trial %d Autosave: %v", trial, err)
		}
		b, err := Recover(bundlePath)
		if err != nil || len(b.Sessions) != 1 || b.Sessions[0].Left != got.Left {
			t.Fatalf("trial %d Recover: %+v %v", trial, b, err)
		}
	}
}
