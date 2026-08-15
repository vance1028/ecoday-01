package board_test

import (
	"fmt"
	"testing"

	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/seed"
	"ecoday/internal/store"
)

// The tests in this file pin the exceeding hours each board row carries.
//
// 一行是一个点位，行里那串超标小时必须是这个点位自己的。榜上有好几行，它们各自
// 的小时清单不能互相覆盖：某一行写了哪几个小时，就得能在这个点位的超标清单里
// 一个个对上。数量对不代表内容对，所以这里逐个小时核对。

// wantOverHours is the exceeding hours each seeded point spent on the ecology day,
// counting only the indicator its board leads with.
var wantOverHours = map[string][]int{
	"ST-AIR01": {8, 9, 20},
	"ST-AIR02": {},
	"ST-AIR03": {10, 11, 12, 13, 14},
	"ST-AIR04": {},
	"ST-WAT01": {6},
	"ST-WAT02": {14},
	"ST-WAT03": {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23},
	"ST-SOL01": {},
	"ST-SOL02": {9, 11, 15},
}

func TestBoardRowsCarryTheirOwnHours(t *testing.T) {
	service, _ := newService(t)
	boards, err := service.All(seed.EcoDay)
	if err != nil {
		t.Fatalf("All returned %v", err)
	}

	seen := map[string]struct{}{}
	for _, one := range boards {
		for _, row := range one.Rows {
			want, ok := wantOverHours[row.StationID]
			if !ok {
				t.Errorf("the boards hold an unexpected point %q", row.StationID)
				continue
			}
			seen[row.StationID] = struct{}{}
			if len(row.OverHours) != len(want) {
				t.Errorf("%s carries %d hour(s) %v, want %d %v",
					row.StationID, len(row.OverHours), row.OverHours, len(want), want)
				continue
			}
			for i := range want {
				if row.OverHours[i] != want[i] {
					t.Errorf("%s: hour %d of the list is %02d:00, want %02d:00 (whole list %v, want %v)",
						row.StationID, i, row.OverHours[i], want[i], row.OverHours, want)
				}
			}
		}
	}
	for id := range wantOverHours {
		if _, ok := seen[id]; !ok {
			t.Errorf("the boards never mentioned %s", id)
		}
	}
}

func TestBoardRowsHoursAgreeWithTheExceedanceList(t *testing.T) {
	service, st := newService(t)
	table := seed.Table()
	mon := monitor.New(st, table)

	boards, err := service.All(seed.EcoDay)
	if err != nil {
		t.Fatalf("All returned %v", err)
	}
	for _, one := range boards {
		for _, row := range one.Rows {
			listed := make([]int, 0, 24)
			for _, item := range mon.Exceedances(store.ReadingFilter{
				StationID: row.StationID, Indicator: one.Indicator, Date: seed.EcoDay,
			}) {
				listed = append(listed, item.Hour)
			}
			if len(row.OverHours) != len(listed) {
				t.Errorf("%s: the row carries %v but the exceedance list holds %v",
					row.StationID, row.OverHours, listed)
				continue
			}
			for i := range listed {
				if row.OverHours[i] != listed[i] {
					t.Errorf("%s: the row carries %v but the exceedance list holds %v",
						row.StationID, row.OverHours, listed)
					break
				}
			}
		}
	}
}

func TestBoardRowsHoursAreSortedAndInsideTheDay(t *testing.T) {
	service, _ := newService(t)
	boards, err := service.All(seed.EcoDay)
	if err != nil {
		t.Fatalf("All returned %v", err)
	}
	for _, one := range boards {
		for _, row := range one.Rows {
			for i, hour := range row.OverHours {
				if hour < 0 || hour > 23 {
					t.Errorf("%s carries the hour %d, which is outside the day", row.StationID, hour)
				}
				if i > 0 && row.OverHours[i-1] >= hour {
					t.Errorf("%s carries %v, which is not in ascending order",
						row.StationID, row.OverHours)
					break
				}
			}
		}
	}
}

func TestBoardRowsHoursDoNotShareOneList(t *testing.T) {
	service, _ := newService(t)
	one, err := service.Build(model.MediumWater, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	if len(one.Rows) < 2 {
		t.Fatalf("the water board holds %d row(s), want at least 2", len(one.Rows))
	}

	// Writing into one row's list must not be visible in another row's list.
	before := make([][]int, len(one.Rows))
	for i, row := range one.Rows {
		before[i] = make([]int, len(row.OverHours))
		copy(before[i], row.OverHours)
	}
	for i := range one.Rows {
		for j := range one.Rows[i].OverHours {
			one.Rows[i].OverHours[j] = -1
		}
		for k := range one.Rows {
			if k == i {
				continue
			}
			for j, hour := range one.Rows[k].OverHours {
				if hour == -1 && before[k][j] != -1 {
					t.Fatalf("writing into the list of %s changed the list of %s: %v",
						one.Rows[i].StationID, one.Rows[k].StationID, one.Rows[k].OverHours)
				}
			}
		}
		// Put it back so the next round starts clean.
		copy(one.Rows[i].OverHours, before[i])
	}
}

func TestBoardRowsHoursSurviveTheRestOfTheBoard(t *testing.T) {
	service, _ := newService(t)
	// Reading the first row before and after the board was fully built has to
	// give the same answer: a later point must not rewrite an earlier row.
	one, err := service.Build(model.MediumAir, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	first := one.Rows[0]
	if first.StationID != "ST-AIR01" {
		t.Fatalf("the first row is %s, want ST-AIR01", first.StationID)
	}
	want := wantOverHours["ST-AIR01"]
	if len(first.OverHours) != len(want) {
		t.Fatalf("the first row carries %v, want %v", first.OverHours, want)
	}
	for i := range want {
		if first.OverHours[i] != want[i] {
			t.Fatalf("the first row carries %v, want %v: the hours of a later point "+
				"seem to have overwritten it", first.OverHours, want)
		}
	}
}

func TestBoardRowsCountAgreesWithTheHours(t *testing.T) {
	service, _ := newService(t)
	boards, err := service.All(seed.EcoDay)
	if err != nil {
		t.Fatalf("All returned %v", err)
	}
	for _, one := range boards {
		total := 0
		for _, row := range one.Rows {
			if row.Over() != len(row.OverHours) {
				t.Errorf("%s: Over = %d but the list holds %d hour(s)",
					row.StationID, row.Over(), len(row.OverHours))
			}
			total += len(row.OverHours)
		}
		if one.OverHours != total {
			t.Errorf("%s: the board counts %d exceeding hour(s) but its rows hold %d",
				one.Medium, one.OverHours, total)
		}
	}
}

func TestBoardRowsAreStableAcrossBuilds(t *testing.T) {
	service, _ := newService(t)
	for round := 0; round < 3; round++ {
		one, err := service.Build(model.MediumWater, seed.EcoDay)
		if err != nil {
			t.Fatalf("round %d: Build returned %v", round, err)
		}
		for _, row := range one.Rows {
			want := wantOverHours[row.StationID]
			if len(row.OverHours) != len(want) {
				t.Fatalf("round %d: %s carries %v, want %v",
					round, row.StationID, row.OverHours, want)
			}
			for i := range want {
				if row.OverHours[i] != want[i] {
					t.Fatalf("round %d: %s carries %v, want %v",
						round, row.StationID, row.OverHours, want)
				}
			}
		}
	}
}

func TestBoardRowsFollowANewReading(t *testing.T) {
	service, st := newService(t)
	mon := monitor.New(st, seed.Table())

	// ST-AIR02 met the standard all day; one bad hour has to show up on its row
	// and nowhere else.
	if _, err := mon.Accept(monitor.Submission{
		StationID: "ST-AIR02", Indicator: "PM25", Date: seed.EcoDay, Hour: 8, Value: 90,
	}); err == nil {
		t.Fatal("the 08:00 slot of ST-AIR02 was already filled, so Accept should have refused")
	}

	// Drop the good hour first, then report a bad one for the same slot.
	readings := st.ListReadings(store.ReadingFilter{
		StationID: "ST-AIR02", Indicator: "PM25", Date: seed.EcoDay,
	})
	var target string
	for _, reading := range readings {
		if reading.Hour == 8 {
			target = reading.ID
		}
	}
	if target == "" {
		t.Fatal("ST-AIR02 reported no 08:00 hour")
	}
	if err := mon.Drop(target); err != nil {
		t.Fatalf("Drop returned %v", err)
	}
	if _, err := mon.Accept(monitor.Submission{
		StationID: "ST-AIR02", Indicator: "PM25", Date: seed.EcoDay, Hour: 8, Value: 90,
	}); err != nil {
		t.Fatalf("Accept returned %v", err)
	}

	one, err := service.Build(model.MediumAir, seed.EcoDay)
	if err != nil {
		t.Fatalf("Build returned %v", err)
	}
	byID := map[string][]int{}
	for _, row := range one.Rows {
		byID[row.StationID] = row.OverHours
	}
	if got := byID["ST-AIR02"]; len(got) != 1 || got[0] != 8 {
		t.Fatalf("ST-AIR02 carries %v, want [8]", got)
	}
	if got := byID["ST-AIR01"]; fmt.Sprint(got) != fmt.Sprint(wantOverHours["ST-AIR01"]) {
		t.Fatalf("ST-AIR01 carries %v, want %v", got, wantOverHours["ST-AIR01"])
	}
	if got := byID["ST-AIR03"]; fmt.Sprint(got) != fmt.Sprint(wantOverHours["ST-AIR03"]) {
		t.Fatalf("ST-AIR03 carries %v, want %v", got, wantOverHours["ST-AIR03"])
	}
}

func TestBoardRowsOfADayWithoutReadingsCarryEmptyLists(t *testing.T) {
	service, _ := newService(t)
	boards, err := service.All("2026-08-13")
	if err != nil {
		t.Fatalf("All returned %v", err)
	}
	for _, one := range boards {
		for _, row := range one.Rows {
			if len(row.OverHours) != 0 {
				t.Errorf("%s carries %v on a day it reported nothing", row.StationID, row.OverHours)
			}
		}
	}
}
