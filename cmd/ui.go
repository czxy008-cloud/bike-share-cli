package cmd

import (
	"strings"
	"unicode"
)

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func padRight(s string, width int) string {
	w := displayWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func padLeft(s string, width int) string {
	w := displayWidth(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

func padCenter(s string, width int) string {
	w := displayWidth(s)
	if w >= width {
		return s
	}
	totalPad := width - w
	leftPad := totalPad / 2
	rightPad := totalPad - leftPad
	return strings.Repeat(" ", leftPad) + s + strings.Repeat(" ", rightPad)
}

func truncateDisplay(s string, maxWidth int) string {
	w := displayWidth(s)
	if w <= maxWidth {
		return s
	}
	runes := []rune(s)
	result := make([]rune, 0, len(runes))
	curW := 0
	for _, r := range runes {
		rw := 1
		if unicode.Is(unicode.Han, r) {
			rw = 2
		}
		if curW+rw > maxWidth-3 {
			break
		}
		result = append(result, r)
		curW += rw
	}
	return string(result) + "..."
}
