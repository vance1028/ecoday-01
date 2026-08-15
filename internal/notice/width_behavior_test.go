package notice_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"ecoday/internal/notice"
)

// The tests in this file pin how the notice boards measure and cut text.
//
// 点位名称几乎全是汉字。一个汉字在 UTF-8 里占三个字节，所以"多长"这件事必须按
// 字符数算，不能按字节数算；截断也必须落在字符边界上，否则牌子上会出现半个字，
// 也就是乱码。下面这些用例把这两件事都钉住。

// seededNames are the point names of the demo network, with their real length in
// characters.
var seededNames = []struct {
	name  string
	runes int
}{
	{"城东空气自动监测站", 9},
	{"湿地公园空气自动监测站", 11},
	{"化工园区空气自动监测站", 11},
	{"老城厢空气自动监测站", 10},
	{"清水河出境断面", 7},
	{"碧波湖入湖断面", 7},
	{"长渠汇合口断面", 7},
	{"高标准农田土壤点位", 9},
	{"退化林地修复点位", 8},
	{"老矿区土壤点位", 7},
}

func TestNoticeWidthCountsCharactersNotBytes(t *testing.T) {
	for _, tc := range seededNames {
		got := notice.Width(tc.name)
		if got != tc.runes {
			t.Errorf("Width(%q) = %d, want %d character(s); the name is %d byte(s) long",
				tc.name, got, tc.runes, len(tc.name))
		}
		if got == len(tc.name) && len(tc.name) != tc.runes {
			t.Errorf("Width(%q) returned the byte count %d", tc.name, got)
		}
	}
}

func TestNoticeWidthOfMixedText(t *testing.T) {
	cases := []struct {
		text  string
		runes int
	}{
		{"", 0},
		{"PM25", 4},
		{"生", 1},
		{"µg/m³", 5},
		{"3.20 mg/L", 9},
		{"PM25 细颗粒物", 9},
		{"…", 1},
		{"天蓝地绿水清", 6},
	}
	for _, tc := range cases {
		if got := notice.Width(tc.text); got != tc.runes {
			t.Errorf("Width(%q) = %d, want %d", tc.text, got, tc.runes)
		}
	}
}

func TestNoticeWidthShortCutsOnACharacterBoundary(t *testing.T) {
	for _, tc := range seededNames {
		for max := 1; max <= tc.runes+2; max++ {
			short := notice.Short(tc.name, max)
			if !utf8.ValidString(short) {
				t.Fatalf("Short(%q, %d) = %q, which is not valid text", tc.name, max, short)
			}
			if strings.ContainsRune(short, utf8.RuneError) {
				t.Fatalf("Short(%q, %d) = %q, which holds a broken character",
					tc.name, max, short)
			}
			if got := notice.Width(short); got > max {
				t.Fatalf("Short(%q, %d) is %d character(s) wide", tc.name, max, got)
			}
		}
	}
}

func TestNoticeWidthShortKeepsAsMuchAsItCan(t *testing.T) {
	cases := []struct {
		name string
		max  int
		want string
	}{
		{"城东空气自动监测站", 8, "城东空气自动监…"},
		{"湿地公园空气自动监测站", 8, "湿地公园空气自…"},
		{"化工园区空气自动监测站", 8, "化工园区空气自…"},
		{"老城厢空气自动监测站", 8, "老城厢空气自动…"},
		{"湿地公园空气自动监测站", 5, "湿地公园…"},
		{"湿地公园空气自动监测站", 2, "湿…"},
		{"湿地公园空气自动监测站", 1, "…"},
		{"清水河出境断面", 7, "清水河出境断面"},
		{"清水河出境断面", 6, "清水河出境…"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := notice.Short(tc.name, tc.max); got != tc.want {
				t.Fatalf("Short(%q, %d) = %q, want %q", tc.name, tc.max, got, tc.want)
			}
		})
	}
}

func TestNoticeWidthShortIsIdempotent(t *testing.T) {
	for _, tc := range seededNames {
		once := notice.Short(tc.name, 8)
		twice := notice.Short(once, 8)
		if once != twice {
			t.Errorf("shortening %q twice changed it from %q to %q", tc.name, once, twice)
		}
	}
}

func TestNoticeWidthFitsAgreesWithShort(t *testing.T) {
	for _, tc := range seededNames {
		for max := 1; max <= tc.runes+2; max++ {
			fits := notice.Fits(tc.name, max)
			untouched := notice.Short(tc.name, max) == tc.name
			if fits != untouched {
				t.Errorf("Fits(%q, %d) = %v but Short left it alone = %v",
					tc.name, max, fits, untouched)
			}
		}
	}
}

func TestNoticeWidthAcceptsANameOfTwentyCharacters(t *testing.T) {
	// 二十个汉字正好到上限，六十个字节远远超过二十，所以按字节判长度的话这个
	// 名称会被错误地拒掉。
	name := "全国生态日生态环境质量公示牌第一号点位"
	if got := notice.Width(name); got != 19 {
		t.Fatalf("Width = %d, want 19", got)
	}
	if len(name) <= notice.MaxNameRunes {
		t.Fatalf("the name is only %d byte(s), which makes this test pointless", len(name))
	}
	if err := notice.CheckName(name); err != nil {
		t.Fatalf("CheckName returned %v for a name of %d character(s)", err, notice.Width(name))
	}
}

func TestNoticeWidthRejectsOnCharacterCount(t *testing.T) {
	// 二十一个汉字才算超限；按字节判的话，七个汉字就会被拒。
	seven := "生态环境法典施"
	if got := notice.Width(seven); got != 7 {
		t.Fatalf("Width = %d, want 7", got)
	}
	if err := notice.CheckName(seven); err != nil {
		t.Fatalf("CheckName(%q) returned %v; seven characters are well inside the limit of %d",
			seven, err, notice.MaxNameRunes)
	}

	over := strings.Repeat("态", notice.MaxNameRunes+1)
	if err := notice.CheckName(over); err == nil {
		t.Fatalf("CheckName accepted a name of %d character(s)", notice.Width(over))
	}
}

func TestNoticeWidthPadsWithCharacters(t *testing.T) {
	cases := []struct {
		label string
		width int
	}{
		{"清水河出境断面", 10},
		{"城东空气自动监…", 10},
		{"PM25", 10},
		{"生", 4},
	}
	for _, tc := range cases {
		padded := notice.Pad(tc.label, tc.width)
		if got := notice.Width(padded); got != tc.width {
			t.Errorf("Pad(%q, %d) is %d character(s) wide: %q",
				tc.label, tc.width, got, padded)
		}
		spaces := notice.Width(padded) - notice.Width(tc.label)
		if strings.Count(padded, " ") != spaces {
			t.Errorf("Pad(%q, %d) added %d space(s), want %d",
				tc.label, tc.width, strings.Count(padded, " "), spaces)
		}
	}
}

func TestNoticeWidthColumnsLineUp(t *testing.T) {
	// 一列标签补齐之后必须等宽，这是公示牌看起来整齐的前提。
	width := 12
	seen := map[int]struct{}{}
	for _, tc := range seededNames {
		padded := notice.Pad(notice.Short(tc.name, 8), width)
		seen[notice.Width(padded)] = struct{}{}
	}
	if len(seen) != 1 {
		t.Fatalf("the column has %d different widths: %v", len(seen), seen)
	}
	for got := range seen {
		if got != width {
			t.Fatalf("the column is %d character(s) wide, want %d", got, width)
		}
	}
}

func TestNoticeWidthComposeReportsTheCharacterWidth(t *testing.T) {
	line := notice.Compose("湿地公园空气自动监测站", "30.0 µg/m³", 8)
	if line.Width != 8 {
		t.Fatalf("Width = %d, want 8: %q", line.Width, line.Label)
	}
	if line.Width != notice.Width(line.Label) {
		t.Fatalf("the line reports %d but its label is %d character(s) wide",
			line.Width, notice.Width(line.Label))
	}
	if !line.Shortened {
		t.Error("an eleven character name cut down to eight was not marked as shortened")
	}
	if strings.ContainsRune(line.Label, utf8.RuneError) {
		t.Errorf("the label holds a broken character: %q", line.Label)
	}
}

func TestNoticeWidthRenderedBoardIsValidText(t *testing.T) {
	lines := make([]notice.Line, 0, len(seededNames))
	for _, tc := range seededNames {
		lines = append(lines, notice.Compose(tc.name, "1.00", 8))
	}
	rendered := notice.Render("生态环境质量公示", lines, 18)
	if !utf8.ValidString(rendered) {
		t.Fatal("the rendered board is not valid text")
	}
	if strings.ContainsRune(rendered, utf8.RuneError) {
		t.Fatalf("the rendered board holds a broken character:\n%s", rendered)
	}
	rows := strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	if len(rows) != len(lines)+1 {
		t.Fatalf("the board holds %d row(s), want %d", len(rows), len(lines)+1)
	}
	if got := notice.Width(rows[0]); got != 18 {
		t.Errorf("the banner is %d character(s) wide, want 18: %q", got, rows[0])
	}
}
