package companion

import (
	"errors"
	"fmt"
	"strings"
)

// Pure-Go QR Code (ISO/IEC 18004) Byte-mode, ECC Level M, Versions 1-6 SVG generator.
// Supports up to 106 UTF-8 bytes with zero external dependencies.

type qrVersionSpec struct {
	version    int
	size       int
	dataCodews int
	ecPerBlock int
	blocks     int
	alignPos   []int
}

var qrVersionsM = []qrVersionSpec{
	{1, 21, 16, 10, 1, nil},
	{2, 25, 28, 16, 1, []int{6, 18}},
	{3, 29, 44, 26, 1, []int{6, 22}},
	{4, 33, 64, 18, 2, []int{6, 26}},
	{5, 37, 86, 24, 2, []int{6, 30}},
	{6, 41, 108, 16, 4, []int{6, 34}},
}

var gfExp [512]byte
var gfLog [256]byte

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11d
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func rsGenerator(degree int) []byte {
	g := []byte{1}
	for i := 0; i < degree; i++ {
		next := make([]byte, len(g)+1)
		factor := gfExp[i]
		for j := range g {
			next[j] ^= g[j]
			next[j+1] ^= gfMul(g[j], factor)
		}
		g = next
	}
	return g
}

func rsEncode(data []byte, ecLen int) []byte {
	gen := rsGenerator(ecLen)
	buf := make([]byte, len(data)+ecLen)
	copy(buf, data)
	for i := 0; i < len(data); i++ {
		coef := buf[i]
		if coef != 0 {
			for j := 0; j < len(gen); j++ {
				buf[i+j] ^= gfMul(gen[j], coef)
			}
		}
	}
	return buf[len(data):]
}

// GenerateQRSVG encodes text into a crisp standalone SVG QR code (ECC Level M).
func GenerateQRSVG(text string) (string, error) {
	raw := []byte(text)
	var spec qrVersionSpec
	found := false
	for _, s := range qrVersionsM {
		// 4 bits mode + 8 bits len + 8*N bits data + up to 4 bits terminator
		if len(raw)+2 <= s.dataCodews {
			spec = s
			found = true
			break
		}
	}
	if !found {
		return "", errors.New("URL too long for QR version 1-6")
	}

	// Build bit stream: Mode 0100 (Byte), length (8 bits), data, terminator, pad bytes.
	bits := make([]byte, 0, spec.dataCodews*8)
	appendBits := func(val, count int) {
		for i := count - 1; i >= 0; i-- {
			bits = append(bits, byte((val>>i)&1))
		}
	}
	appendBits(0b0100, 4)
	appendBits(len(raw), 8)
	for _, b := range raw {
		appendBits(int(b), 8)
	}
	rem := spec.dataCodews*8 - len(bits)
	if rem > 4 {
		rem = 4
	}
	appendBits(0, rem)
	for len(bits)%8 != 0 {
		bits = append(bits, 0)
	}
	codewords := make([]byte, 0, spec.dataCodews)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			b = (b << 1) | bits[i+j]
		}
		codewords = append(codewords, b)
	}
	padBytes := []byte{0xEC, 0x11}
	for pi := 0; len(codewords) < spec.dataCodews; pi++ {
		codewords = append(codewords, padBytes[pi%2])
	}

	// Split into blocks & interleave data + ECC codewords.
	blockLen := spec.dataCodews / spec.blocks
	dataBlocks := make([][]byte, spec.blocks)
	eccBlocks := make([][]byte, spec.blocks)
	for b := 0; b < spec.blocks; b++ {
		dataBlocks[b] = codewords[b*blockLen : (b+1)*blockLen]
		eccBlocks[b] = rsEncode(dataBlocks[b], spec.ecPerBlock)
	}
	finalBits := make([]byte, 0, (spec.dataCodews+spec.blocks*spec.ecPerBlock)*8+8)
	pushByte := func(v byte) {
		for i := 7; i >= 0; i-- {
			finalBits = append(finalBits, (v>>i)&1)
		}
	}
	for i := 0; i < blockLen; i++ {
		for b := 0; b < spec.blocks; b++ {
			pushByte(dataBlocks[b][i])
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for b := 0; b < spec.blocks; b++ {
			pushByte(eccBlocks[b][i])
		}
	}
	for len(finalBits) < spec.size*spec.size {
		finalBits = append(finalBits, 0)
	}

	n := spec.size
	grid := make([][]int8, n)
	fixed := make([][]bool, n)
	for i := range grid {
		grid[i] = make([]int8, n)
		fixed[i] = make([]bool, n)
	}
	setMod := func(r, c int, dark bool) {
		if r < 0 || r >= n || c < 0 || c >= n {
			return
		}
		if dark {
			grid[r][c] = 1
		} else {
			grid[r][c] = 0
		}
		fixed[r][c] = true
	}
	drawFinder := func(r0, c0 int) {
		for r := -1; r <= 7; r++ {
			for c := -1; c <= 7; c++ {
				rr, cc := r0+r, c0+c
				if rr < 0 || rr >= n || cc < 0 || cc >= n {
					continue
				}
				dark := r >= 0 && r <= 6 && c >= 0 && c <= 6 &&
					(r == 0 || r == 6 || c == 0 || c == 6 || (r >= 2 && r <= 4 && c >= 2 && c <= 4))
				setMod(rr, cc, dark)
			}
		}
	}
	drawFinder(0, 0)
	drawFinder(0, n-7)
	drawFinder(n-7, 0)

	// Alignment patterns
	for _, r0 := range spec.alignPos {
		for _, c0 := range spec.alignPos {
			if fixed[r0][c0] {
				continue
			}
			for r := -2; r <= 2; r++ {
				for c := -2; c <= 2; c++ {
					dark := r == -2 || r == 2 || c == -2 || c == 2 || (r == 0 && c == 0)
					setMod(r0+r, c0+c, dark)
				}
			}
		}
	}

	// Timing patterns + dark module
	for i := 8; i < n-8; i++ {
		if !fixed[6][i] {
			setMod(6, i, i%2 == 0)
		}
		if !fixed[i][6] {
			setMod(i, 6, i%2 == 0)
		}
	}
	setMod(n-8, 8, true)

	// Reserve format info cells
	for i := 0; i < 9; i++ {
		if i != 6 {
			fixed[8][i] = true
			fixed[i][8] = true
		}
	}
	for i := 0; i < 8; i++ {
		fixed[8][n-1-i] = true
		if i < 7 {
			fixed[n-1-i][8] = true
		}
	}

	// Place data bits in zig-zag columns
	bitIdx := 0
	up := true
	for col := n - 1; col > 0; col -= 2 {
		if col == 6 {
			col--
		}
		for step := 0; step < n; step++ {
			r := step
			if up {
				r = n - 1 - step
			}
			for dc := 0; dc < 2; dc++ {
				c := col - dc
				if !fixed[r][c] {
					if bitIdx < len(finalBits) {
						grid[r][c] = int8(finalBits[bitIdx])
						bitIdx++
					}
				}
			}
		}
		up = !up
	}

	// Apply mask 0 ((r+c)%2 == 0) and write ECC M format string (mask 0 -> 101010000010010)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if !fixed[r][c] && (r+c)%2 == 0 {
				grid[r][c] ^= 1
			}
		}
	}
	const formatBitsM0 = 0b101010000010010
	for i := 0; i < 15; i++ {
		bit := ((formatBitsM0 >> (14 - i)) & 1) == 1
		// Horizontal
		if i < 6 {
			setMod(8, i, bit)
		} else if i == 6 {
			setMod(8, 7, bit)
		} else if i == 7 {
			setMod(8, 8, bit)
		} else {
			setMod(8, n-15+i, bit)
		}
		// Vertical
		if i < 7 {
			setMod(n-1-i, 8, bit)
		} else if i == 7 {
			setMod(7, 8, bit)
		} else {
			setMod(14-i, 8, bit)
		}
	}

	quiet := 2
	total := n + quiet*2
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, total, total)
	sb.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	sb.WriteString(`<path fill="#000000" d="`)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if grid[r][c] == 1 {
				fmt.Fprintf(&sb, "M%d,%dh1v1h-1z", c+quiet, r+quiet)
			}
		}
	}
	sb.WriteString(`"/></svg>`)
	return sb.String(), nil
}
