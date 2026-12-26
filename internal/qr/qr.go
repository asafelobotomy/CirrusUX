// Package qr draws a QR code: bytes only, error correction level M, up to
// version 10 (213 bytes). It is here so that an authenticator app's secret
// never has to leave the gateway to become a picture.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// Per version at level M: codewords in all, check words per block, and the
// blocks' data lengths.
var specs = []struct {
	check  int
	blocks []int
	align  []int
}{
	{}, // versions count from 1
	{10, []int{16}, nil},
	{16, []int{28}, []int{6, 18}},
	{26, []int{44}, []int{6, 22}},
	{18, []int{32, 32}, []int{6, 26}},
	{24, []int{43, 43}, []int{6, 30}},
	{16, []int{27, 27, 27, 27}, []int{6, 34}},
	{18, []int{31, 31, 31, 31}, []int{6, 22, 38}},
	{22, []int{38, 38, 39, 39}, []int{6, 24, 42}},
	{22, []int{36, 36, 36, 37, 37}, []int{6, 26, 46}},
	{26, []int{43, 43, 43, 43, 44}, []int{6, 28, 50}},
}

var exp, log [256]byte

func init() {
	x := 1
	for i := range 255 {
		exp[i], log[x] = byte(x), byte(i)
		if x <<= 1; x > 255 {
			x ^= 0x11d
		}
	}
	exp[255] = exp[0]
}

func mul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return exp[(int(log[a])+int(log[b]))%255]
}

// checkWords is the Reed-Solomon remainder of data, n words long.
func checkWords(data []byte, n int) []byte {
	gen := []byte{1}
	for i := range n {
		next := make([]byte, len(gen)+1)
		for j, g := range gen {
			next[j] ^= g
			next[j+1] ^= mul(g, exp[i])
		}
		gen = next
	}
	rem := make([]byte, len(data)+n)
	copy(rem, data)
	for i := range data {
		if f := rem[i]; f != 0 {
			for j, g := range gen {
				rem[i+j] ^= mul(g, f)
			}
		}
	}
	return rem[len(data):]
}

// Code is a square of modules; true is dark.
type Code [][]bool

// Encode makes the smallest code that holds s.
func Encode(s string) (Code, error) {
	for v := 1; v < len(specs); v++ {
		capacity, lenBits := 0, 8
		for _, b := range specs[v].blocks {
			capacity += b
		}
		if v >= 10 {
			lenBits = 16
		}
		if 4+lenBits+8*len(s) <= 8*capacity {
			return draw(v, words(v, capacity, lenBits, s)), nil
		}
	}
	return nil, errors.New("too long for a QR code")
}

// words is the data and check words in the order they are drawn.
func words(v, capacity, lenBits int, s string) []byte {
	var bits []bool
	put := func(x, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, x>>i&1 == 1)
		}
	}
	put(4, 4) // bytes
	put(len(s), lenBits)
	for i := range len(s) {
		put(int(s[i]), 8)
	}
	put(0, min(4, 8*capacity-len(bits)))
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	data := make([]byte, len(bits)/8)
	for i, b := range bits {
		if b {
			data[i/8] |= 1 << (7 - i%8)
		}
	}
	for pad := byte(0xec); len(data) < capacity; pad ^= 0xec ^ 0x11 {
		data = append(data, pad)
	}
	var blocks, checks [][]byte
	longest := 0
	for _, n := range specs[v].blocks {
		blocks, checks = append(blocks, data[:n]), append(checks, checkWords(data[:n], specs[v].check))
		data, longest = data[n:], max(longest, n)
	}
	var out []byte
	for i := range longest {
		for _, b := range blocks {
			if i < len(b) {
				out = append(out, b[i])
			}
		}
	}
	for i := range specs[v].check {
		for _, c := range checks {
			out = append(out, c[i])
		}
	}
	return out
}

func draw(v int, data []byte) Code {
	n := 17 + 4*v
	m, fixed := grid(n), grid(n)
	set := func(r, c int, dark bool) {
		if r >= 0 && c >= 0 && r < n && c < n {
			m[r][c], fixed[r][c] = dark, true
		}
	}
	finder := func(r, c int) {
		for dr := -1; dr <= 7; dr++ {
			for dc := -1; dc <= 7; dc++ {
				ring := max(abs(dr-3), abs(dc-3))
				set(r+dr, c+dc, ring != 2 && ring != 4)
			}
		}
	}
	finder(0, 0)
	finder(0, n-7)
	finder(n-7, 0)
	for i := 8; i < n-8; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	al := specs[v].align
	for i, r := range al {
		for j, c := range al {
			if i == 0 && j == 0 || i == 0 && j == len(al)-1 || i == len(al)-1 && j == 0 {
				continue
			}
			for dr := -2; dr <= 2; dr++ {
				for dc := -2; dc <= 2; dc++ {
					set(r+dr, c+dc, max(abs(dr), abs(dc)) != 1)
				}
			}
		}
	}
	if v >= 7 {
		b := v<<12 | remainder(v<<12, 0x1f25, 12)
		for i := range 18 {
			dark := b>>i&1 == 1
			set(i/3, n-11+i%3, dark)
			set(n-11+i%3, i/3, dark)
		}
	}
	format(set, n, 0) // holds its place; drawn again with the mask
	bit := 0
	for right := n - 1; right > 0; right -= 2 {
		if right == 6 {
			right--
		}
		for i := range n {
			r := i
			if (right+1)&2 == 0 {
				r = n - 1 - i
			}
			for c := right; c > right-2; c-- {
				if !fixed[r][c] {
					m[r][c] = bit < 8*len(data) && data[bit/8]>>(7-bit%8)&1 == 1
					bit++
				}
			}
		}
	}
	best, bestScore := Code(nil), 0
	for mask := range 8 {
		try := grid(n)
		for r := range n {
			for c := range n {
				try[r][c] = m[r][c] != (!fixed[r][c] && masks[mask](r, c))
			}
		}
		format(func(r, c int, dark bool) { try[r][c] = dark }, n, mask)
		if s := score(try); best == nil || s < bestScore {
			best, bestScore = try, s
		}
	}
	return best
}

func grid(n int) Code {
	g := make(Code, n)
	for i := range g {
		g[i] = make([]bool, n)
	}
	return g
}

var masks = [8]func(r, c int) bool{
	func(r, c int) bool { return (r+c)%2 == 0 },
	func(r, _ int) bool { return r%2 == 0 },
	func(_, c int) bool { return c%3 == 0 },
	func(r, c int) bool { return (r+c)%3 == 0 },
	func(r, c int) bool { return (r/2+c/3)%2 == 0 },
	func(r, c int) bool { return r*c%2+r*c%3 == 0 },
	func(r, c int) bool { return (r*c%2+r*c%3)%2 == 0 },
	func(r, c int) bool { return ((r+c)%2+r*c%3)%2 == 0 },
}

// format writes the level (M is 0) and mask, twice.
func format(set func(r, c int, dark bool), n, mask int) {
	b := (mask<<10 | remainder(mask<<10, 0x537, 10)) ^ 0x5412
	for i := range 15 {
		dark := b>>i&1 == 1
		switch {
		case i < 6:
			set(i, 8, dark)
		case i < 8:
			set(i+1, 8, dark)
		case i == 8:
			set(8, 7, dark)
		default:
			set(8, 14-i, dark)
		}
		if i < 8 {
			set(8, n-1-i, dark)
		} else {
			set(n-15+i, 8, dark)
		}
	}
	set(n-8, 8, true)
}

// remainder divides x by a generator of the given degree, over bits.
func remainder(x, gen, degree int) int {
	for i := 20; i >= degree; i-- {
		if x>>i&1 == 1 {
			x ^= gen << (i - degree)
		}
	}
	return x
}

// score is how hard a code is to read: long runs, blocks, shapes like the
// corners, and too much of either colour.
func score(m Code) int {
	n, s, dark := len(m), 0, 0
	at := func(r, c int, turned bool) bool {
		if turned {
			return m[c][r]
		}
		return m[r][c]
	}
	for _, turned := range []bool{false, true} {
		for r := range n {
			run := 1
			for c := range n {
				if c > 0 && at(r, c, turned) == at(r, c-1, turned) {
					run++
					if run == 5 {
						s += 3
					} else if run > 5 {
						s++
					}
				} else {
					run = 1
				}
				if c+11 <= n {
					p := 0
					for i := range 11 {
						p <<= 1
						if at(r, c+i, turned) {
							p |= 1
						}
					}
					if p == 0b10111010000 || p == 0b00001011101 {
						s += 40
					}
				}
			}
		}
	}
	for r := range n {
		for c := range n {
			if m[r][c] {
				dark++
			}
			if r > 0 && c > 0 && m[r][c] == m[r-1][c] && m[r][c] == m[r][c-1] && m[r][c] == m[r-1][c-1] {
				s += 3
			}
		}
	}
	return s + abs(dark*20-n*n*10)/(n*n)*10
}

func abs(x int) int { return max(x, -x) }

// SVG is the code as a picture with its quiet edge, dark on white.
func (m Code) SVG() string {
	var d strings.Builder
	for r, row := range m {
		for c, dark := range row {
			if dark {
				fmt.Fprintf(&d, "M%d %dh1v1h-1z", c+4, r+4)
			}
		}
	}
	n := len(m) + 8
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><path fill="#fff" d="M0 0h%dv%dH0z"/><path d="%s"/></svg>`, n, n, n, n, d.String())
}
