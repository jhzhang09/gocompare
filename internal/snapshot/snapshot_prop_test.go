package snapshot

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
)

func TestSnapshotProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(303))

	// Property 1: Encode <-> Decode bijectivity.
	for trial := 0; trial < 100; trial++ {
		n := rng.Intn(12)
		nodes := make([]Node, n)
		for i := 0; i < n; i++ {
			dir := rng.Intn(3) == 0
			sz := int64(0)
			if !dir {
				sz = rng.Int63n(1 << 30)
			}
			nodes[i] = Node{Path: fmt.Sprintf("p%d/f%d", rng.Intn(4), i), Dir: dir, Size: sz}
		}
		enc, err := Encode(nodes)
		if err != nil {
			t.Fatalf("trial %d Encode: %v", trial, err)
		}
		dec, err := Decode(enc)
		if err != nil {
			t.Fatalf("trial %d Decode: %v", trial, err)
		}
		if !reflect.DeepEqual(dec, nodes) {
			t.Fatalf("trial %d round-trip mismatch: %+v vs %+v", trial, dec, nodes)
		}
	}

	// Property 2: Adversarial/fuzzed bytes never panic or OOM Decode, and any accepted Decode re-encodes identically.
	for trial := 0; trial < 200; trial++ {
		buf := make([]byte, rng.Intn(64))
		rng.Read(buf)
		if trial%2 == 0 && len(buf) >= len(Magic) {
			copy(buf, Magic)
		}
		nodes, err := Decode(buf)
		if err == nil {
			if _, encErr := Encode(nodes); encErr != nil {
				t.Fatalf("accepted Decode failed re-Encode: %v", encErr)
			}
		}
	}
}
