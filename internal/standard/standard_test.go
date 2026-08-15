package standard_test

import (
	"errors"
	"fmt"
	"testing"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/standard"
)

// pm25 is the scale of the fine particle indicator.
func pm25() standard.Limit {
	return standard.Limit{
		Indicator: "PM25", Medium: model.MediumAir,
		Bands: []standard.Band{
			{Grade: standard.GradeExcellent, Upper: 35},
			{Grade: standard.GradeGood, Upper: 75},
			{Grade: standard.GradeFair, Upper: 115},
			{Grade: standard.GradePoor, Upper: 150},
			{Grade: standard.GradeSevere, Upper: 10_000},
		},
	}
}

// codmn is the scale of the permanganate index.
func codmn() standard.Limit {
	return standard.Limit{
		Indicator: "CODMN", Medium: model.MediumWater,
		Bands: []standard.Band{
			{Grade: standard.GradeExcellent, Upper: 4},
			{Grade: standard.GradeGood, Upper: 6},
			{Grade: standard.GradeFair, Upper: 10},
			{Grade: standard.GradePoor, Upper: 15},
			{Grade: standard.GradeSevere, Upper: 1_000},
		},
	}
}

func table(t *testing.T) *standard.Table {
	t.Helper()
	return standard.NewTable([]standard.Limit{pm25(), codmn()})
}

func TestGradesAndLabels(t *testing.T) {
	grades := standard.Grades()
	if len(grades) != 5 {
		t.Fatalf("the bureau reports %d band(s), want 5", len(grades))
	}
	want := []standard.Grade{
		standard.GradeExcellent, standard.GradeGood, standard.GradeFair,
		standard.GradePoor, standard.GradeSevere,
	}
	labels := []string{"优", "良", "轻度超标", "中度超标", "重度超标"}
	for i := range want {
		if grades[i] != want[i] {
			t.Errorf("band %d = %q, want %q", i, grades[i], want[i])
		}
		if got := standard.GradeLabel(want[i]); got != labels[i] {
			t.Errorf("GradeLabel(%q) = %q, want %q", want[i], got, labels[i])
		}
	}
	if got := standard.GradeLabel(standard.Grade("mystery")); got != "mystery" {
		t.Errorf("GradeLabel of an unknown band = %q", got)
	}
}

func TestCompliant(t *testing.T) {
	cases := map[standard.Grade]bool{
		standard.GradeExcellent: true,
		standard.GradeGood:      true,
		standard.GradeFair:      false,
		standard.GradePoor:      false,
		standard.GradeSevere:    false,
	}
	for grade, want := range cases {
		if got := standard.Compliant(grade); got != want {
			t.Errorf("Compliant(%q) = %v, want %v", grade, got, want)
		}
	}
}

func TestLimitThreshold(t *testing.T) {
	if got := pm25().Threshold(); got != 75 {
		t.Errorf("the PM25 threshold is %v, want 75", got)
	}
	if got := codmn().Threshold(); got != 6 {
		t.Errorf("the CODMN threshold is %v, want 6", got)
	}
	if got := (standard.Limit{}).Threshold(); got != 0 {
		t.Errorf("an empty scale has a threshold of %v", got)
	}
}

func TestLimitGrade(t *testing.T) {
	cases := []struct {
		value float64
		want  standard.Grade
	}{
		{0, standard.GradeExcellent},
		{30, standard.GradeExcellent},
		{35, standard.GradeExcellent},
		{35.1, standard.GradeGood},
		{60, standard.GradeGood},
		{67, standard.GradeGood},
		{75, standard.GradeGood},
		{75.1, standard.GradeFair},
		{85, standard.GradeFair},
		{96, standard.GradeFair},
		{115, standard.GradeFair},
		{120, standard.GradePoor},
		{132, standard.GradePoor},
		{150, standard.GradePoor},
		{170, standard.GradeSevere},
		{99_999, standard.GradeSevere},
	}
	limit := pm25()
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%v", tc.value), func(t *testing.T) {
			if got := limit.Grade(tc.value); got != tc.want {
				t.Fatalf("Grade(%v) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

func TestLimitGradeOfAnEmptyScale(t *testing.T) {
	if got := (standard.Limit{}).Grade(999); got != standard.GradeExcellent {
		t.Fatalf("an empty scale graded 999 as %q", got)
	}
}

func TestNewTableSortsTheBandsAndCopiesThem(t *testing.T) {
	scrambled := standard.Limit{
		Indicator: "PM25", Medium: model.MediumAir,
		Bands: []standard.Band{
			{Grade: standard.GradeSevere, Upper: 10_000},
			{Grade: standard.GradeExcellent, Upper: 35},
			{Grade: standard.GradePoor, Upper: 150},
			{Grade: standard.GradeGood, Upper: 75},
			{Grade: standard.GradeFair, Upper: 115},
		},
	}
	original := make([]standard.Band, len(scrambled.Bands))
	copy(original, scrambled.Bands)

	built := standard.NewTable([]standard.Limit{scrambled})
	limit, err := built.Limit("PM25")
	if err != nil {
		t.Fatalf("Limit returned %v", err)
	}
	for i := 1; i < len(limit.Bands); i++ {
		if limit.Bands[i-1].Upper > limit.Bands[i].Upper {
			t.Fatalf("the bands are not in order: %+v", limit.Bands)
		}
	}
	if got := limit.Grade(30); got != standard.GradeExcellent {
		t.Errorf("Grade(30) = %q", got)
	}
	if got := limit.Grade(85); got != standard.GradeFair {
		t.Errorf("Grade(85) = %q", got)
	}
	for i := range original {
		if scrambled.Bands[i] != original[i] {
			t.Fatalf("the table reordered the caller's band list: %+v", scrambled.Bands)
		}
	}
}

func TestTableLimitAndIndicators(t *testing.T) {
	built := table(t)
	indicators := built.Indicators()
	if len(indicators) != 2 {
		t.Fatalf("the table covers %v", indicators)
	}
	if indicators[0] != "CODMN" || indicators[1] != "PM25" {
		t.Fatalf("the indicators are not sorted: %v", indicators)
	}
	if _, err := built.Limit("NOPE"); !errors.Is(err, errs.LimitMissing) {
		t.Fatalf("Limit of an unknown indicator returned %v", err)
	}
}

func TestTableGradeOf(t *testing.T) {
	built := table(t)
	grade, err := built.GradeOf("PM25", 132)
	if err != nil {
		t.Fatalf("GradeOf returned %v", err)
	}
	if grade != standard.GradePoor {
		t.Errorf("GradeOf = %q, want poor", grade)
	}
	if _, err := built.GradeOf("NOPE", 1); !errors.Is(err, errs.LimitMissing) {
		t.Errorf("GradeOf of an unknown indicator returned %v", err)
	}
}

func TestTableJudge(t *testing.T) {
	built := table(t)
	verdict, err := built.Judge(model.Reading{
		StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-15", Hour: 8, Value: 120,
	})
	if err != nil {
		t.Fatalf("Judge returned %v", err)
	}
	want := standard.Verdict{
		Indicator: "PM25", Value: 120, Grade: standard.GradePoor,
		GradeLabel: "中度超标", Threshold: 75, Compliant: false,
	}
	if verdict != want {
		t.Fatalf("Judge = %+v, want %+v", verdict, want)
	}

	good, err := built.Judge(model.Reading{Indicator: "PM25", Value: 60})
	if err != nil {
		t.Fatalf("Judge returned %v", err)
	}
	if !good.Compliant || good.Grade != standard.GradeGood {
		t.Fatalf("Judge of a good hour = %+v", good)
	}
	if _, err := built.Judge(model.Reading{Indicator: "NOPE"}); !errors.Is(err, errs.LimitMissing) {
		t.Errorf("Judge of an unknown indicator returned %v", err)
	}
}

func TestViolationOfACompliantReading(t *testing.T) {
	limit := pm25()
	for _, value := range []float64{0, 30, 35, 60, 75} {
		reading := model.Reading{StationID: "ST-AIR01", Indicator: "PM25", Value: value}
		if got := standard.Violation(reading, limit); got != nil {
			t.Errorf("Violation of %v = %v, want nil", value, got)
		}
	}
}

func TestViolationOfAReadingAboveTheLimit(t *testing.T) {
	limit := pm25()
	reading := model.Reading{
		StationID: "ST-AIR03", Indicator: "PM25", Date: "2026-08-15", Hour: 14, Value: 170,
	}
	violation := standard.Violation(reading, limit)
	if violation == nil {
		t.Fatal("Violation of a severe hour = nil")
	}
	if violation.Code != errs.CodeLimitExceeded {
		t.Errorf("Code = %q", violation.Code)
	}
	if !errors.Is(violation, errs.LimitExceeded) {
		t.Error("the violation does not classify as LimitExceeded")
	}
	for _, want := range []string{"ST-AIR03", "PM25", "重度超标", "75.00"} {
		if !contains(violation.Detail, want) {
			t.Errorf("the detail never says %q: %s", want, violation.Detail)
		}
	}
}

func TestViolationIsATypedPointer(t *testing.T) {
	// Violation answers with a *Coded so a caller can read the code off it. That
	// also means a caller must not hand the result straight to an error interface
	// when it is nil: the interface would not be nil.
	limit := pm25()
	nilViolation := standard.Violation(model.Reading{Indicator: "PM25", Value: 30}, limit)
	if nilViolation != nil {
		t.Fatal("a compliant reading produced a violation")
	}

	var asError error = nilViolation
	if asError == nil {
		t.Fatal("a nil *Coded put into an error interface should not compare equal to nil; " +
			"this is exactly the trap callers have to avoid")
	}
	if got := errs.CodeOf(asError); got != "" {
		t.Errorf("CodeOf of the trapped value = %q", got)
	}
}

func TestViolationUsesTheThresholdOfTheScale(t *testing.T) {
	water := codmn()
	reading := model.Reading{StationID: "ST-WAT03", Indicator: "CODMN", Value: 7}
	violation := standard.Violation(reading, water)
	if violation == nil {
		t.Fatal("7 mg/L of CODMN is above the limit of 6 but no violation came back")
	}
	if !contains(violation.Detail, "6.00") {
		t.Errorf("the detail does not mention the threshold: %s", violation.Detail)
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
