package seed_test

import (
	"testing"

	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/notice"
	"ecoday/internal/seed"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// loaded returns a store with the demo data set in it.
func loaded(t *testing.T) *store.Store {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return st
}

func TestTheEcologyDayFacts(t *testing.T) {
	if seed.EcoDay != "2026-08-15" {
		t.Errorf("EcoDay = %q", seed.EcoDay)
	}
	if seed.EcoDayOrdinal != 4 {
		t.Errorf("EcoDayOrdinal = %d, want the fourth", seed.EcoDayOrdinal)
	}
	if seed.CodeEffectiveFrom != seed.EcoDay {
		t.Errorf("the environment code takes effect on %q, want the ecology day",
			seed.CodeEffectiveFrom)
	}
	if _, err := model.ParseDate(seed.EcoDay); err != nil {
		t.Errorf("EcoDay is not a date: %v", err)
	}
	if _, err := model.ParseDate(seed.PreviousDay); err != nil {
		t.Errorf("PreviousDay is not a date: %v", err)
	}
	if seed.PreviousDay >= seed.EcoDay {
		t.Errorf("%q is not before %q", seed.PreviousDay, seed.EcoDay)
	}
}

func TestLoadFillsTheStore(t *testing.T) {
	st := loaded(t)
	counts := map[string]int{
		"stations":   len(st.ListStations(store.StationFilter{})),
		"indicators": len(st.ListIndicators()),
		"readings":   len(st.ListReadings(store.ReadingFilter{})),
		"permits":    len(st.ListPermits("")),
		"tasks":      len(st.ListTasks(store.TaskFilter{})),
		"activities": len(st.ListActivities("")),
		"ledger":     len(st.Ledger("")),
	}
	want := map[string]int{
		"stations": 10, "indicators": 8, "readings": 223,
		"permits": 5, "tasks": 6, "activities": 5, "ledger": 1,
	}
	for what, expected := range want {
		if counts[what] != expected {
			t.Errorf("the data set holds %d %s, want %d", counts[what], what, expected)
		}
	}
}

func TestLoadIsNotRepeatable(t *testing.T) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("the first Load returned %v", err)
	}
	// Loading again would fill the same slots twice, which the store refuses
	// rather than quietly overwriting.
	if err := seed.Load(st); err == nil {
		t.Fatal("loading the data set twice onto one store reported success")
	}
}

func TestEveryStationReportsIndicatorsTheNetworkKnows(t *testing.T) {
	st := loaded(t)
	table := seed.Table()
	for _, station := range st.ListStations(store.StationFilter{}) {
		if !model.KnownMedium(station.Medium) {
			t.Errorf("%s watches %q", station.ID, station.Medium)
		}
		if len(station.Indicators) == 0 {
			t.Errorf("%s reports nothing", station.ID)
		}
		for _, code := range station.Indicators {
			indicator, err := st.Indicator(code)
			if err != nil {
				t.Errorf("%s reports %s, which is not in the data set", station.ID, code)
				continue
			}
			if indicator.Medium != station.Medium {
				t.Errorf("%s watches %q but reports %s, which belongs to %q",
					station.ID, station.Medium, code, indicator.Medium)
			}
			if _, err := table.Limit(code); err != nil {
				t.Errorf("%s has no limit on the books: %v", code, err)
			}
		}
	}
}

func TestEveryIndicatorHasAWholeScale(t *testing.T) {
	table := seed.Table()
	for _, indicator := range seed.Indicators() {
		limit, err := table.Limit(indicator.Code)
		if err != nil {
			t.Errorf("%s has no scale: %v", indicator.Code, err)
			continue
		}
		if len(limit.Bands) != len(standard.Grades()) {
			t.Errorf("%s has %d band(s), want one per grade", indicator.Code, len(limit.Bands))
		}
		if limit.Medium != indicator.Medium {
			t.Errorf("%s belongs to %q but its scale says %q",
				indicator.Code, indicator.Medium, limit.Medium)
		}
		if limit.Threshold() <= 0 {
			t.Errorf("%s has a threshold of %v", indicator.Code, limit.Threshold())
		}
		for i := 1; i < len(limit.Bands); i++ {
			if limit.Bands[i-1].Upper >= limit.Bands[i].Upper {
				t.Errorf("%s: the bands do not rise: %+v", indicator.Code, limit.Bands)
				break
			}
		}
		if indicator.Unit == "" || indicator.Name == "" {
			t.Errorf("%s = %+v", indicator.Code, indicator)
		}
		if indicator.Decimals < 0 {
			t.Errorf("%s reports %d decimal place(s)", indicator.Code, indicator.Decimals)
		}
	}
}

func TestEveryReadingBelongsToAReportingStation(t *testing.T) {
	st := loaded(t)
	for _, reading := range st.ListReadings(store.ReadingFilter{}) {
		station, err := st.Station(reading.StationID)
		if err != nil {
			t.Errorf("reading %s belongs to %s, which is not in the data set",
				reading.ID, reading.StationID)
			continue
		}
		if !station.Reporting() {
			t.Errorf("reading %s comes from %s, which is %s",
				reading.ID, station.ID, station.State)
		}
		found := false
		for _, code := range station.Indicators {
			if code == reading.Indicator {
				found = true
			}
		}
		if !found {
			t.Errorf("reading %s reports %s, which %s does not carry",
				reading.ID, reading.Indicator, station.ID)
		}
		if reading.Hour < 0 || reading.Hour > 23 {
			t.Errorf("reading %s sits at hour %d", reading.ID, reading.Hour)
		}
		if reading.Value < 0 {
			t.Errorf("reading %s carries %v", reading.ID, reading.Value)
		}
	}
}

func TestNoReadingFillsTheSameSlotTwice(t *testing.T) {
	st := loaded(t)
	seen := map[string]string{}
	for _, reading := range st.ListReadings(store.ReadingFilter{}) {
		if held, ok := seen[reading.Key()]; ok {
			t.Errorf("%s and %s both fill %s", held, reading.ID, reading.Slot())
			continue
		}
		seen[reading.Key()] = reading.ID
	}
}

func TestReadingIdentifiersComeOffTheStoreSequence(t *testing.T) {
	st := loaded(t)
	readings := st.ListReadings(store.ReadingFilter{})
	if len(readings) != 223 {
		t.Fatalf("the data set holds %d reading(s), want 223", len(readings))
	}
	// The sequence has moved along with the data set, so a reading recorded later
	// never reuses one of the seeded identifiers.
	next := st.NextReadingID()
	if next != "RD-000224" {
		t.Fatalf("the next identifier is %q, want RD-000224", next)
	}
	for _, reading := range readings {
		if reading.ID == next {
			t.Fatalf("the next identifier %q is already taken", next)
		}
	}
}

func TestTheDaysOfTheDataSet(t *testing.T) {
	st := loaded(t)
	if got := len(st.ListReadings(store.ReadingFilter{Date: seed.EcoDay})); got != 199 {
		t.Errorf("the ecology day holds %d reading(s), want 199", got)
	}
	if got := len(st.ListReadings(store.ReadingFilter{Date: seed.PreviousDay})); got != 24 {
		t.Errorf("the day before holds %d reading(s), want 24", got)
	}
}

func TestEveryTaskHangsOffAPermit(t *testing.T) {
	st := loaded(t)
	for _, task := range st.ListTasks(store.TaskFilter{}) {
		if _, err := st.Permit(task.PermitID); err != nil {
			t.Errorf("task %s hangs off %s, which is not in the data set", task.ID, task.PermitID)
		}
		if _, err := model.ParseDate(task.Date); err != nil {
			t.Errorf("task %s sits on %q", task.ID, task.Date)
		}
		if task.Open() && task.Findings != 0 {
			t.Errorf("task %s is still open but already wrote down %d finding(s)",
				task.ID, task.Findings)
		}
	}
}

func TestPermitsAreSelfConsistent(t *testing.T) {
	st := loaded(t)
	for _, permit := range st.ListPermits("") {
		if permit.QuotaTons <= 0 {
			t.Errorf("%s has a quota of %v", permit.ID, permit.QuotaTons)
		}
		if permit.UsedTons < 0 {
			t.Errorf("%s reported %v ton(s)", permit.ID, permit.UsedTons)
		}
		if permit.UsedTons > permit.QuotaTons {
			t.Errorf("%s reported %v of a quota of %v", permit.ID, permit.UsedTons, permit.QuotaTons)
		}
		if _, err := model.ParseDate(permit.ValidUntil); err != nil {
			t.Errorf("%s is good until %q", permit.ID, permit.ValidUntil)
		}
		if permit.Holder == "" {
			t.Errorf("%s has no holder", permit.ID)
		}
	}
}

func TestActivitiesAreSelfConsistent(t *testing.T) {
	st := loaded(t)
	for _, activity := range st.ListActivities("") {
		if activity.Title == "" {
			t.Errorf("%s has no title", activity.ID)
		}
		if activity.Date != seed.EcoDay {
			t.Errorf("%s runs on %q, want the ecology day", activity.ID, activity.Date)
		}
		if activity.SignedUp > activity.Capacity {
			t.Errorf("%s has %d on a list of %d", activity.ID, activity.SignedUp, activity.Capacity)
		}
		if activity.CheckedIn > activity.SignedUp {
			t.Errorf("%s had %d turn up out of %d", activity.ID, activity.CheckedIn, activity.SignedUp)
		}
		if activity.State == model.ActivitySettled {
			if activity.Volunteers <= 0 || activity.Trees <= 0 {
				t.Errorf("%s is settled but carries %+v", activity.ID, activity)
			}
			continue
		}
		if activity.Volunteers != 0 || activity.Trees != 0 {
			t.Errorf("%s is not settled but already carries %d volunteer(s) and %d tree(s)",
				activity.ID, activity.Volunteers, activity.Trees)
		}
	}
}

func TestTheSettledActivityMatchesItsLedgerLine(t *testing.T) {
	st := loaded(t)
	activity, err := st.Activity(seed.SettledActivityID)
	if err != nil {
		t.Fatalf("Activity returned %v", err)
	}
	if activity.State != model.ActivitySettled {
		t.Fatalf("%s is %q, want settled", activity.ID, activity.State)
	}
	lines := st.Ledger(seed.SettledActivityID)
	if len(lines) != 1 {
		t.Fatalf("%s holds %d ledger line(s), want 1", activity.ID, len(lines))
	}
	line := lines[0]
	if line.CheckedIn != activity.CheckedIn {
		t.Errorf("the ledger says %d turned up but the activity says %d",
			line.CheckedIn, activity.CheckedIn)
	}
	if line.Volunteers != activity.Volunteers || line.Trees != activity.Trees {
		t.Errorf("the ledger line %+v does not match the activity %+v", line, activity)
	}
	if line.Outcome != "settled" {
		t.Errorf("Outcome = %q", line.Outcome)
	}
}

func TestEveryNameFitsOnANoticeBoard(t *testing.T) {
	st := loaded(t)
	for _, station := range st.ListStations(store.StationFilter{}) {
		if err := notice.CheckName(station.Name); err != nil {
			t.Errorf("the name of %s cannot go on a notice board: %v", station.ID, err)
		}
		if got := notice.Width(station.Name); got < 5 || got > notice.MaxNameRunes {
			t.Errorf("the name of %s is %d character(s) long", station.ID, got)
		}
	}
}

func TestTheDailyAveragesOfTheDataSetAreTidy(t *testing.T) {
	st := loaded(t)
	service := monitor.New(st, seed.Table())
	cases := []struct {
		stationID string
		indicator string
		label     string
	}{
		{"ST-AIR01", "PM25", "67.0"},
		{"ST-AIR01", "O3", "151"},
		{"ST-AIR02", "PM25", "30.0"},
		{"ST-AIR03", "PM25", "85.0"},
		{"ST-WAT01", "CODMN", "3.20"},
		{"ST-WAT02", "CODMN", "5.30"},
		{"ST-WAT03", "CODMN", "7.00"},
		{"ST-SOL01", "PBSOIL", "55.5"},
		{"ST-SOL02", "PBSOIL", "130.0"},
	}
	for _, tc := range cases {
		average, err := service.Daily(tc.stationID, tc.indicator, seed.EcoDay)
		if err != nil {
			t.Errorf("Daily(%s, %s) returned %v", tc.stationID, tc.indicator, err)
			continue
		}
		indicator, err := st.Indicator(tc.indicator)
		if err != nil {
			t.Fatalf("Indicator returned %v", err)
		}
		if got := model.Round(average.Value, indicator.Decimals); got != tc.label {
			t.Errorf("the daily average of %s %s is %q, want %q",
				tc.stationID, tc.indicator, got, tc.label)
		}
	}
}

func TestTheDistrictsOfTheDataSet(t *testing.T) {
	st := loaded(t)
	known := map[string]struct{}{}
	for _, district := range seed.Districts() {
		known[district] = struct{}{}
	}
	if len(known) != 3 {
		t.Fatalf("the bureau covers %d district(s), want 3", len(known))
	}
	for _, station := range st.ListStations(store.StationFilter{}) {
		if _, ok := known[station.District]; !ok {
			t.Errorf("%s sits in %q, which the bureau does not cover", station.ID, station.District)
		}
	}
	for _, permit := range st.ListPermits("") {
		if _, ok := known[permit.District]; !ok {
			t.Errorf("%s sits in %q", permit.ID, permit.District)
		}
	}
	for _, activity := range st.ListActivities("") {
		if _, ok := known[activity.District]; !ok {
			t.Errorf("%s sits in %q", activity.ID, activity.District)
		}
	}
}

func TestEachMediumHasAtLeastOnePointOnTheBoard(t *testing.T) {
	st := loaded(t)
	for _, medium := range model.Media() {
		stations := st.ListStations(store.StationFilter{Medium: medium})
		if len(stations) == 0 {
			t.Errorf("no point watches %q", medium)
			continue
		}
		reporting := 0
		for _, station := range stations {
			if station.Reporting() {
				reporting++
			}
		}
		if reporting == 0 {
			t.Errorf("no point of %q reports", medium)
		}
	}
}

func TestNoticeWidthConstantOfTheDataSet(t *testing.T) {
	if seed.NoticeWidth != 8 {
		t.Fatalf("NoticeWidth = %d, want 8", seed.NoticeWidth)
	}
	// 八个字符的牌子放不下九到十一个字的空气站名称，所以截断这条路一定会被走到。
	shortened := 0
	for _, station := range seed.Stations() {
		if !notice.Fits(station.Name, seed.NoticeWidth) {
			shortened++
		}
	}
	if shortened == 0 {
		t.Fatal("no seeded name is wider than the notice board, so the cut is never exercised")
	}
}
