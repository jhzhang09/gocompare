package archive

import (
	"bytes"
	"fmt"
	"math/rand"
	"testing"
)

func TestArchiveProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for trial := 0; trial < 100; trial++ {
		n := rng.Intn(8)
		entries := make([]Entry, 0, n)
		for i := 0; i < n; i++ {
			name := fmt.Sprintf("dir%d/file%d.bin", rng.Intn(3), i)
			if rng.Intn(4) == 0 {
				entries = append(entries, Entry{Name: name + "/", Dir: true})
				continue
			}
			data := make([]byte, rng.Intn(256))
			rng.Read(data)
			entries = append(entries, Entry{Name: name, Data: data})
		}

		zipBytes, err := Write("zip", entries)
		if err != nil {
			t.Fatalf("trial %d write zip: %v", trial, err)
		}
		if got := DetectFormat("unnamed", zipBytes); got != "zip" {
			t.Fatalf("trial %d DetectFormat(zip) = %q, want zip (len=%d)", trial, got, len(zipBytes))
		}
		decoded, err := Read("zip", zipBytes)
		if err != nil {
			t.Fatalf("trial %d read zip: %v", trial, err)
		}
		if len(decoded) != len(entries) {
			t.Fatalf("trial %d len(decoded)=%d, want %d", trial, len(decoded), len(entries))
		}
		for i := range entries {
			if decoded[i].Name != entries[i].Name || decoded[i].Dir != entries[i].Dir || !bytes.Equal(decoded[i].Data, entries[i].Data) {
				t.Fatalf("trial %d entry %d mismatch: got %+v want %+v", trial, i, decoded[i], entries[i])
			}
		}

		// Reflexivity: Compare(x, x) has only "same"
		for _, d := range Compare(decoded, decoded) {
			if d.Status != "same" {
				t.Fatalf("trial %d self-compare non-same: %+v", trial, d)
			}
		}
	}

	// Symmetry of Compare
	for trial := 0; trial < 50; trial++ {
		mk := func() []Entry {
			k := rng.Intn(5)
			out := make([]Entry, k)
			for i := 0; i < k; i++ {
				out[i] = Entry{Name: fmt.Sprintf("f%d", rng.Intn(6)), Data: []byte{byte(rng.Intn(4))}}
			}
			// Deduplicate names
			seen := map[string]bool{}
			var uniq []Entry
			for _, e := range out {
				if !seen[e.Name] {
					seen[e.Name] = true
					uniq = append(uniq, e)
				}
			}
			return uniq
		}
		a, b := mk(), mk()
		dab := Compare(a, b)
		dba := Compare(b, a)
		counts := func(ds []Diff) map[string]int {
			m := map[string]int{}
			for _, d := range ds {
				m[d.Status]++
			}
			return m
		}
		ca, cb := counts(dab), counts(dba)
		if ca["same"] != cb["same"] || ca["different"] != cb["different"] || ca["left_only"] != cb["right_only"] || ca["right_only"] != cb["left_only"] {
			t.Fatalf("trial %d symmetry broken: %v vs %v", trial, ca, cb)
		}
	}
}
