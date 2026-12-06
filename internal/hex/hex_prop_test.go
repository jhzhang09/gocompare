package hex

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestHexProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(707))

	for trial := 0; trial < 80; trial++ {
		a := make([]byte, rng.Intn(120))
		b := make([]byte, rng.Intn(120))
		rng.Read(a)
		rng.Read(b)
		size := 1 + rng.Intn(32)

		// Diff symmetry & reconstruction
		dab := Diff(a, b, size)
		dba := Diff(b, a, size)
		if len(dab) != len(dba) {
			t.Fatalf("trial %d asymmetric diff count", trial)
		}
		for i := range dab {
			if dab[i].Offset != dba[i].Offset || !bytes.Equal(dab[i].Left, dba[i].Right) || !bytes.Equal(dab[i].Right, dba[i].Left) {
				t.Fatalf("trial %d asymmetric chunk %d", trial, i)
			}
		}

		// Buffer Insert/Delete/Undo invertibility
		buf := New(a)
		snap := buf.Bytes()
		off := 0
		if len(a) > 0 {
			off = rng.Intn(len(a) + 1)
		}
		ins := make([]byte, rng.Intn(16))
		rng.Read(ins)
		buf.Insert(off, ins)
		if !buf.Undo() || !bytes.Equal(buf.Bytes(), snap) {
			t.Fatalf("trial %d Insert->Undo failed", trial)
		}
		if len(a) > 0 {
			delOff := rng.Intn(len(a))
			delN := rng.Intn(len(a) - delOff + 1)
			buf.Delete(delOff, delN)
			if !buf.Undo() || !bytes.Equal(buf.Bytes(), snap) {
				t.Fatalf("trial %d Delete->Undo failed", trial)
			}
		}
	}
}
