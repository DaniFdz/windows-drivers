//go:build windows

package pnputil

import (
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

// decodeConsole converts console output from the system ANSI code page to
// UTF-8. pnputil writes localized messages (Spanish "agregó") in that code
// page when stdout is a pipe, so the bytes are CP1252 on a Spanish system
// rather than UTF-8.
func decodeConsole(b []byte) string {
	if utf8.Valid(b) || len(b) == 0 {
		return string(b)
	}
	const cpACP = 0 // CP_ACP: the system ANSI code page
	n, err := windows.MultiByteToWideChar(cpACP, 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return string(b)
	}
	buf := make([]uint16, n)
	n2, err := windows.MultiByteToWideChar(cpACP, 0, &b[0], int32(len(b)), &buf[0], n)
	if err != nil || n2 <= 0 {
		return string(b)
	}
	return string(utf16.Decode(buf[:n2]))
}
