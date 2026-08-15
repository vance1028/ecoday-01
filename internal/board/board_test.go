package board_test

import (
	"errors"
	"math"
	"testing"

	"ecoday/internal/board"
	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/seed"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// newService builds a board service on the demo data set.
func newService(t *testing.T) (*board.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	table := seed.Table()
	return board.New(st, monitor.New(st, table), table), st
}

func near(got, want float64) bool {
	return math.Abs(got-want) < 1e-9
}

func TestLeadIndicator(t *testing.T) {
	cases := map[model.Medium]string{
		model.MediumAir:       "PM25",
		model.MediumWater:     "CODMN",
		model.MediumSoil:      "PBSOIL",
		model.Medium("noise"): "",
	}
	for medium, want := range cases {
		if got := board.LeadIndicator(medium); got != want {
			t.Errorf("LeadIndicator(%q) = %q, want %q", medium, got, want)
		}
	}
}

func TestBuildTheAirBoard(t *testing.T) {
	service, _ := newService(t)
	one, err := service.Build(model.MediumAir, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	if one.MediumLabel != "天蓝" || one.Indicator != "PM25" {
		t.Fatalf("board = %+v", one)
	}
	if one.Stations != 4 {
		t.Errorf("Stations = %d, want 4", one.Stations)
	}
	if one.CompliantStations != 2 {
		t.Errorf("CompliantStations = %d, want 2", one.CompliantStations)
	}
	if one.OverHours != 8 {
		t.Errorf("OverHours = %d, want 8", one.OverHours)
	}
	if got := one.Rate(); got != 50 {
		t.Errorf("Rate = %d, want 50", got)
	}
	if len(one.Rows) != 4 {
		t.Fatalf("the board holds %d row(s), want 4", len(one.Rows))
	}
}

func TestBuildTheWaterBoard(t *testing.T) {
	service, _ := newService(t)
	one, err := service.Build(model.MediumWater, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	if one.MediumLabel != "水清" || one.Indicator != "CODMN" {
		t.Fatalf("board = %+v", one)
	}
	if one.Stations != 3 || one.CompliantStations != 2 || one.OverHours != 26 {
		t.Fatalf("board = %+v", one)
	}
	if got := one.Rate(); got != 66 {
		t.Errorf("Rate = %d, want 66", got)
	}
}

func TestBuildTheSoilBoard(t *testing.T) {
	service, _ := newService(t)
	one, err := service.Build(model.MediumSoil, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	if one.MediumLabel != "地绿" || one.Indicator != "PBSOIL" {
		t.Fatalf("board = %+v", one)
	}
	// The retired point is on the books but not on the board.
	if one.Stations != 2 {
		t.Fatalf("Stations = %d, want 2: the retired point must stay off the board", one.Stations)
	}
	for _, row := range one.Rows {
		if row.StationID == "ST-SOL03" {
			t.Errorf("the retired point is on the board: %+v", row)
		}
	}
	if one.CompliantStations != 1 || one.OverHours != 3 {
		t.Fatalf("board = %+v", one)
	}
}

func TestBuildRowsCarryTheDailyAverage(t *testing.T) {
	service, _ := newService(t)
	one, err := service.Build(model.MediumAir, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}

	want := map[string]struct {
		hours     int
		average   float64
		grade     standard.Grade
		label     string
		compliant bool
		over      int
	}{
		"ST-AIR01": {24, 67, standard.GradeGood, "67.0 µg/m³", true, 3},
		"ST-AIR02": {24, 30, standard.GradeExcellent, "30.0 µg/m³", true, 0},
		"ST-AIR03": {24, 85, standard.GradeFair, "85.0 µg/m³", false, 5},
		"ST-AIR04": {0, 0, standard.Grade(""), "", false, 0},
	}
	for _, row := range one.Rows {
		expected, ok := want[row.StationID]
		if !ok {
			t.Errorf("the board holds an unexpected point %q", row.StationID)
			continue
		}
		if row.Hours != expected.hours {
			t.Errorf("%s: Hours = %d, want %d", row.StationID, row.Hours, expected.hours)
		}
		if !near(row.Average, expected.average) {
			t.Errorf("%s: Average = %v, want %v", row.StationID, row.Average, expected.average)
		}
		if row.Grade != expected.grade {
			t.Errorf("%s: Grade = %q, want %q", row.StationID, row.Grade, expected.grade)
		}
		if row.AverageLabel != expected.label {
			t.Errorf("%s: AverageLabel = %q, want %q", row.StationID, row.AverageLabel, expected.label)
		}
		if row.Compliant != expected.compliant {
			t.Errorf("%s: Compliant = %v, want %v", row.StationID, row.Compliant, expected.compliant)
		}
		if row.Over() != expected.over {
			t.Errorf("%s: Over = %d, want %d", row.StationID, row.Over(), expected.over)
		}
		delete(want, row.StationID)
	}
	for id := range want {
		t.Errorf("the board never mentioned %s", id)
	}
}

func TestBuildRowsCarryTheNameAndDistrict(t *testing.T) {
	service, st := newService(t)
	one, err := service.Build(model.MediumWater, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	for _, row := range one.Rows {
		station, err := st.Station(row.StationID)
		if err != nil {
			t.Fatalf("Station returned %v", err)
		}
		if row.Name != station.Name {
			t.Errorf("%s: Name = %q, want %q", row.StationID, row.Name, station.Name)
		}
		if row.District != station.District {
			t.Errorf("%s: District = %q, want %q", row.StationID, row.District, station.District)
		}
		if row.Medium != model.MediumWater {
			t.Errorf("%s: Medium = %q", row.StationID, row.Medium)
		}
	}
}

func TestBuildRowsAreSortedByPoint(t *testing.T) {
	service, _ := newService(t)
	for _, medium := range model.Media() {
		one, err := service.Build(medium, seed.EcoDay)
		if err != nil {
			t.Fatalf("Build returned %v", err)
		}
		for i := 1; i < len(one.Rows); i++ {
			if one.Rows[i-1].StationID >= one.Rows[i].StationID {
				t.Errorf("%s: the rows are not sorted: %s then %s",
					medium, one.Rows[i-1].StationID, one.Rows[i].StationID)
			}
		}
	}
}

func TestBuildRefusals(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Build(model.Medium("noise"), seed.EcoDay); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Build of an unknown medium returned %v", err)
	}
	if _, err := service.Build(model.Medium(""), seed.EcoDay); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Build of the empty medium returned %v", err)
	}
	if _, err := service.Build(model.MediumAir, "今天"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Build of a broken date returned %v", err)
	}
}

func TestBuildOfADayWithoutReadings(t *testing.T) {
	service, _ := newService(t)
	one, err := service.Build(model.MediumAir, "2026-08-13")
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	if one.Stations != 4 {
		t.Fatalf("Stations = %d, want 4: the points are still on the board", one.Stations)
	}
	if one.CompliantStations != 0 || one.OverHours != 0 {
		t.Fatalf("board = %+v", one)
	}
	for _, row := range one.Rows {
		if row.Hours != 0 || row.Over() != 0 {
			t.Errorf("%s: %+v", row.StationID, row)
		}
		if row.OverHours == nil {
			t.Errorf("%s: OverHours is nil, want an empty list", row.StationID)
		}
	}
}

func TestBuildOfThePreviousDay(t *testing.T) {
	service, _ := newService(t)
	one, err := service.Build(model.MediumAir, seed.PreviousDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	if one.CompliantStations != 1 || one.OverHours != 0 {
		t.Fatalf("board = %+v", one)
	}
	for _, row := range one.Rows {
		if row.StationID == "ST-AIR01" {
			if row.Hours != 24 || !near(row.Average, 45) || !row.Compliant {
				t.Fatalf("ST-AIR01 on the day before = %+v", row)
			}
			continue
		}
		if row.Hours != 0 {
			t.Errorf("%s reported %d hour(s) on the day before", row.StationID, row.Hours)
		}
	}
}

func TestAllBuildsThreeBoardsInOrder(t *testing.T) {
	service, _ := newService(t)
	boards, err := service.All(seed.EcoDay)
	if err != nil {
		t.Fatalf("All returned %v", err)
	}
	if len(boards) != 3 {
		t.Fatalf("All returned %d board(s), want 3", len(boards))
	}
	want := []model.Medium{model.MediumAir, model.MediumWater, model.MediumSoil}
	labels := []string{"天蓝", "水清", "地绿"}
	for i := range want {
		if boards[i].Medium != want[i] {
			t.Errorf("board %d is %q, want %q", i, boards[i].Medium, want[i])
		}
		if boards[i].MediumLabel != labels[i] {
			t.Errorf("board %d is labelled %q, want %q", i, boards[i].MediumLabel, labels[i])
		}
	}

	stations, compliant, over := 0, 0, 0
	for _, one := range boards {
		stations += one.Stations
		compliant += one.CompliantStations
		over += one.OverHours
	}
	if stations != 9 {
		t.Errorf("the three boards cover %d point(s), want 9", stations)
	}
	if compliant != 5 {
		t.Errorf("the three boards report %d compliant point(s), want 5", compliant)
	}
	if over != 37 {
		t.Errorf("the three boards report %d exceeding hour(s), want 37", over)
	}
}

func TestAllRefusesABrokenDate(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.All("nope"); !errors.Is(err, errs.BadRequest) {
		t.Fatalf("All returned %v, want BadRequest", err)
	}
}

func TestRateOfAnEmptyBoard(t *testing.T) {
	if got := (board.Board{}).Rate(); got != 0 {
		t.Fatalf("the rate of an empty board is %d", got)
	}
}

func TestDistricts(t *testing.T) {
	service, _ := newService(t)
	rows, err := service.Districts(seed.EcoDay)
	if err != nil {
		t.Fatalf("Districts returned %v", err)
	}
	// 按超标小时从多到少排：江南区三个点位全部不达标，城东区只有检修的那个点位
	// 没数据，湖西区三个点位全部达标。
	want := []board.District{
		{District: "江南区", Stations: 3, CompliantStations: 0, OverHours: 32},
		{District: "城东区", Stations: 3, CompliantStations: 2, OverHours: 3},
		{District: "湖西区", Stations: 3, CompliantStations: 3, OverHours: 2},
	}
	if len(rows) != len(want) {
		t.Fatalf("Districts returned %d row(s), want %d: %+v", len(rows), len(want), rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestDistrictsAccountForEveryPointOnTheBoards(t *testing.T) {
	service, _ := newService(t)
	rows, err := service.Districts(seed.EcoDay)
	if err != nil {
		t.Fatalf("Districts returned %v", err)
	}
	stations, over := 0, 0
	for _, row := range rows {
		stations += row.Stations
		over += row.OverHours
	}
	if stations != 9 {
		t.Errorf("the districts account for %d of the 9 points on the boards", stations)
	}
	if over != 37 {
		t.Errorf("the districts account for %d of the 37 exceeding hours", over)
	}
}

func TestDistrictsRefusesABrokenDate(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Districts("nope"); !errors.Is(err, errs.BadRequest) {
		t.Fatalf("Districts returned %v, want BadRequest", err)
	}
}
