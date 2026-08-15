package monitor_test

import (
	"errors"
	"math"
	"testing"

	"ecoday/internal/errs"
	"ecoday/internal/monitor"
	"ecoday/internal/seed"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// newService builds a monitoring service on the demo data set.
func newService(t *testing.T) (*monitor.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return monitor.New(st, seed.Table()), st
}

// close reports whether two values are the same to within a hair.
func near(got, want float64) bool {
	return math.Abs(got-want) < 1e-9
}

func TestAcceptStoresAReading(t *testing.T) {
	service, st := newService(t)
	reading, err := service.Accept(monitor.Submission{
		StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 8, Value: 36,
	})
	if err != nil {
		t.Fatalf("Accept returned %v", err)
	}
	if reading.ID == "" {
		t.Fatal("the reading has no identifier")
	}
	stored, err := st.Reading(reading.ID)
	if err != nil {
		t.Fatalf("the reading was not stored: %v", err)
	}
	if stored.Value != 36 || stored.Hour != 8 {
		t.Fatalf("stored = %+v", stored)
	}
}

func TestAcceptStoresAReadingThatIsAboveTheLimit(t *testing.T) {
	service, _ := newService(t)
	// An hour above the limit is a valid reading of a bad hour, not a refusal.
	reading, err := service.Accept(monitor.Submission{
		StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 9, Value: 220,
	})
	if err != nil {
		t.Fatalf("Accept refused an hour above the limit: %v", err)
	}
	verdict, err := service.Judge(reading.ID)
	if err != nil {
		t.Fatalf("Judge returned %v", err)
	}
	if verdict.Compliant {
		t.Fatalf("220 µg/m³ of NO2 is above the limit of 80 but the verdict is %+v", verdict)
	}
}

func TestAcceptRefusals(t *testing.T) {
	cases := []struct {
		name string
		req  monitor.Submission
		want *errs.Coded
	}{
		{
			"hour below the day",
			monitor.Submission{StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: -1},
			errs.ReadingInvalid,
		},
		{
			"hour past the day",
			monitor.Submission{StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 24},
			errs.ReadingInvalid,
		},
		{
			"negative value",
			monitor.Submission{StationID: "ST-AIR01", Indicator: "NO2",
				Date: seed.EcoDay, Hour: 8, Value: -1},
			errs.ReadingInvalid,
		},
		{
			"broken date",
			monitor.Submission{StationID: "ST-AIR01", Indicator: "NO2", Date: "今天", Hour: 8},
			errs.ReadingInvalid,
		},
		{
			"unknown point",
			monitor.Submission{StationID: "ST-NOPE", Indicator: "NO2", Date: seed.EcoDay, Hour: 8},
			errs.StationNotFound,
		},
		{
			"point under maintenance",
			monitor.Submission{StationID: "ST-AIR04", Indicator: "PM25", Date: seed.EcoDay, Hour: 8},
			errs.StationOffline,
		},
		{
			"retired point",
			monitor.Submission{StationID: "ST-SOL03", Indicator: "PBSOIL", Date: seed.EcoDay, Hour: 8},
			errs.StationOffline,
		},
		{
			"indicator the point does not report",
			monitor.Submission{StationID: "ST-AIR02", Indicator: "NO2", Date: seed.EcoDay, Hour: 8},
			errs.IndicatorUnknown,
		},
		{
			"slot already filled",
			monitor.Submission{StationID: "ST-AIR01", Indicator: "PM25",
				Date: seed.EcoDay, Hour: 8, Value: 60},
			errs.ReadingDuplicate,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newService(t)
			_, err := service.Accept(tc.req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Accept returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAcceptTakesTheHoursAtTheEdgesOfTheDay(t *testing.T) {
	service, _ := newService(t)
	for _, hour := range []int{0, 23} {
		if _, err := service.Accept(monitor.Submission{
			StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: hour, Value: 30,
		}); err != nil {
			t.Errorf("Accept of hour %d returned %v", hour, err)
		}
	}
}

func TestAcceptTakesZero(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Accept(monitor.Submission{
		StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 1, Value: 0,
	}); err != nil {
		t.Fatalf("Accept of a zero reading returned %v", err)
	}
}

func TestAcceptBatchStoresWhatItCan(t *testing.T) {
	service, _ := newService(t)
	result := service.AcceptBatch([]monitor.Submission{
		{StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 1, Value: 30},
		{StationID: "ST-NOPE", Indicator: "NO2", Date: seed.EcoDay, Hour: 1, Value: 30},
		{StationID: "ST-AIR01", Indicator: "PM25", Date: seed.EcoDay, Hour: 8, Value: 60},
		{StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 2, Value: 31},
	})
	if result.Submitted != 4 {
		t.Errorf("Submitted = %d, want 4", result.Submitted)
	}
	if result.Stored != 2 {
		t.Errorf("Stored = %d, want 2", result.Stored)
	}
	if result.Refused != 2 {
		t.Errorf("Refused = %d, want 2", result.Refused)
	}
	if len(result.Outcomes) != 4 {
		t.Fatalf("Outcomes holds %d entry(s), want 4", len(result.Outcomes))
	}
	if !result.Outcomes[0].Stored() {
		t.Error("the first submission should have been stored")
	}
	if result.Outcomes[1].Code != errs.CodeStationNotFound {
		t.Errorf("outcome 1 carries %q", result.Outcomes[1].Code)
	}
	if result.Outcomes[2].Code != errs.CodeReadingDuplicate {
		t.Errorf("outcome 2 carries %q", result.Outcomes[2].Code)
	}
	if result.Outcomes[3].ReadingID == "" {
		t.Error("the last submission should have been stored")
	}
}

func TestAcceptBatchOfNothing(t *testing.T) {
	service, _ := newService(t)
	result := service.AcceptBatch(nil)
	if result.Submitted != 0 || result.Stored != 0 || result.Refused != 0 {
		t.Fatalf("result = %+v", result)
	}
	if result.Outcomes == nil {
		t.Error("Outcomes is nil, want an empty list")
	}
}

func TestDrop(t *testing.T) {
	service, st := newService(t)
	readings := service.Readings(store.ReadingFilter{
		StationID: "ST-AIR01", Indicator: "PM25", Date: seed.EcoDay,
	})
	if len(readings) != 24 {
		t.Fatalf("the point reported %d hour(s), want 24", len(readings))
	}
	if err := service.Drop(readings[0].ID); err != nil {
		t.Fatalf("Drop returned %v", err)
	}
	if _, err := st.Reading(readings[0].ID); !errors.Is(err, errs.ReadingNotFound) {
		t.Fatalf("the reading survived the drop: %v", err)
	}
	if err := service.Drop(readings[0].ID); !errors.Is(err, errs.ReadingNotFound) {
		t.Fatalf("dropping twice returned %v", err)
	}
}

func TestReadingsFilters(t *testing.T) {
	service, _ := newService(t)
	if got := len(service.Readings(store.ReadingFilter{})); got != 223 {
		t.Fatalf("the network reported %d reading(s), want 223", got)
	}
	if got := len(service.Readings(store.ReadingFilter{Date: seed.EcoDay})); got != 199 {
		t.Errorf("the ecology day holds %d reading(s), want 199", got)
	}
	if got := len(service.Readings(store.ReadingFilter{Date: seed.PreviousDay})); got != 24 {
		t.Errorf("the day before holds %d reading(s), want 24", got)
	}
	if got := len(service.Readings(store.ReadingFilter{StationID: "ST-AIR01"})); got != 72 {
		t.Errorf("ST-AIR01 reported %d reading(s), want 72", got)
	}
	if got := len(service.Readings(store.ReadingFilter{Indicator: "PBSOIL"})); got != 7 {
		t.Errorf("PBSOIL holds %d reading(s), want 7", got)
	}
}

func TestJudge(t *testing.T) {
	service, _ := newService(t)
	readings := service.Readings(store.ReadingFilter{
		StationID: "ST-AIR03", Indicator: "PM25", Date: seed.EcoDay,
	})
	byHour := map[int]string{}
	for _, reading := range readings {
		byHour[reading.Hour] = reading.ID
	}

	verdict, err := service.Judge(byHour[14])
	if err != nil {
		t.Fatalf("Judge returned %v", err)
	}
	if verdict.Grade != standard.GradeSevere || verdict.Compliant {
		t.Fatalf("the 14:00 hour of ST-AIR03 was graded %+v", verdict)
	}
	if !near(verdict.Threshold, 75) {
		t.Errorf("Threshold = %v, want 75", verdict.Threshold)
	}

	good, err := service.Judge(byHour[0])
	if err != nil {
		t.Fatalf("Judge returned %v", err)
	}
	if !good.Compliant || good.Grade != standard.GradeGood {
		t.Fatalf("the 00:00 hour of ST-AIR03 was graded %+v", good)
	}
	if _, err := service.Judge("RD-999999"); !errors.Is(err, errs.ReadingNotFound) {
		t.Errorf("Judge of an unknown reading returned %v", err)
	}
}

func TestDaily(t *testing.T) {
	cases := []struct {
		stationID string
		indicator string
		hours     int
		value     float64
		grade     standard.Grade
		compliant bool
		complete  bool
	}{
		{"ST-AIR01", "PM25", 24, 67, standard.GradeGood, true, true},
		{"ST-AIR01", "O3", 24, 151, standard.GradeGood, true, true},
		{"ST-AIR02", "PM25", 24, 30, standard.GradeExcellent, true, true},
		{"ST-AIR03", "PM25", 24, 85, standard.GradeFair, false, true},
		{"ST-WAT01", "CODMN", 24, 3.2, standard.GradeExcellent, true, true},
		{"ST-WAT02", "CODMN", 24, 5.3, standard.GradeGood, true, true},
		{"ST-WAT03", "CODMN", 24, 7, standard.GradeFair, false, true},
		{"ST-SOL01", "PBSOIL", 4, 55.5, standard.GradeExcellent, true, false},
		{"ST-SOL02", "PBSOIL", 3, 130, standard.GradeFair, false, false},
	}
	service, _ := newService(t)
	for _, tc := range cases {
		t.Run(tc.stationID+"-"+tc.indicator, func(t *testing.T) {
			average, err := service.Daily(tc.stationID, tc.indicator, seed.EcoDay)
			if err != nil {
				t.Fatalf("Daily returned %v", err)
			}
			if average.Hours != tc.hours {
				t.Errorf("Hours = %d, want %d", average.Hours, tc.hours)
			}
			if !near(average.Value, tc.value) {
				t.Errorf("Value = %v, want %v", average.Value, tc.value)
			}
			if average.Grade != tc.grade {
				t.Errorf("Grade = %q, want %q", average.Grade, tc.grade)
			}
			if average.Compliant != tc.compliant {
				t.Errorf("Compliant = %v, want %v", average.Compliant, tc.compliant)
			}
			if average.Complete() != tc.complete {
				t.Errorf("Complete = %v, want %v", average.Complete(), tc.complete)
			}
			if average.GradeLabel != standard.GradeLabel(tc.grade) {
				t.Errorf("GradeLabel = %q", average.GradeLabel)
			}
		})
	}
}

func TestDailyOfThePreviousDay(t *testing.T) {
	service, _ := newService(t)
	average, err := service.Daily("ST-AIR01", "PM25", seed.PreviousDay)
	if err != nil {
		t.Fatalf("Daily returned %v", err)
	}
	// 45 µg/m³ sits above the 35 of 优 but well under the 75 of the limit.
	if !near(average.Value, 45) || average.Grade != standard.GradeGood {
		t.Fatalf("the day before = %+v", average)
	}
	if !average.Compliant || !average.Complete() {
		t.Fatalf("the day before = %+v", average)
	}
}

func TestDailyRefusals(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Daily("ST-NOPE", "PM25", seed.EcoDay); !errors.Is(err, errs.StationNotFound) {
		t.Errorf("Daily of an unknown point returned %v", err)
	}
	if _, err := service.Daily("ST-AIR01", "NOPE", seed.EcoDay); !errors.Is(err, errs.LimitMissing) {
		t.Errorf("Daily of an unknown indicator returned %v", err)
	}
	if _, err := service.Daily("ST-AIR01", "NO2", seed.EcoDay); !errors.Is(err, errs.ReadingNotFound) {
		t.Errorf("Daily of an indicator with no readings returned %v", err)
	}
	if _, err := service.Daily("ST-AIR04", "PM25", seed.EcoDay); !errors.Is(err, errs.ReadingNotFound) {
		t.Errorf("Daily of a point under maintenance returned %v", err)
	}
}

func TestMinHoursPerDay(t *testing.T) {
	if monitor.MinHoursPerDay != 20 {
		t.Fatalf("MinHoursPerDay = %d, want 20", monitor.MinHoursPerDay)
	}
	average := monitor.Average{Hours: 20}
	if !average.Complete() {
		t.Error("twenty hours is enough")
	}
	average.Hours = 19
	if average.Complete() {
		t.Error("nineteen hours is not enough")
	}
}

func TestExceedancesOfTheEcologyDay(t *testing.T) {
	service, _ := newService(t)
	items := service.Exceedances(store.ReadingFilter{Date: seed.EcoDay})
	if len(items) != 39 {
		t.Fatalf("the ecology day holds %d exceeding hour(s), want 39", len(items))
	}
	for i := 1; i < len(items); i++ {
		if items[i-1].Hour > items[i].Hour {
			t.Fatalf("the hours are not in order: %d then %d", items[i-1].Hour, items[i].Hour)
		}
	}
	for _, item := range items {
		if standard.Compliant(item.Grade) {
			t.Errorf("%s %02d:00 met the standard but is on the list", item.StationID, item.Hour)
		}
	}
}

func TestExceedancesOfOnePoint(t *testing.T) {
	service, _ := newService(t)
	items := service.Exceedances(store.ReadingFilter{StationID: "ST-AIR01", Date: seed.EcoDay})
	if len(items) != 4 {
		t.Fatalf("ST-AIR01 holds %d exceeding hour(s), want 4: %+v", len(items), items)
	}
	want := []struct {
		hour      int
		indicator string
		grade     standard.Grade
	}{
		{8, "PM25", standard.GradePoor},
		{9, "PM25", standard.GradePoor},
		{15, "O3", standard.GradeFair},
		{20, "PM25", standard.GradeFair},
	}
	for i, expected := range want {
		if items[i].Hour != expected.hour {
			t.Errorf("item %d is hour %d, want %d", i, items[i].Hour, expected.hour)
		}
		if items[i].Indicator != expected.indicator {
			t.Errorf("item %d is %q, want %q", i, items[i].Indicator, expected.indicator)
		}
		if items[i].Grade != expected.grade {
			t.Errorf("item %d is %q, want %q", i, items[i].Grade, expected.grade)
		}
	}
}

func TestExceedancesOfACleanPoint(t *testing.T) {
	service, _ := newService(t)
	if got := service.Exceedances(store.ReadingFilter{
		StationID: "ST-AIR02", Date: seed.EcoDay,
	}); len(got) != 0 {
		t.Fatalf("ST-AIR02 met the standard all day but holds %d exceeding hour(s)", len(got))
	}
	if got := service.Exceedances(store.ReadingFilter{Date: seed.PreviousDay}); len(got) != 0 {
		t.Fatalf("the day before holds %d exceeding hour(s)", len(got))
	}
}

func TestExceedancesOfOneIndicator(t *testing.T) {
	service, _ := newService(t)
	items := service.Exceedances(store.ReadingFilter{Indicator: "CODMN", Date: seed.EcoDay})
	// ST-WAT03 spends the whole day above the limit, ST-WAT01 one hour and
	// ST-WAT02 one hour.
	if len(items) != 26 {
		t.Fatalf("CODMN holds %d exceeding hour(s), want 26", len(items))
	}
	byStation := map[string]int{}
	for _, item := range items {
		byStation[item.StationID]++
	}
	want := map[string]int{"ST-WAT01": 1, "ST-WAT02": 1, "ST-WAT03": 24}
	for station, expected := range want {
		if byStation[station] != expected {
			t.Errorf("%s holds %d exceeding hour(s), want %d", station, byStation[station], expected)
		}
	}
}
