package appearance

// ASCII case-insensitive search on the original bytes. Lowering a whole
// string with strings.ToLower and then using offsets found in it to slice
// the original is wrong: Unicode lowering can change a rune's byte length
// (U+0130 LATIN CAPITAL LETTER I WITH DOT ABOVE is 2 bytes, its lower case
// 1; U+212A KELVIN SIGN is 3 bytes, "k" 1). HTML tag names and CSS
// keywords are ASCII, so these helpers fold ASCII letters only and return
// offsets into the string searched.

func lowerASCII(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

// EqualFoldASCII reports whether a and b are equal under ASCII case folding
// (other bytes must match exactly).
func EqualFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if lowerASCII(a[i]) != lowerASCII(b[i]) {
			return false
		}
	}
	return true
}

// HasPrefixFoldASCII reports whether s begins with prefix under ASCII case
// folding.
func HasPrefixFoldASCII(s, prefix string) bool {
	return len(s) >= len(prefix) && EqualFoldASCII(s[:len(prefix)], prefix)
}

// IndexFoldASCII is the byte offset in s of the first match of sub under
// ASCII case folding, or -1.
func IndexFoldASCII(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if EqualFoldASCII(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

// LastIndexFoldASCII is the byte offset in s of the last match of sub under
// ASCII case folding, or -1.
func LastIndexFoldASCII(s, sub string) int {
	for i := len(s) - len(sub); i >= 0; i-- {
		if EqualFoldASCII(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}
