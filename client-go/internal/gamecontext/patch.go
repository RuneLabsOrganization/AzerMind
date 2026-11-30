package gamecontext

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Offsets and lengths are bytes in the previous value. The output is validated as
// a whole because a matching byte range can end in the middle of a UTF-8 rune.
func applyPatch(previous, patch string) (string, bool) {
	var result strings.Builder
	for patch != "" {
		header, rest, ok := strings.Cut(patch, "\n")
		if !ok || len(header) < 2 {
			return "", false
		}
		var piece string
		switch header[0] {
		case '=':
			startText, lengthText, found := strings.Cut(header[1:], ":")
			start, okStart := patchSize(startText)
			length, okLength := patchSize(lengthText)
			if !found || !okStart || !okLength || length == 0 || start > len(previous) || length > len(previous)-start {
				return "", false
			}
			piece = previous[start : start+length]
		case '+':
			length, valid := patchSize(header[1:])
			if !valid || length == 0 || length > len(rest) {
				return "", false
			}
			piece, rest = rest[:length], rest[length:]
		default:
			return "", false
		}
		if len(piece) > Limit-result.Len() {
			return "", false
		}
		result.WriteString(piece)
		patch = rest
	}
	value := result.String()
	return value, utf8.ValidString(value)
}

func patchSize(decimal string) (int, bool) {
	n, err := strconv.ParseUint(decimal, 10, 16)
	return int(n), err == nil && n <= Limit
}
