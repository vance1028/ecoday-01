package store_test

import (
	"errors"
	"testing"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/store"
)

func TestNextReadingIDCountsUp(t *testing.T) {
	st := store.New()
	want := []string{"RD-000001", "RD-000002", "RD-000003"}
	for _, expected := range want {
		if got := st.NextReadingID(); got != expected {
			t.Fatalf("NextReadingID = %q, want %q", got, expected)
		}
	}
}

func TestPutAndReadStation(t *testing.T) {
	st := store.New()
	station := model.Station{
		ID: "ST-AIR01", Name: "城东空气自动监测站", Medium: model.MediumAir,
		State: model.StationOnline, District: "城东区",
		Indicators: []string{"PM25", "O3"},
	}
	if err := st.PutStation(station); err != nil {
		t.Fatalf("PutStation returned %v", err)
	}

	stored, err := st.Station("ST-AIR01")
	if err != nil {
		t.Fatalf("Station returned %v", err)
	}
	if stored.Name != station.Name || stored.District != station.District {
		t.Fatalf("stored = %+v", stored)
	}

	// The store hands out copies, so mutating what came back changes nothing.
	stored.Indicators[0] = "NO2"
	again, err := st.Station("ST-AIR01")
	if err != nil {
		t.Fatalf("Station returned %v", err)
	}
	if again.Indicators[0] != "PM25" {
		t.Fatalf("the store handed out its own slice: %v", again.Indicators)
	}
}

func TestStationRefusals(t *testing.T) {
	st := store.New()
	if err := st.PutStation(model.Station{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutStation without an id returned %v", err)
	}
	if _, err := st.Station("ST-NOPE"); !errors.Is(err, errs.StationNotFound) {
		t.Errorf("Station of an unknown point returned %v", err)
	}
}

func TestListStationsFilters(t *testing.T) {
	st := store.New()
	stations := []model.Station{
		{ID: "ST-AIR02", Medium: model.MediumAir, State: model.StationOnline, District: "湖西区"},
		{ID: "ST-AIR01", Medium: model.MediumAir, State: model.StationOnline, District: "城东区"},
		{ID: "ST-AIR04", Medium: model.MediumAir, State: model.StationMaintenance, District: "城东区"},
		{ID: "ST-WAT01", Medium: model.MediumWater, State: model.StationOnline, District: "湖西区"},
		{ID: "ST-SOL03", Medium: model.MediumSoil, State: model.StationRetired, District: "江南区"},
	}
	for _, station := range stations {
		if err := st.PutStation(station); err != nil {
			t.Fatalf("PutStation returned %v", err)
		}
	}

	all := st.ListStations(store.StationFilter{})
	if len(all) != 5 {
		t.Fatalf("the store holds %d point(s), want 5", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].ID >= all[i].ID {
			t.Fatalf("the points are not sorted: %s then %s", all[i-1].ID, all[i].ID)
		}
	}

	cases := []struct {
		name   string
		filter store.StationFilter
		want   int
	}{
		{"air", store.StationFilter{Medium: model.MediumAir}, 3},
		{"water", store.StationFilter{Medium: model.MediumWater}, 1},
		{"online", store.StationFilter{State: model.StationOnline}, 3},
		{"retired", store.StationFilter{State: model.StationRetired}, 1},
		{"one district", store.StationFilter{District: "城东区"}, 2},
		{"air in 城东区", store.StationFilter{Medium: model.MediumAir, District: "城东区"}, 2},
		{"online air in 城东区", store.StationFilter{
			Medium: model.MediumAir, State: model.StationOnline, District: "城东区"}, 1},
		{"nothing matches", store.StationFilter{District: "海北区"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(st.ListStations(tc.filter)); got != tc.want {
				t.Fatalf("the filter matched %d point(s), want %d", got, tc.want)
			}
		})
	}
}

func TestPutAndReadIndicator(t *testing.T) {
	st := store.New()
	indicator := model.Indicator{
		Code: "PM25", Name: "细颗粒物", Medium: model.MediumAir, Unit: "µg/m³", Decimals: 1,
	}
	if err := st.PutIndicator(indicator); err != nil {
		t.Fatalf("PutIndicator returned %v", err)
	}
	stored, err := st.Indicator("PM25")
	if err != nil {
		t.Fatalf("Indicator returned %v", err)
	}
	if stored != indicator {
		t.Fatalf("stored = %+v", stored)
	}
	if err := st.PutIndicator(model.Indicator{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutIndicator without a code returned %v", err)
	}
	if _, err := st.Indicator("NOPE"); !errors.Is(err, errs.IndicatorUnknown) {
		t.Errorf("Indicator of an unknown code returned %v", err)
	}
}

func TestListIndicatorsIsSorted(t *testing.T) {
	st := store.New()
	for _, code := range []string{"PM25", "CODMN", "O3", "NH3N"} {
		if err := st.PutIndicator(model.Indicator{Code: code}); err != nil {
			t.Fatalf("PutIndicator returned %v", err)
		}
	}
	got := st.ListIndicators()
	want := []string{"CODMN", "NH3N", "O3", "PM25"}
	if len(got) != len(want) {
		t.Fatalf("the store holds %d indicator(s), want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Code != want[i] {
			t.Errorf("indicator %d = %q, want %q", i, got[i].Code, want[i])
		}
	}
}

func TestPutReadingRefusesATakenSlot(t *testing.T) {
	st := store.New()
	first := model.Reading{
		ID: "RD-000001", StationID: "ST-AIR01", Indicator: "PM25",
		Date: "2026-08-15", Hour: 8, Value: 120,
	}
	if err := st.PutReading(first); err != nil {
		t.Fatalf("PutReading returned %v", err)
	}

	second := first
	second.ID = "RD-000002"
	second.Value = 60
	if err := st.PutReading(second); !errors.Is(err, errs.ReadingDuplicate) {
		t.Fatalf("PutReading of a taken slot returned %v", err)
	}

	// Writing the same reading again is an update, not a duplicate.
	updated := first
	updated.Value = 99
	if err := st.PutReading(updated); err != nil {
		t.Fatalf("PutReading of the same reading returned %v", err)
	}
	stored, err := st.Reading("RD-000001")
	if err != nil {
		t.Fatalf("Reading returned %v", err)
	}
	if stored.Value != 99 {
		t.Fatalf("Value = %v, want the updated 99", stored.Value)
	}

	// A different hour is a different slot.
	other := first
	other.ID = "RD-000003"
	other.Hour = 9
	if err := st.PutReading(other); err != nil {
		t.Fatalf("PutReading of another hour returned %v", err)
	}
}

func TestReadingRefusals(t *testing.T) {
	st := store.New()
	if err := st.PutReading(model.Reading{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutReading without an id returned %v", err)
	}
	if _, err := st.Reading("RD-999999"); !errors.Is(err, errs.ReadingNotFound) {
		t.Errorf("Reading of an unknown id returned %v", err)
	}
	if err := st.DeleteReading("RD-999999"); !errors.Is(err, errs.ReadingNotFound) {
		t.Errorf("DeleteReading of an unknown id returned %v", err)
	}
}

func TestDeleteReadingFreesTheSlot(t *testing.T) {
	st := store.New()
	reading := model.Reading{
		ID: "RD-000001", StationID: "ST-AIR01", Indicator: "PM25",
		Date: "2026-08-15", Hour: 8, Value: 120,
	}
	if err := st.PutReading(reading); err != nil {
		t.Fatalf("PutReading returned %v", err)
	}
	if err := st.DeleteReading("RD-000001"); err != nil {
		t.Fatalf("DeleteReading returned %v", err)
	}

	replacement := reading
	replacement.ID = "RD-000002"
	if err := st.PutReading(replacement); err != nil {
		t.Fatalf("the slot was not freed: %v", err)
	}
}

func TestListReadingsFiltersAndSorts(t *testing.T) {
	st := store.New()
	readings := []model.Reading{
		{ID: "RD-000001", StationID: "ST-AIR02", Indicator: "PM25", Date: "2026-08-15", Hour: 8},
		{ID: "RD-000002", StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-15", Hour: 8},
		{ID: "RD-000003", StationID: "ST-AIR01", Indicator: "O3", Date: "2026-08-15", Hour: 8},
		{ID: "RD-000004", StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-14", Hour: 8},
	}
	for _, reading := range readings {
		if err := st.PutReading(reading); err != nil {
			t.Fatalf("PutReading returned %v", err)
		}
	}

	all := st.ListReadings(store.ReadingFilter{})
	if len(all) != 4 {
		t.Fatalf("the store holds %d reading(s), want 4", len(all))
	}
	if all[0].ID != "RD-000004" {
		t.Errorf("the oldest reading is %q", all[0].ID)
	}

	cases := []struct {
		name   string
		filter store.ReadingFilter
		want   int
	}{
		{"one point", store.ReadingFilter{StationID: "ST-AIR01"}, 3},
		{"one indicator", store.ReadingFilter{Indicator: "PM25"}, 3},
		{"one date", store.ReadingFilter{Date: "2026-08-15"}, 3},
		{"point and indicator", store.ReadingFilter{StationID: "ST-AIR01", Indicator: "PM25"}, 2},
		{"all three", store.ReadingFilter{
			StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-15"}, 1},
		{"nothing matches", store.ReadingFilter{StationID: "ST-NOPE"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(st.ListReadings(tc.filter)); got != tc.want {
				t.Fatalf("the filter matched %d reading(s), want %d", got, tc.want)
			}
		})
	}
}

func TestPermits(t *testing.T) {
	st := store.New()
	permits := []*model.Permit{
		{ID: "PM-2026-002", District: "城东区", State: model.PermitActive},
		{ID: "PM-2026-001", District: "江南区", State: model.PermitActive},
		{ID: "PM-2026-003", District: "湖西区", State: model.PermitSuspended},
	}
	for _, permit := range permits {
		if err := st.PutPermit(permit); err != nil {
			t.Fatalf("PutPermit returned %v", err)
		}
	}

	all := st.ListPermits("")
	if len(all) != 3 {
		t.Fatalf("the store holds %d permit(s), want 3", len(all))
	}
	if all[0].ID != "PM-2026-001" {
		t.Errorf("the permits are not sorted: %s first", all[0].ID)
	}
	if got := len(st.ListPermits("城东区")); got != 1 {
		t.Errorf("城东区 holds %d permit(s), want 1", got)
	}

	stored, err := st.Permit("PM-2026-001")
	if err != nil {
		t.Fatalf("Permit returned %v", err)
	}
	stored.State = model.PermitRevoked
	again, err := st.Permit("PM-2026-001")
	if err != nil {
		t.Fatalf("Permit returned %v", err)
	}
	if again.State != model.PermitActive {
		t.Fatal("the store handed out its own record")
	}

	if err := st.PutPermit(nil); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutPermit(nil) returned %v", err)
	}
	if _, err := st.Permit("PM-NOPE"); !errors.Is(err, errs.PermitNotFound) {
		t.Errorf("Permit of an unknown id returned %v", err)
	}
}

func TestTasks(t *testing.T) {
	st := store.New()
	tasks := []*model.Task{
		{ID: "TK-0002", PermitID: "PM-2026-002", State: model.TaskOpen, Date: "2026-08-15"},
		{ID: "TK-0001", PermitID: "PM-2026-001", State: model.TaskOpen, Date: "2026-08-15"},
		{ID: "TK-0003", PermitID: "PM-2026-001", State: model.TaskDone, Date: "2026-08-14", Findings: 2},
	}
	for _, task := range tasks {
		if err := st.PutTask(task); err != nil {
			t.Fatalf("PutTask returned %v", err)
		}
	}

	all := st.ListTasks(store.TaskFilter{})
	if len(all) != 3 || all[0].ID != "TK-0001" {
		t.Fatalf("the tasks are wrong: %+v", all)
	}

	cases := []struct {
		name   string
		filter store.TaskFilter
		want   int
	}{
		{"one permit", store.TaskFilter{PermitID: "PM-2026-001"}, 2},
		{"open", store.TaskFilter{State: model.TaskOpen}, 2},
		{"done", store.TaskFilter{State: model.TaskDone}, 1},
		{"one date", store.TaskFilter{Date: "2026-08-15"}, 2},
		{"open on one date", store.TaskFilter{State: model.TaskOpen, Date: "2026-08-15"}, 2},
		{"nothing matches", store.TaskFilter{PermitID: "PM-NOPE"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(st.ListTasks(tc.filter)); got != tc.want {
				t.Fatalf("the filter matched %d task(s), want %d", got, tc.want)
			}
		})
	}

	if err := st.PutTask(nil); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutTask(nil) returned %v", err)
	}
	if _, err := st.Task("TK-NOPE"); !errors.Is(err, errs.TaskNotFound) {
		t.Errorf("Task of an unknown id returned %v", err)
	}
}

func TestActivities(t *testing.T) {
	st := store.New()
	activities := []*model.Activity{
		{ID: "AC-2026-02", Date: "2026-08-15", State: model.ActivityPlanned},
		{ID: "AC-2026-01", Date: "2026-08-15", State: model.ActivityPlanned},
		{ID: "AC-2026-09", Date: "2026-09-01", State: model.ActivityPlanned},
	}
	for _, activity := range activities {
		if err := st.PutActivity(activity); err != nil {
			t.Fatalf("PutActivity returned %v", err)
		}
	}

	all := st.ListActivities("")
	if len(all) != 3 || all[0].ID != "AC-2026-01" {
		t.Fatalf("the activities are wrong: %+v", all)
	}
	if got := len(st.ListActivities("2026-08-15")); got != 2 {
		t.Errorf("the ecology day holds %d activity(s), want 2", got)
	}

	stored, err := st.Activity("AC-2026-01")
	if err != nil {
		t.Fatalf("Activity returned %v", err)
	}
	stored.CheckedIn = 999
	again, err := st.Activity("AC-2026-01")
	if err != nil {
		t.Fatalf("Activity returned %v", err)
	}
	if again.CheckedIn != 0 {
		t.Fatal("the store handed out its own record")
	}

	if err := st.PutActivity(nil); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutActivity(nil) returned %v", err)
	}
	if _, err := st.Activity("AC-NOPE"); !errors.Is(err, errs.ActivityNotFound) {
		t.Errorf("Activity of an unknown id returned %v", err)
	}
}

func TestLedgerKeepsTheOrderItWasWrittenIn(t *testing.T) {
	st := store.New()
	entries := []model.LedgerEntry{
		{ActivityID: "AC-2026-02", Date: "2026-08-15", CheckedIn: 96, Outcome: "settled"},
		{ActivityID: "AC-2026-01", Date: "2026-08-15", CheckedIn: 216, Outcome: "settled"},
		{ActivityID: "AC-2026-01", Date: "2026-08-15", Outcome: "refused"},
	}
	for _, entry := range entries {
		st.AppendLedger(entry)
	}

	all := st.Ledger("")
	if len(all) != 3 {
		t.Fatalf("the ledger holds %d line(s), want 3", len(all))
	}
	for i := range entries {
		if all[i] != entries[i] {
			t.Errorf("line %d = %+v, want %+v", i, all[i], entries[i])
		}
	}

	one := st.Ledger("AC-2026-01")
	if len(one) != 2 {
		t.Fatalf("AC-2026-01 holds %d line(s), want 2", len(one))
	}
	if one[0].CheckedIn != 216 || one[1].Outcome != "refused" {
		t.Fatalf("the lines of AC-2026-01 are wrong: %+v", one)
	}
	if got := len(st.Ledger("AC-NOPE")); got != 0 {
		t.Errorf("an unknown activity holds %d line(s)", got)
	}
}

func TestEmptyStoreAnswersEmptyLists(t *testing.T) {
	st := store.New()
	if got := st.ListStations(store.StationFilter{}); len(got) != 0 || got == nil {
		t.Errorf("ListStations = %v", got)
	}
	if got := st.ListIndicators(); len(got) != 0 || got == nil {
		t.Errorf("ListIndicators = %v", got)
	}
	if got := st.ListReadings(store.ReadingFilter{}); len(got) != 0 || got == nil {
		t.Errorf("ListReadings = %v", got)
	}
	if got := st.ListPermits(""); len(got) != 0 || got == nil {
		t.Errorf("ListPermits = %v", got)
	}
	if got := st.ListTasks(store.TaskFilter{}); len(got) != 0 || got == nil {
		t.Errorf("ListTasks = %v", got)
	}
	if got := st.ListActivities(""); len(got) != 0 || got == nil {
		t.Errorf("ListActivities = %v", got)
	}
	if got := st.Ledger(""); len(got) != 0 || got == nil {
		t.Errorf("Ledger = %v", got)
	}
}
