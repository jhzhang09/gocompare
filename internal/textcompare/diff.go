package textcompare

import (
	"fmt"
	"sort"
)

func diffLines(a, b []string, algorithm Algorithm) ([]Hunk, error) {
	switch algorithm {
	case "", Myers:
		return myers(a, b), nil
	case Patience:
		return patience(a, b), nil
	case Histogram:
		return histogram(a, b), nil
	default:
		return nil, fmt.Errorf("unknown diff algorithm: %s", algorithm)
	}
}

func internLines(a, b []string) ([]int, []int, int) {
	capHint := len(a)
	if len(b) > capHint {
		capHint = len(b)
	}
	ids := make(map[string]int, capHint)
	ai := make([]int, len(a))
	for i, s := range a {
		id, ok := ids[s]
		if !ok {
			id = len(ids)
			ids[s] = id
		}
		ai[i] = id
	}
	bi := make([]int, len(b))
	for i, s := range b {
		id, ok := ids[s]
		if !ok {
			id = len(ids)
			ids[s] = id
		}
		bi[i] = id
	}
	return ai, bi, len(ids)
}

func myers(a, b []string) []Hunk {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	aTrim := a[prefix : len(a)-suffix]
	bTrim := b[prefix : len(b)-suffix]
	if len(aTrim) == 0 && len(bTrim) == 0 {
		return nil
	}
	if len(aTrim) == 0 {
		return []Hunk{{prefix, prefix, prefix, prefix + len(bTrim)}}
	}
	if len(bTrim) == 0 {
		return []Hunk{{prefix, prefix + len(aTrim), prefix, prefix}}
	}
	ai, bi, _ := internLines(aTrim, bTrim)
	var hunks []Hunk
	myersRec(ai, bi, prefix, prefix, &hunks)
	return coalesce(hunks)
}

const smallMyersLimit = 128

func myersRec(a, b []int, aOff, bOff int, out *[]Hunk) {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	a = a[prefix : len(a)-suffix]
	b = b[prefix : len(b)-suffix]
	aOff += prefix
	bOff += prefix
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return
	}
	if n == 0 {
		*out = append(*out, Hunk{aOff, aOff, bOff, bOff + m})
		return
	}
	if m == 0 {
		*out = append(*out, Hunk{aOff, aOff + n, bOff, bOff})
		return
	}
	if n+m <= smallMyersLimit {
		hunks := myersSmall(a, b)
		for _, h := range hunks {
			*out = append(*out, Hunk{h.LeftStart + aOff, h.LeftEnd + aOff, h.RightStart + bOff, h.RightEnd + bOff})
		}
		return
	}
	x0, y0, x1, y1 := findMiddleSnake(a, b)
	myersRec(a[:x0], b[:y0], aOff, bOff, out)
	myersRec(a[x1:], b[y1:], aOff+x1, bOff+y1, out)
}

// findMiddleSnake uses Myers (1986) linear-space bidirectional search to locate
// a middle snake (x0, y0) -> (x1, y1) in O((N+M)D) time and O(N+M) space.
func findMiddleSnake(a, b []int) (int, int, int, int) {
	n, m := len(a), len(b)
	maxD := (n + m + 1) / 2
	delta := n - m
	odd := (delta & 1) != 0
	offset := maxD + 1
	vf := make([]int, 2*maxD+3)
	vb := make([]int, 2*maxD+3)

	for d := 0; d <= maxD; d++ {
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && vf[offset+k-1] < vf[offset+k+1]) {
				x = vf[offset+k+1]
			} else {
				x = vf[offset+k-1] + 1
			}
			y := x - k
			x0, y0 := x, y
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			vf[offset+k] = x
			if odd {
				c := delta - k
				if c >= -(d-1) && c <= d-1 && x >= n-vb[offset+c] {
					return x0, y0, x, y
				}
			}
		}
		for c := -d; c <= d; c += 2 {
			var xRev int
			if c == -d || (c != d && vb[offset+c-1] < vb[offset+c+1]) {
				xRev = vb[offset+c+1]
			} else {
				xRev = vb[offset+c-1] + 1
			}
			yRev := xRev - c
			uRev := xRev
			for xRev < n && yRev < m && a[n-1-xRev] == b[m-1-yRev] {
				xRev++
				yRev++
			}
			vb[offset+c] = xRev
			if !odd {
				k := delta - c
				if k >= -d && k <= d && vf[offset+k] >= n-xRev {
					return n - xRev, m - (xRev - c), n - uRev, m - (uRev - c)
				}
			}
		}
	}
	return 0, 0, n, m
}

func myersSmall(a, b []int) []Hunk {
	n, m := len(a), len(b)
	max := n + m
	offset := max
	v := make([]int, 2*max+1)
	// Compact triangular trace: round d only reads k in [-d, d] from v.
	traceOffsets := make([]int, max+1)
	traceBuf := make([]int, 0, (max+1)*16)
	var found int
	done := false
	for d := 0; d <= max && !done; d++ {
		traceOffsets[d] = len(traceBuf)
		traceBuf = append(traceBuf, v[offset-d:offset+d+1]...)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				found = d
				done = true
				break
			}
		}
	}
	if !done {
		return []Hunk{{0, n, 0, m}}
	}
	return backtrackCompact(traceBuf, traceOffsets, found, n, m)
}

func backtrackCompact(traceBuf []int, traceOffsets []int, d, n, m int) []Hunk {
	x, y := n, m
	type edit struct {
		del  bool
		x, y int
	}
	edits := make([]edit, 0, d)
	for d > 0 {
		base := traceOffsets[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && traceBuf[base+d+k-1] < traceBuf[base+d+k+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := traceBuf[base+d+prevK]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
		}
		if x == prevX {
			y--
			edits = append(edits, edit{del: false, x: x, y: y})
		} else {
			x--
			edits = append(edits, edit{del: true, x: x, y: y})
		}
		d--
	}
	var hunks []Hunk
	var current *Hunk
	flush := func() {
		if current != nil {
			hunks = append(hunks, *current)
			current = nil
		}
	}
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		extends := current != nil && e.x == current.LeftEnd && e.y == current.RightEnd
		if !extends {
			flush()
			if e.del {
				current = &Hunk{LeftStart: e.x, LeftEnd: e.x + 1, RightStart: e.y, RightEnd: e.y}
			} else {
				current = &Hunk{LeftStart: e.x, LeftEnd: e.x, RightStart: e.y, RightEnd: e.y + 1}
			}
			continue
		}
		if e.del {
			current.LeftEnd = e.x + 1
		} else {
			current.RightEnd = e.y + 1
		}
	}
	flush()
	return hunks
}

func coalesce(hunks []Hunk) []Hunk {
	if len(hunks) == 0 {
		return nil
	}
	out := []Hunk{hunks[0]}
	for _, h := range hunks[1:] {
		last := &out[len(out)-1]
		if h.LeftStart <= last.LeftEnd && h.RightStart <= last.RightEnd {
			if h.LeftEnd > last.LeftEnd {
				last.LeftEnd = h.LeftEnd
			}
			if h.RightEnd > last.RightEnd {
				last.RightEnd = h.RightEnd
			}
			continue
		}
		out = append(out, h)
	}
	return out
}

func patience(a, b []string) []Hunk {
	ai, bi, k := internLines(a, b)
	countA := make([]int, k)
	countB := make([]int, k)
	indexB := make([]int, k)
	for _, id := range ai {
		countA[id]++
	}
	for j, id := range bi {
		countB[id]++
		if countB[id] == 1 {
			indexB[id] = j
		}
	}
	var pairs [][2]int
	for i, id := range ai {
		if countA[id] == 1 && countB[id] == 1 {
			pairs = append(pairs, [2]int{i, indexB[id]})
		}
	}
	matched := lis(pairs)
	points := make([][2]int, 0, len(matched)+2)
	points = append(points, [2]int{-1, -1})
	points = append(points, matched...)
	points = append(points, [2]int{len(a), len(b)})
	var hunks []Hunk
	for i := 1; i < len(points); i++ {
		a0, b0 := points[i-1][0]+1, points[i-1][1]+1
		a1, b1 := points[i][0], points[i][1]
		if a0 == a1 && b0 == b1 {
			continue
		}
		myersRec(ai[a0:a1], bi[b0:b1], a0, b0, &hunks)
	}
	return coalesce(hunks)
}

// lis computes the Longest Increasing Subsequence by second coordinate in O(N log N).
func lis(pairs [][2]int) [][2]int {
	if len(pairs) == 0 {
		return nil
	}
	tails := make([]int, 0, len(pairs))
	prev := make([]int, len(pairs))
	for i, p := range pairs {
		pos := sort.Search(len(tails), func(k int) bool {
			return pairs[tails[k]][1] >= p[1]
		})
		if pos > 0 {
			prev[i] = tails[pos-1]
		} else {
			prev[i] = -1
		}
		if pos == len(tails) {
			tails = append(tails, i)
		} else {
			tails[pos] = i
		}
	}
	out := make([][2]int, len(tails))
	k := tails[len(tails)-1]
	for i := len(tails) - 1; i >= 0; i-- {
		out[i] = pairs[k]
		k = prev[k]
	}
	return out
}

type histScratch struct {
	a, b   []int
	countA []int
	countB []int
	firstB []int
	seenA  []int
	seenB  []int
	gen    int
}

func histogram(a, b []string) []Hunk {
	ai, bi, k := internLines(a, b)
	s := histScratch{
		a:      ai,
		b:      bi,
		countA: make([]int, k),
		countB: make([]int, k),
		firstB: make([]int, k),
		seenA:  make([]int, k),
		seenB:  make([]int, k),
	}
	return coalesce(s.run(0, len(a), 0, len(b)))
}

func (s *histScratch) run(a0, a1, b0, b1 int) []Hunk {
	for a0 < a1 && b0 < b1 && s.a[a0] == s.b[b0] {
		a0++
		b0++
	}
	for a0 < a1 && b0 < b1 && s.a[a1-1] == s.b[b1-1] {
		a1--
		b1--
	}
	if a0 == a1 && b0 == b1 {
		return nil
	}
	if a0 == a1 || b0 == b1 {
		return []Hunk{{a0, a1, b0, b1}}
	}
	s.gen++
	gen := s.gen
	for i := a0; i < a1; i++ {
		id := s.a[i]
		if s.seenA[id] != gen {
			s.seenA[id] = gen
			s.countA[id] = 1
		} else {
			s.countA[id]++
		}
	}
	for i := b0; i < b1; i++ {
		id := s.b[i]
		if s.seenB[id] != gen {
			s.seenB[id] = gen
			s.countB[id] = 1
			s.firstB[id] = i
		} else {
			s.countB[id]++
		}
	}
	best, score := -1, 0
	for i := a0; i < a1; i++ {
		id := s.a[i]
		if s.seenB[id] != gen {
			continue
		}
		value := s.countA[id] + s.countB[id]
		if best < 0 || value < score {
			best, score = i, value
		}
	}
	if best < 0 {
		return []Hunk{{a0, a1, b0, b1}}
	}
	other := s.firstB[s.a[best]]
	left := s.run(a0, best, b0, other)
	right := s.run(best+1, a1, other+1, b1)
	return append(left, right...)
}
