package media

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand"
	"testing"
	"unicode/utf16"
)

func putSynchsafe(n int) []byte {
	return []byte{
		byte((n >> 21) & 0x7f),
		byte((n >> 14) & 0x7f),
		byte((n >> 7) & 0x7f),
		byte(n & 0x7f),
	}
}

func buildID3Frame(version byte, id, text string, enc byte) []byte {
	var payload []byte
	payload = append(payload, enc)
	switch enc {
	case 0, 3:
		payload = append(payload, []byte(text)...)
	case 1:
		payload = append(payload, 0xff, 0xfe)
		for _, u := range utf16.Encode([]rune(text)) {
			var b [2]byte
			binary.LittleEndian.PutUint16(b[:], u)
			payload = append(payload, b[:]...)
		}
	case 2:
		for _, u := range utf16.Encode([]rune(text)) {
			var b [2]byte
			binary.BigEndian.PutUint16(b[:], u)
			payload = append(payload, b[:]...)
		}
	}
	var out bytes.Buffer
	out.WriteString(id)
	if version == 4 {
		out.Write(putSynchsafe(len(payload)))
	} else {
		var sz [4]byte
		binary.BigEndian.PutUint32(sz[:], uint32(len(payload)))
		out.Write(sz[:])
	}
	out.Write([]byte{0, 0})
	out.Write(payload)
	return out.Bytes()
}

func TestMediaID3Properties(t *testing.T) {
	rng := rand.New(rand.NewSource(77))
	for trial := 0; trial < 100; trial++ {
		ver := byte(3)
		if trial%2 == 0 {
			ver = 4
		}
		enc := byte(rng.Intn(4))
		title := fmt.Sprintf("Title-%d", trial)
		artist := fmt.Sprintf("Artist-%d", trial)
		album := fmt.Sprintf("Album-%d", trial)
		if enc == 1 || enc == 2 || enc == 3 {
			title += "-中文"
		}
		var body bytes.Buffer
		flags := byte(0)
		if rng.Intn(2) == 0 {
			flags |= 0x40 // extended header
			if ver == 4 {
				body.Write(putSynchsafe(6))
				body.Write([]byte{0, 0})
			} else {
				body.Write([]byte{0, 0, 0, 6, 0, 0, 0, 0, 0, 0})
			}
		}
		body.Write(buildID3Frame(ver, "TIT2", title, enc))
		body.Write(buildID3Frame(ver, "TPE1", artist, enc))
		body.Write(buildID3Frame(ver, "TALB", album, enc))

		var hdr bytes.Buffer
		hdr.WriteString("ID3")
		hdr.WriteByte(ver)
		hdr.WriteByte(0)
		hdr.WriteByte(flags)
		hdr.Write(putSynchsafe(body.Len()))
		hdr.Write(body.Bytes())

		tags, err := ReadID3v2(hdr.Bytes())
		if err != nil {
			t.Fatalf("trial %d (v2.%d enc=%d): %v", trial, ver, enc, err)
		}
		if tags.Title != title || tags.Artist != artist || tags.Album != album {
			t.Fatalf("trial %d mismatch: got %+v, want %q/%q/%q", trial, tags, title, artist, album)
		}
	}

	// Fuzz safety: arbitrary truncated/random bytes never panic ReadID3v2.
	for trial := 0; trial < 300; trial++ {
		buf := make([]byte, rng.Intn(128))
		rng.Read(buf)
		if trial%3 == 0 && len(buf) >= 3 {
			copy(buf[:3], "ID3")
		}
		_, _ = ReadID3v2(buf)
	}
}
