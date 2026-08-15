package monitor_test

import (
	"errors"
	"testing"

	"ecoday/internal/errs"
	"ecoday/internal/monitor"
	"ecoday/internal/seed"
	"ecoday/internal/store"
)

// The tests in this file pin what Check and CheckDaily answer.
//
// 这两个方法回答的是「达标了没有」，答案是一个 error：nil 表示达标。判定本身来自
// standard.Violation，而它交出来的是 *errs.Coded——一个具体的指针类型。一个 nil 的
// *Coded 一旦被放进 error 接口，接口就不再是 nil 了，调用方会把达标读成不达标。
// 所以这两个方法必须自己把「没有违规」变成真正的 nil error。

// compliantHours are hours the demo network met the standard in.
var compliantHours = []struct {
	stationID string
	indicator string
	hour      int
}{
	{"ST-AIR01", "PM25", 0},
	{"ST-AIR01", "PM25", 12},
	{"ST-AIR01", "O3", 0},
	{"ST-AIR02", "PM25", 0},
	{"ST-AIR02", "PM25", 23},
	{"ST-AIR03", "PM25", 0},
	{"ST-WAT01", "CODMN", 0},
	{"ST-WAT02", "CODMN", 0},
	{"ST-SOL01", "PBSOIL", 8},
}

// hourID looks up the reading of one station hour.
func hourID(t *testing.T, st *store.Store, stationID, indicator string, hour int) string {
	t.Helper()
	for _, reading := range st.ListReadings(store.ReadingFilter{
		StationID: stationID, Indicator: indicator, Date: seed.EcoDay,
	}) {
		if reading.Hour == hour {
			return reading.ID
		}
	}
	t.Fatalf("%s reported no %s at %02d:00", stationID, indicator, hour)
	return ""
}

func TestCheckReportsNilForACompliantHour(t *testing.T) {
	service, st := newService(t)
	for _, tc := range compliantHours {
		id := hourID(t, st, tc.stationID, tc.indicator, tc.hour)
		err := service.Check(id)
		if err != nil {
			t.Errorf("Check(%s) for %s %s %02d:00 returned %v, want nil",
				id, tc.stationID, tc.indicator, tc.hour, err)
		}
	}
}

func TestCheckReportsNilThatComparesEqualToNil(t *testing.T) {
	service, st := newService(t)
	id := hourID(t, st, "ST-AIR02", "PM25", 0)

	err := service.Check(id)
	// This is the whole point: the interface value itself has to be nil, not a
	// nil pointer wrapped in an interface.
	if err != nil {
		t.Fatalf("Check returned a non-nil error %v for a compliant hour; "+
			"CodeOf says %q, which is the signature of a typed nil pointer sitting "+
			"in an error interface", err, errs.CodeOf(err))
	}
}

func TestCheckReportsTheViolationOfAnHourAboveTheLimit(t *testing.T) {
	service, st := newService(t)
	cases := []struct {
		stationID string
		indicator string
		hour      int
	}{
		{"ST-AIR01", "PM25", 8},
		{"ST-AIR01", "PM25", 9},
		{"ST-AIR01", "PM25", 20},
		{"ST-AIR01", "O3", 15},
		{"ST-AIR03", "PM25", 14},
		{"ST-WAT01", "CODMN", 6},
		{"ST-WAT02", "CODMN", 14},
		{"ST-SOL02", "PBSOIL", 11},
	}
	for _, tc := range cases {
		id := hourID(t, st, tc.stationID, tc.indicator, tc.hour)
		err := service.Check(id)
		if err == nil {
			t.Errorf("Check(%s) for %s %s %02d:00 returned nil, want a violation",
				id, tc.stationID, tc.indicator, tc.hour)
			continue
		}
		if !errors.Is(err, errs.LimitExceeded) {
			t.Errorf("Check(%s) returned %v, want LimitExceeded", id, err)
		}
		if got := errs.CodeOf(err); got != errs.CodeLimitExceeded {
			t.Errorf("CodeOf = %q, want %q", got, errs.CodeLimitExceeded)
		}
		if got := errs.DetailOf(err); got == "" {
			t.Errorf("the violation of %s carries no detail", id)
		}
	}
}

func TestCheckReportsEveryHourOfACleanDay(t *testing.T) {
	service, st := newService(t)
	// ST-AIR02 met the standard every hour of the ecology day, so not one of its
	// twenty four readings may come back as a failure.
	readings := st.ListReadings(store.ReadingFilter{
		StationID: "ST-AIR02", Indicator: "PM25", Date: seed.EcoDay,
	})
	if len(readings) != 24 {
		t.Fatalf("ST-AIR02 reported %d hour(s), want 24", len(readings))
	}
	failures := 0
	for _, reading := range readings {
		if err := service.Check(reading.ID); err != nil {
			failures++
			if failures == 1 {
				t.Errorf("Check(%s) at %02d:00 returned %v", reading.ID, reading.Hour, err)
			}
		}
	}
	if failures != 0 {
		t.Fatalf("%d of the 24 compliant hours of ST-AIR02 came back as failures", failures)
	}
}

func TestCheckReportsTheRightCountOverTheWholeDay(t *testing.T) {
	service, st := newService(t)
	readings := st.ListReadings(store.ReadingFilter{Date: seed.EcoDay})
	if len(readings) != 199 {
		t.Fatalf("the ecology day holds %d reading(s), want 199", len(readings))
	}

	failures := 0
	for _, reading := range readings {
		if err := service.Check(reading.ID); err != nil {
			failures++
		}
	}
	// The exceedance list is built from the same limits, so the two have to agree.
	want := len(service.Exceedances(store.ReadingFilter{Date: seed.EcoDay}))
	if want != 39 {
		t.Fatalf("the exceedance list holds %d hour(s), want 39", want)
	}
	if failures != want {
		t.Fatalf("Check failed on %d of %d reading(s) but only %d went above the limit",
			failures, len(readings), want)
	}
}

func TestCheckReportsTheMissingReading(t *testing.T) {
	service, _ := newService(t)
	err := service.Check("RD-999999")
	if !errors.Is(err, errs.ReadingNotFound) {
		t.Fatalf("Check of an unknown reading returned %v, want ReadingNotFound", err)
	}
}

func TestCheckReportsNilForACompliantDailyAverage(t *testing.T) {
	service, _ := newService(t)
	cases := []struct {
		stationID string
		indicator string
	}{
		{"ST-AIR01", "PM25"},
		{"ST-AIR01", "O3"},
		{"ST-AIR02", "PM25"},
		{"ST-WAT01", "CODMN"},
		{"ST-WAT02", "CODMN"},
		{"ST-SOL01", "PBSOIL"},
	}
	for _, tc := range cases {
		if err := service.CheckDaily(tc.stationID, tc.indicator, seed.EcoDay); err != nil {
			t.Errorf("CheckDaily(%s, %s) returned %v, want nil",
				tc.stationID, tc.indicator, err)
		}
	}
}

func TestCheckReportsTheViolationOfADailyAverageAboveTheLimit(t *testing.T) {
	service, _ := newService(t)
	cases := []struct {
		stationID string
		indicator string
	}{
		{"ST-AIR03", "PM25"},
		{"ST-WAT03", "CODMN"},
		{"ST-SOL02", "PBSOIL"},
	}
	for _, tc := range cases {
		err := service.CheckDaily(tc.stationID, tc.indicator, seed.EcoDay)
		if err == nil {
			t.Errorf("CheckDaily(%s, %s) returned nil, want a violation",
				tc.stationID, tc.indicator)
			continue
		}
		if !errors.Is(err, errs.LimitExceeded) {
			t.Errorf("CheckDaily(%s, %s) returned %v, want LimitExceeded",
				tc.stationID, tc.indicator, err)
		}
	}
}

func TestCheckReportsAgreeWithTheDailyAverage(t *testing.T) {
	service, _ := newService(t)
	cases := []struct {
		stationID string
		indicator string
	}{
		{"ST-AIR01", "PM25"},
		{"ST-AIR01", "O3"},
		{"ST-AIR02", "PM25"},
		{"ST-AIR03", "PM25"},
		{"ST-WAT01", "CODMN"},
		{"ST-WAT02", "CODMN"},
		{"ST-WAT03", "CODMN"},
		{"ST-SOL01", "PBSOIL"},
		{"ST-SOL02", "PBSOIL"},
	}
	for _, tc := range cases {
		average, err := service.Daily(tc.stationID, tc.indicator, seed.EcoDay)
		if err != nil {
			t.Fatalf("Daily(%s, %s) returned %v", tc.stationID, tc.indicator, err)
		}
		checkErr := service.CheckDaily(tc.stationID, tc.indicator, seed.EcoDay)
		if average.Compliant != (checkErr == nil) {
			t.Errorf("%s %s: Daily says compliant=%v but CheckDaily returned %v",
				tc.stationID, tc.indicator, average.Compliant, checkErr)
		}
	}
}

func TestCheckReportsTheMissingPointAndIndicator(t *testing.T) {
	service, _ := newService(t)
	if err := service.CheckDaily("ST-NOPE", "PM25", seed.EcoDay); !errors.Is(err, errs.StationNotFound) {
		t.Errorf("CheckDaily of an unknown point returned %v", err)
	}
	if err := service.CheckDaily("ST-AIR01", "NOPE", seed.EcoDay); !errors.Is(err, errs.LimitMissing) {
		t.Errorf("CheckDaily of an unknown indicator returned %v", err)
	}
	if err := service.CheckDaily("ST-AIR01", "NO2", seed.EcoDay); !errors.Is(err, errs.ReadingNotFound) {
		t.Errorf("CheckDaily of an indicator with no readings returned %v", err)
	}
}

func TestCheckReportsNilForAFreshlyStoredCompliantReading(t *testing.T) {
	service, _ := newService(t)
	// A reading that has just come in and is well inside the limit has to pass.
	reading, err := service.Accept(monitor.Submission{
		StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 3, Value: 24,
	})
	if err != nil {
		t.Fatalf("Accept returned %v", err)
	}
	if err := service.Check(reading.ID); err != nil {
		t.Fatalf("Check of a fresh compliant reading returned %v, want nil", err)
	}

	// And one that has just come in above the limit has to fail.
	bad, err := service.Accept(monitor.Submission{
		StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 4, Value: 240,
	})
	if err != nil {
		t.Fatalf("Accept returned %v", err)
	}
	if err := service.Check(bad.ID); !errors.Is(err, errs.LimitExceeded) {
		t.Fatalf("Check of a fresh reading above the limit returned %v", err)
	}
}

func TestCheckReportsNothingForEveryCompliantPointOfTheBoards(t *testing.T) {
	service, _ := newService(t)
	// 三条线上达标的点位，日均判定都必须是 nil。
	for _, tc := range []struct {
		stationID string
		indicator string
	}{
		{"ST-AIR01", "PM25"},
		{"ST-AIR02", "PM25"},
		{"ST-WAT01", "CODMN"},
		{"ST-WAT02", "CODMN"},
		{"ST-SOL01", "PBSOIL"},
	} {
		err := service.CheckDaily(tc.stationID, tc.indicator, seed.EcoDay)
		if err == nil {
			continue
		}
		t.Errorf("CheckDaily(%s, %s) returned %v; CodeOf says %q",
			tc.stationID, tc.indicator, err, errs.CodeOf(err))
	}
}
