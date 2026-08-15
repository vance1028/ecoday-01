// Package notice renders the public notice boards the bureau puts up.
//
// 公示牌的位置有限，点位名称要按字数截断。这里说的字数是汉字的个数，不是字节数：
// 一个汉字在 UTF-8 里占三个字节，按字节切会把一个字切成两半，牌子上就出现乱码。
// 所以这个包一律按字符（rune）数量算长度、按字符边界截断。
package notice

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ecoday/internal/errs"
)

// Ellipsis is what a shortened name ends with.
const Ellipsis = "…"

// MaxNameRunes is the longest name a notice board takes, in characters.
const MaxNameRunes = 20

// Width returns the length of a name in characters.
//
// 一个汉字算一个字符，不是三个字节。
func Width(name string) int {
	return utf8.RuneCountInString(name)
}

// Fits reports whether a name fits into the given number of characters.
func Fits(name string, max int) bool {
	if max <= 0 {
		return name == ""
	}
	return Width(name) <= max
}

// Short cuts a name down to at most max characters, ending it with an ellipsis
// when something had to go.
//
// The cut lands on a character boundary, never in the middle of one, so the
// result is always readable text. The ellipsis counts towards max, so the result
// is never wider than max characters.
func Short(name string, max int) string {
	if max <= 0 {
		return ""
	}
	if Width(name) <= max {
		return name
	}
	runes := []rune(name)
	keep := max - Width(Ellipsis)
	if keep < 0 {
		keep = 0
	}
	return string(runes[:keep]) + Ellipsis
}

// CheckName reports whether a name may go on a notice board.
func CheckName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errs.New(errs.CodeBadRequest, "notice: a name is required")
	}
	if Width(trimmed) > MaxNameRunes {
		return errs.New(errs.CodeNameTooLong,
			"name %q is %d character(s) long, the board takes %d",
			trimmed, Width(trimmed), MaxNameRunes)
	}
	return nil
}

// Line is one line of a notice board.
type Line struct {
	// Label is the shortened name the board shows.
	Label string `json:"label"`
	// Width is the length of the label in characters.
	Width int `json:"width"`
	// Full is the name as it is on the books.
	Full string `json:"full"`
	// Shortened reports whether the label had to be cut.
	Shortened bool `json:"shortened"`
	// Value is the reading the board shows next to the name.
	Value string `json:"value"`
}

// Compose builds one line of a notice board.
func Compose(name, value string, max int) Line {
	label := Short(name, max)
	return Line{
		Label:     label,
		Width:     Width(label),
		Full:      name,
		Shortened: label != name,
		Value:     value,
	}
}

// Pad pads a label out to the given number of characters so a column of labels
// lines up on the board.
//
// 补的是字符，不是字节：按字节补位的话，含汉字的一列永远对不齐。
func Pad(label string, width int) string {
	missing := width - Width(label)
	if missing <= 0 {
		return label
	}
	return label + strings.Repeat(" ", missing)
}

// Banner renders the heading of a notice board.
func Banner(title string, width int) string {
	if Width(title) >= width {
		return Short(title, width)
	}
	left := (width - Width(title)) / 2
	right := width - Width(title) - left
	return strings.Repeat("=", left) + title + strings.Repeat("=", right)
}

// Render renders a whole notice board.
func Render(title string, lines []Line, width int) string {
	out := make([]string, 0, len(lines)+1)
	out = append(out, Banner(title, width))
	for _, line := range lines {
		out = append(out, fmt.Sprintf("%s  %s", Pad(line.Label, width-8), line.Value))
	}
	return strings.Join(out, "\n") + "\n"
}
