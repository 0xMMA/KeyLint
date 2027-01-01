package clipboard

import "unicode/utf16"

// textFromBlock reads CF_UNICODETEXT from the memory block that holds it: up
// to the terminating NUL, or to the end of the block when there is none. The
// format requires the NUL, but another application wrote the block, and
// reading on past its end is at best garbage and at worst a crash (#98).
func textFromBlock(block []uint16) string {
	for i, ch := range block {
		if ch == 0 {
			block = block[:i]
			break
		}
	}
	return string(utf16.Decode(block))
}
