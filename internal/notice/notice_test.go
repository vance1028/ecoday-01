package notice_test

import (
	"errors"
	"strings"
	"testing"

	"ecoday/internal/errs"
	"ecoday/internal/notice"
)

func TestFits(t *testing.T) {
	cases := []struct {
		name string
		max  int
		want bool
	}{
		{"清水河出境断面", 7, true},
		{"清水河出境断面", 8, true},
		{"清水河出境断面", 6, false},
		{"城东空气自动监测站", 9, true},
		{"城东空气自动监测站", 8, false},
		{"PM25", 4, true},
		{"PM25", 3, false},
		{"", 0, true},
		{"x", 0, false},
		{"x", -1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name+"-"+string(rune('0'+tc.max%10)), func(t *testing.T) {
			if got := notice.Fits(tc.name, tc.max); got != tc.want {
				t.Fatalf("Fits(%q, %d) = %v, want %v", tc.name, tc.max, got, tc.want)
			}
		})
	}
}

func TestCheckNameAcceptsEverySeededStyleName(t *testing.T) {
	names := []string{
		"城东空气自动监测站",
		"湿地公园空气自动监测站",
		"化工园区空气自动监测站",
		"老城厢空气自动监测站",
		"清水河出境断面",
		"碧波湖入湖断面",
		"长渠汇合口断面",
		"高标准农田土壤点位",
		"退化林地修复点位",
		"老矿区土壤点位",
	}
	for _, name := range names {
		if err := notice.CheckName(name); err != nil {
			t.Errorf("CheckName(%q) returned %v", name, err)
		}
	}
}

func TestCheckNameRefusals(t *testing.T) {
	if err := notice.CheckName(""); !errors.Is(err, errs.BadRequest) {
		t.Errorf("CheckName of nothing returned %v", err)
	}
	if err := notice.CheckName("   "); !errors.Is(err, errs.BadRequest) {
		t.Errorf("CheckName of blanks returned %v", err)
	}

	// Twenty characters is the limit, twenty one is one too many.
	twenty := strings.Repeat("生", 20)
	if err := notice.CheckName(twenty); err != nil {
		t.Errorf("CheckName of a name of exactly the limit returned %v", err)
	}
	tooLong := strings.Repeat("生", 21)
	err := notice.CheckName(tooLong)
	if !errors.Is(err, errs.NameTooLong) {
		t.Fatalf("CheckName of a name past the limit returned %v", err)
	}
	if !strings.Contains(err.Error(), "21") {
		t.Errorf("the failure does not say how long the name is: %v", err)
	}
}

func TestCheckNameTrimsBeforeCounting(t *testing.T) {
	if err := notice.CheckName("  长渠汇合口断面  "); err != nil {
		t.Fatalf("CheckName returned %v", err)
	}
}

func TestShortLeavesAShortNameAlone(t *testing.T) {
	for _, name := range []string{"清水河出境断面", "碧波湖入湖断面", "PM25", "", "生"} {
		if got := notice.Short(name, 8); got != name {
			t.Errorf("Short(%q, 8) = %q, want it left alone", name, got)
		}
	}
}

func TestShortOfANonPositiveWidth(t *testing.T) {
	for _, max := range []int{0, -1, -8} {
		if got := notice.Short("城东空气自动监测站", max); got != "" {
			t.Errorf("Short(max=%d) = %q, want the empty string", max, got)
		}
	}
}

func TestComposeMarksWhatWasCut(t *testing.T) {
	short := notice.Compose("清水河出境断面", "3.20 mg/L", 8)
	if short.Shortened {
		t.Errorf("a name that fits was marked as shortened: %+v", short)
	}
	if short.Label != "清水河出境断面" || short.Width != 7 {
		t.Errorf("line = %+v", short)
	}
	if short.Full != "清水河出境断面" || short.Value != "3.20 mg/L" {
		t.Errorf("line = %+v", short)
	}

	long := notice.Compose("湿地公园空气自动监测站", "30.0 µg/m³", 8)
	if !long.Shortened {
		t.Errorf("a name that had to be cut was not marked: %+v", long)
	}
	if long.Full != "湿地公园空气自动监测站" {
		t.Errorf("the line lost the full name: %+v", long)
	}
}

func TestPadLinesLabelsUp(t *testing.T) {
	labels := []string{"清水河出境断面", "碧波湖入湖断面", "长渠汇合口断面", "PM25"}
	width := 10
	for _, label := range labels {
		padded := notice.Pad(label, width)
		if got := notice.Width(padded); got != width {
			t.Errorf("Pad(%q, %d) is %d character(s) wide", label, width, got)
		}
		if !strings.HasPrefix(padded, label) {
			t.Errorf("Pad(%q) = %q, which does not start with the label", label, padded)
		}
	}
}

func TestPadLeavesALabelThatIsAlreadyWideEnough(t *testing.T) {
	label := "城东空气自动监测站"
	for _, width := range []int{0, 5, 9} {
		if got := notice.Pad(label, width); got != label {
			t.Errorf("Pad(%q, %d) = %q", label, width, got)
		}
	}
}

func TestBanner(t *testing.T) {
	banner := notice.Banner("水清公示", 18)
	if got := notice.Width(banner); got != 18 {
		t.Fatalf("the banner is %d character(s) wide, want 18: %q", got, banner)
	}
	if !strings.Contains(banner, "水清公示") {
		t.Fatalf("the banner lost its title: %q", banner)
	}
	if !strings.HasPrefix(banner, "=") || !strings.HasSuffix(banner, "=") {
		t.Fatalf("the banner is not framed: %q", banner)
	}
}

func TestBannerOfATitleThatIsTooWide(t *testing.T) {
	banner := notice.Banner("全国生态日生态环境质量公示", 6)
	if got := notice.Width(banner); got > 6 {
		t.Fatalf("the banner is %d character(s) wide, want at most 6: %q", got, banner)
	}
}

func TestRender(t *testing.T) {
	lines := []notice.Line{
		notice.Compose("清水河出境断面", "3.20 mg/L", 8),
		notice.Compose("碧波湖入湖断面", "5.30 mg/L", 8),
		notice.Compose("长渠汇合口断面", "7.00 mg/L", 8),
	}
	rendered := notice.Render("水清公示", lines, 18)
	if !strings.HasSuffix(rendered, "\n") {
		t.Error("the board does not end with a newline")
	}
	rows := strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	if len(rows) != len(lines)+1 {
		t.Fatalf("the board holds %d row(s), want a banner and %d line(s):\n%s",
			len(rows), len(lines), rendered)
	}
	for i, line := range lines {
		if !strings.Contains(rows[i+1], line.Label) {
			t.Errorf("row %d lost its label: %q", i, rows[i+1])
		}
		if !strings.Contains(rows[i+1], line.Value) {
			t.Errorf("row %d lost its value: %q", i, rows[i+1])
		}
	}
}

func TestRenderOfAnEmptyBoard(t *testing.T) {
	rendered := notice.Render("地绿公示", nil, 18)
	rows := strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	if len(rows) != 1 {
		t.Fatalf("an empty board holds %d row(s):\n%s", len(rows), rendered)
	}
}

func TestMaxNameRunesAndEllipsis(t *testing.T) {
	if notice.MaxNameRunes != 20 {
		t.Errorf("MaxNameRunes = %d, want 20", notice.MaxNameRunes)
	}
	if notice.Ellipsis != "…" {
		t.Errorf("Ellipsis = %q", notice.Ellipsis)
	}
	if got := notice.Width(notice.Ellipsis); got != 1 {
		t.Errorf("the ellipsis is %d character(s) wide, want 1", got)
	}
}
