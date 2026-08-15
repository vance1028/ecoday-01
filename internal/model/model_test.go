package model_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"ecoday/internal/model"
)

func TestMediaAndKnownMedium(t *testing.T) {
	media := model.Media()
	if len(media) != 3 {
		t.Fatalf("the network covers %d medium(s), want 3", len(media))
	}
	want := []model.Medium{model.MediumAir, model.MediumWater, model.MediumSoil}
	for i := range want {
		if media[i] != want[i] {
			t.Errorf("medium %d = %q, want %q", i, media[i], want[i])
		}
		if !model.KnownMedium(want[i]) {
			t.Errorf("KnownMedium(%q) = false", want[i])
		}
	}
	if model.KnownMedium(model.Medium("noise")) {
		t.Error("KnownMedium accepted a medium the network does not cover")
	}
	if model.KnownMedium(model.Medium("")) {
		t.Error("KnownMedium accepted the empty medium")
	}
}

func TestMediumLabel(t *testing.T) {
	cases := map[model.Medium]string{
		model.MediumAir:   "天蓝",
		model.MediumWater: "水清",
		model.MediumSoil:  "地绿",
		model.Medium("x"): "x",
	}
	for medium, want := range cases {
		if got := model.MediumLabel(medium); got != want {
			t.Errorf("MediumLabel(%q) = %q, want %q", medium, got, want)
		}
	}
}

func TestStationReporting(t *testing.T) {
	cases := map[model.StationState]bool{
		model.StationOnline:      true,
		model.StationMaintenance: false,
		model.StationRetired:     false,
	}
	for state, want := range cases {
		station := model.Station{ID: "ST-X", State: state}
		if got := station.Reporting(); got != want {
			t.Errorf("a %s station reports = %v, want %v", state, got, want)
		}
	}
}

func TestStationCloneDoesNotShareItsIndicators(t *testing.T) {
	station := model.Station{ID: "ST-AIR01", Indicators: []string{"PM25", "O3"}}
	copied := station.Clone()
	copied.Indicators[0] = "NO2"
	if station.Indicators[0] != "PM25" {
		t.Fatalf("the clone shares its indicator list: %v", station.Indicators)
	}

	empty := model.Station{ID: "ST-X"}
	if got := empty.Clone(); got.Indicators != nil {
		t.Fatalf("cloning a point without indicators produced %v", got.Indicators)
	}
}

func TestReadingSlotAndKey(t *testing.T) {
	reading := model.Reading{
		StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-15", Hour: 8, Value: 120,
	}
	if got := reading.Slot(); got != "2026-08-15 08:00" {
		t.Errorf("Slot = %q", got)
	}
	if got := reading.Key(); got != "ST-AIR01|PM25|2026-08-15|08" {
		t.Errorf("Key = %q", got)
	}

	// The key identifies the slot, not the reading, so two readings of the same
	// slot collide however different their values are.
	other := reading
	other.ID = "RD-000999"
	other.Value = 7
	if other.Key() != reading.Key() {
		t.Error("two readings of the same slot have different keys")
	}

	// Changing any part of the slot changes the key.
	for _, mutate := range []func(*model.Reading){
		func(r *model.Reading) { r.StationID = "ST-AIR02" },
		func(r *model.Reading) { r.Indicator = "O3" },
		func(r *model.Reading) { r.Date = "2026-08-14" },
		func(r *model.Reading) { r.Hour = 9 },
	} {
		changed := reading
		mutate(&changed)
		if changed.Key() == reading.Key() {
			t.Errorf("the key did not change: %q", changed.Key())
		}
	}
}

func TestPermitRemainingTons(t *testing.T) {
	cases := []struct {
		quota float64
		used  float64
		want  float64
	}{
		{120, 96, 24},
		{200, 50, 150},
		{60, 60, 0},
		{60, 72, 0},
		{0, 0, 0},
	}
	for _, tc := range cases {
		permit := model.Permit{QuotaTons: tc.quota, UsedTons: tc.used}
		if got := permit.RemainingTons(); got != tc.want {
			t.Errorf("quota %.0f used %.0f: RemainingTons = %.0f, want %.0f",
				tc.quota, tc.used, got, tc.want)
		}
	}
}

func TestPermitClone(t *testing.T) {
	permit := &model.Permit{ID: "PM-2026-001", UsedTons: 96}
	copied := permit.Clone()
	copied.UsedTons = 1
	if permit.UsedTons != 96 {
		t.Fatal("the clone shares its state with the original")
	}
	var nilPermit *model.Permit
	if nilPermit.Clone() != nil {
		t.Error("cloning nothing produced something")
	}
}

func TestTaskOpenAndClone(t *testing.T) {
	cases := map[model.TaskState]bool{
		model.TaskOpen:  true,
		model.TaskDone:  false,
		model.TaskDrop:  false,
		model.TaskStale: false,
	}
	for state, want := range cases {
		task := model.Task{ID: "TK-0001", State: state}
		if got := task.Open(); got != want {
			t.Errorf("a %s task is open = %v, want %v", state, got, want)
		}
	}

	task := &model.Task{ID: "TK-0001", Findings: 2}
	copied := task.Clone()
	copied.Findings = 9
	if task.Findings != 2 {
		t.Error("the clone shares its state with the original")
	}
	var nilTask *model.Task
	if nilTask.Clone() != nil {
		t.Error("cloning nothing produced something")
	}
}

func TestActivityFree(t *testing.T) {
	cases := []struct {
		capacity int
		signedUp int
		want     int
	}{
		{300, 240, 60},
		{120, 120, 0},
		{80, 60, 20},
		{60, 0, 60},
		{60, 72, 0},
	}
	for _, tc := range cases {
		activity := model.Activity{Capacity: tc.capacity, SignedUp: tc.signedUp}
		if got := activity.Free(); got != tc.want {
			t.Errorf("capacity %d signed up %d: Free = %d, want %d",
				tc.capacity, tc.signedUp, got, tc.want)
		}
	}
}

func TestActivityClone(t *testing.T) {
	activity := &model.Activity{ID: "AC-2026-01", CheckedIn: 216}
	copied := activity.Clone()
	copied.CheckedIn = 0
	if activity.CheckedIn != 216 {
		t.Error("the clone shares its state with the original")
	}
	var nilActivity *model.Activity
	if nilActivity.Clone() != nil {
		t.Error("cloning nothing produced something")
	}
}

func TestParseAndFormatDate(t *testing.T) {
	parsed, err := model.ParseDate("2026-08-15")
	if err != nil {
		t.Fatalf("ParseDate returned %v", err)
	}
	if got := model.FormatDate(parsed); got != "2026-08-15" {
		t.Fatalf("the date does not survive the round trip: %q", got)
	}
	for _, bad := range []string{"", "2026-8-15", "15/08/2026", "今天", "2026-08-15T00:00:00Z"} {
		if _, err := model.ParseDate(bad); err == nil {
			t.Errorf("ParseDate(%q) reported success", bad)
		}
	}
}

func TestRound(t *testing.T) {
	cases := []struct {
		value    float64
		decimals int
		want     string
	}{
		{67, 1, "67.0"},
		{85, 1, "85.0"},
		{3.2, 2, "3.20"},
		{5.3, 2, "5.30"},
		{151, 0, "151"},
		{0.2, 3, "0.200"},
		{130, 1, "130.0"},
		{78.4, 1, "78.4"},
		{7, -1, "7"},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%v-%d", tc.value, tc.decimals), func(t *testing.T) {
			if got := model.Round(tc.value, tc.decimals); got != tc.want {
				t.Fatalf("Round(%v, %d) = %q, want %q", tc.value, tc.decimals, got, tc.want)
			}
		})
	}
}

func TestSortReadings(t *testing.T) {
	readings := []model.Reading{
		{StationID: "ST-AIR02", Indicator: "PM25", Date: "2026-08-15", Hour: 8},
		{StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-15", Hour: 8},
		{StationID: "ST-AIR01", Indicator: "O3", Date: "2026-08-15", Hour: 8},
		{StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-15", Hour: 7},
		{StationID: "ST-AIR01", Indicator: "PM25", Date: "2026-08-14", Hour: 23},
	}
	model.SortReadings(readings)
	want := []string{
		"ST-AIR01|PM25|2026-08-14|23",
		"ST-AIR01|PM25|2026-08-15|07",
		"ST-AIR01|O3|2026-08-15|08",
		"ST-AIR01|PM25|2026-08-15|08",
		"ST-AIR02|PM25|2026-08-15|08",
	}
	for i, key := range want {
		if readings[i].Key() != key {
			t.Errorf("reading %d = %q, want %q", i, readings[i].Key(), key)
		}
	}
}

func TestReadingSerialisesAsAnObject(t *testing.T) {
	reading := model.Reading{
		ID: "RD-000001", StationID: "ST-AIR01", Indicator: "PM25",
		Date: "2026-08-15", Hour: 8, Value: 120,
	}
	data, err := json.Marshal(reading)
	if err != nil {
		t.Fatalf("Marshal returned %v", err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("the reading is not a JSON object but %s: %v", string(data), err)
	}
	for _, key := range []string{"id", "station_id", "indicator", "date", "hour", "value"} {
		if _, ok := object[key]; !ok {
			t.Errorf("the reading has no %q field", key)
		}
	}
}

func TestNightAndActivityStatesAreDistinct(t *testing.T) {
	states := []string{
		string(model.StationOnline), string(model.StationMaintenance), string(model.StationRetired),
		string(model.PermitActive), string(model.PermitSuspended), string(model.PermitRevoked),
		string(model.TaskOpen), string(model.TaskDone), string(model.TaskDrop), string(model.TaskStale),
		string(model.ActivityPlanned), string(model.ActivitySettled), string(model.ActivityCanceled),
	}
	seen := map[string]int{}
	for _, state := range states {
		seen[state]++
	}
	// "open" and "active" belong to different families and must not be confused,
	// so no state string may be reused across families.
	for state, count := range seen {
		if count > 1 {
			t.Errorf("state %q is used by %d families", state, count)
		}
	}
}
