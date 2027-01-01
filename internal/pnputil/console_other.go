//go:build !windows

package pnputil

import "unicode/utf8"

// decodeConsole leaves output as-is off Windows; pnputil only runs on Windows.
func decodeConsole(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	// Treat invalid bytes as Latin-1 so logs stay readable.
	out := make([]byte, 0, len(b)+16)
	for _, c := range b {
		if c < 0x80 {
			out = append(out, c)
		} else {
			out = utf8.AppendRune(out, rune(c))
		}
	}
	return string(out)
}
