package regfile

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
)

func encodeUTF16LEWithBOM(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(u)*2)
	out[0], out[1] = 0xff, 0xfe
	for i, c := range u {
		binary.LittleEndian.PutUint16(out[2+i*2:], c)
	}
	return out
}

func TestRegFileProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(55))
	headers := []string{"Windows Registry Editor Version 5.00", "REGEDIT4"}
	specialNames := []string{`a=b`, `quote"name`, `slash\name`, `normal`, `x=\"y`}

	for trial := 0; trial < 80; trial++ {
		hdr := headers[trial%2]
		var sb strings.Builder
		sb.WriteString(hdr + "\r\n")
		sb.WriteString("; comment ending in backslash \\\r\n")
		want := map[string]string{}

		nKeys := 1 + rng.Intn(4)
		for k := 0; k < nKeys; k++ {
			key := fmt.Sprintf(`HKEY_CURRENT_USER\Software\Test\K%d`, k)
			sb.WriteString("[" + key + "]\r\n")
			nVals := 1 + rng.Intn(4)
			for v := 0; v < nVals; v++ {
				rawName := specialNames[rng.Intn(len(specialNames))] + fmt.Sprintf("%d", v)
				escName := strings.ReplaceAll(strings.ReplaceAll(rawName, `\`, `\\`), `"`, `\"`)
				data := fmt.Sprintf(`"val-%d"`, rng.Intn(10))
				if rng.Intn(3) == 0 {
					// Hex continuation line
					sb.WriteString(fmt.Sprintf(`"%s"=hex:01,02,\`+"\r\n  03,04\r\n", escName))
					want[strings.ToLower(key+`\`+rawName)] = "hex:01,02,03,04"
				} else {
					sb.WriteString(fmt.Sprintf(`"%s"=%s`+"\r\n", escName, data))
					want[strings.ToLower(key+`\`+rawName)] = data
				}
			}
		}

		var rawBytes []byte
		switch trial % 3 {
		case 0:
			rawBytes = encodeUTF16LEWithBOM(sb.String())
		case 1:
			rawBytes = append([]byte{0xef, 0xbb, 0xbf}, []byte(sb.String())...)
		default:
			rawBytes = []byte(sb.String())
		}
		text, err := Decode(rawBytes)
		if err != nil {
			t.Fatalf("trial %d Decode: %v", trial, err)
		}
		vals, err := Parse(text)
		if err != nil {
			t.Fatalf("trial %d Parse: %v\ntext:\n%s", trial, err, text)
		}
		if len(vals) != len(want) {
			t.Fatalf("trial %d len(vals)=%d, want %d", trial, len(vals), len(want))
		}
		for _, v := range vals {
			k := strings.ToLower(v.Key + `\` + v.Name)
			if want[k] != v.Data {
				t.Fatalf("trial %d %s = %q, want %q", trial, k, v.Data, want[k])
			}
		}

		// Case-insensitive reflexivity & no secret value leakage in DiffDetails
		upperVals := make([]Value, len(vals))
		for i, v := range vals {
			upperVals[i] = Value{Key: strings.ToUpper(v.Key), Name: strings.ToUpper(v.Name), Data: v.Data}
		}
		if d := DiffDetails(vals, upperVals); len(d) != 0 {
			t.Fatalf("trial %d case-insensitive diff non-empty: %+v", trial, d)
		}
	}

	// Secret value data never appears in DiffDetails.Path
	left := []Value{{Key: `HKCU\App`, Name: "Secret", Data: `"TOP_SECRET_VALUE"`}}
	right := []Value{{Key: `HKCU\App`, Name: "Secret", Data: `"OTHER_SECRET"`}}
	for _, d := range DiffDetails(left, right) {
		if strings.Contains(d.Path, "TOP_SECRET_VALUE") || strings.Contains(d.Path, "OTHER_SECRET") {
			t.Fatalf("DiffDetails leaked value data: %+v", d)
		}
	}
}
