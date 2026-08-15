package campaign_test

import (
	"errors"
	"testing"

	"ecoday/internal/campaign"
	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/seed"
	"ecoday/internal/store"
)

// newService builds a campaign service on the demo data set.
func newService(t *testing.T) (*campaign.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return campaign.New(st), st
}

func TestConstants(t *testing.T) {
	if campaign.VolunteerRatio != 12 {
		t.Errorf("VolunteerRatio = %d, want 12", campaign.VolunteerRatio)
	}
	if campaign.TreesPerVolunteer != 3 {
		t.Errorf("TreesPerVolunteer = %d, want 3", campaign.TreesPerVolunteer)
	}
}

func TestActivitiesOfTheEcologyDay(t *testing.T) {
	service, _ := newService(t)
	activities := service.Activities(seed.EcoDay)
	if len(activities) != 5 {
		t.Fatalf("the ecology day holds %d activity(s), want 5", len(activities))
	}
	for i := 1; i < len(activities); i++ {
		if activities[i-1].ID >= activities[i].ID {
			t.Fatalf("the activities are not sorted: %s then %s",
				activities[i-1].ID, activities[i].ID)
		}
	}
	if got := len(service.Activities("2026-09-01")); got != 0 {
		t.Errorf("another day holds %d activity(s)", got)
	}
}

func TestSignUp(t *testing.T) {
	service, _ := newService(t)
	activity, err := service.SignUp("AC-2026-01", 30)
	if err != nil {
		t.Fatalf("SignUp returned %v", err)
	}
	if activity.SignedUp != 270 {
		t.Errorf("SignedUp = %d, want 270", activity.SignedUp)
	}
	if activity.Free() != 30 {
		t.Errorf("Free = %d, want 30", activity.Free())
	}

	// The last thirty places fill the activity right up.
	full, err := service.SignUp("AC-2026-01", 30)
	if err != nil {
		t.Fatalf("SignUp returned %v", err)
	}
	if full.Free() != 0 {
		t.Errorf("Free = %d, want 0", full.Free())
	}
}

func TestSignUpRefusals(t *testing.T) {
	cases := []struct {
		name       string
		activityID string
		people     int
		want       *errs.Coded
	}{
		{"zero people", "AC-2026-01", 0, errs.BadRequest},
		{"negative people", "AC-2026-01", -1, errs.BadRequest},
		{"unknown activity", "AC-NOPE", 1, errs.ActivityNotFound},
		{"canceled activity", "AC-2026-05", 1, errs.ActivityClosed},
		{"settled activity", "AC-2026-04", 1, errs.ActivityClosed},
		{"full activity", "AC-2026-02", 1, errs.ActivityFull},
		{"more than the free places", "AC-2026-01", 61, errs.ActivityFull},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newService(t)
			_, err := service.SignUp(tc.activityID, tc.people)
			if !errors.Is(err, tc.want) {
				t.Fatalf("SignUp returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCheckIn(t *testing.T) {
	service, _ := newService(t)
	activity, err := service.CheckIn("AC-2026-03", 12)
	if err != nil {
		t.Fatalf("CheckIn returned %v", err)
	}
	if activity.CheckedIn != 60 {
		t.Errorf("CheckedIn = %d, want 60", activity.CheckedIn)
	}
}

func TestCheckInRefusals(t *testing.T) {
	cases := []struct {
		name       string
		activityID string
		people     int
		want       *errs.Coded
	}{
		{"zero people", "AC-2026-01", 0, errs.BadRequest},
		{"unknown activity", "AC-NOPE", 1, errs.ActivityNotFound},
		{"canceled activity", "AC-2026-05", 1, errs.ActivityClosed},
		{"settled activity", "AC-2026-04", 1, errs.ActivityClosed},
		{"more than the list", "AC-2026-01", 25, errs.BadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newService(t)
			_, err := service.CheckIn(tc.activityID, tc.people)
			if !errors.Is(err, tc.want) {
				t.Fatalf("CheckIn returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCheckInCannotPassTheList(t *testing.T) {
	service, _ := newService(t)
	// AC-2026-02 has 120 on the list and 96 already checked in, so 24 more are
	// fine and 25 are one too many.
	if _, err := service.CheckIn("AC-2026-02", 24); err != nil {
		t.Fatalf("CheckIn of the last 24 returned %v", err)
	}
	if _, err := service.CheckIn("AC-2026-02", 1); !errors.Is(err, errs.BadRequest) {
		t.Fatalf("CheckIn past the list returned %v", err)
	}
}

func TestCancel(t *testing.T) {
	service, st := newService(t)
	activity, err := service.Cancel("AC-2026-03")
	if err != nil {
		t.Fatalf("Cancel returned %v", err)
	}
	if activity.State != model.ActivityCanceled {
		t.Fatalf("State = %q", activity.State)
	}
	stored, err := st.Activity("AC-2026-03")
	if err != nil {
		t.Fatalf("Activity returned %v", err)
	}
	if stored.State != model.ActivityCanceled {
		t.Fatalf("the cancellation was not stored: %+v", stored)
	}

	if _, err := service.Cancel("AC-NOPE"); !errors.Is(err, errs.ActivityNotFound) {
		t.Errorf("Cancel of an unknown activity returned %v", err)
	}
	if _, err := service.Cancel("AC-2026-04"); !errors.Is(err, errs.ActivityClosed) {
		t.Errorf("Cancel of a settled activity returned %v", err)
	}
}

func TestSettle(t *testing.T) {
	cases := []struct {
		activityID string
		checkedIn  int
		volunteers int
		trees      int
		turnout    int
	}{
		{"AC-2026-01", 216, 18, 54, 90},
		{"AC-2026-02", 96, 8, 24, 80},
		{"AC-2026-03", 48, 4, 12, 80},
	}
	for _, tc := range cases {
		t.Run(tc.activityID, func(t *testing.T) {
			service, st := newService(t)
			settlement, err := service.Settle(tc.activityID)
			if err != nil {
				t.Fatalf("Settle returned %v", err)
			}
			if settlement.CheckedIn != tc.checkedIn {
				t.Errorf("CheckedIn = %d, want %d", settlement.CheckedIn, tc.checkedIn)
			}
			if settlement.Volunteers != tc.volunteers {
				t.Errorf("Volunteers = %d, want %d", settlement.Volunteers, tc.volunteers)
			}
			if settlement.Trees != tc.trees {
				t.Errorf("Trees = %d, want %d", settlement.Trees, tc.trees)
			}
			if settlement.Turnout != tc.turnout {
				t.Errorf("Turnout = %d, want %d", settlement.Turnout, tc.turnout)
			}
			if settlement.Title == "" || settlement.Date != seed.EcoDay {
				t.Errorf("settlement = %+v", settlement)
			}

			stored, err := st.Activity(tc.activityID)
			if err != nil {
				t.Fatalf("Activity returned %v", err)
			}
			if stored.State != model.ActivitySettled {
				t.Errorf("State = %q, want settled", stored.State)
			}
			if stored.Volunteers != tc.volunteers || stored.Trees != tc.trees {
				t.Errorf("stored = %+v", stored)
			}
		})
	}
}

func TestSettleGivesEveryActivityAtLeastOneVolunteer(t *testing.T) {
	service, st := newService(t)
	// Eleven people are fewer than one volunteer's worth, but somebody still ran
	// the activity.
	activity := &model.Activity{
		ID: "AC-2026-06", Title: "校园环保市集", Date: seed.EcoDay, District: "城东区",
		State: model.ActivityPlanned, Capacity: 20, SignedUp: 20, CheckedIn: 11,
	}
	if err := st.PutActivity(activity); err != nil {
		t.Fatalf("PutActivity returned %v", err)
	}
	settlement, err := service.Settle("AC-2026-06")
	if err != nil {
		t.Fatalf("Settle returned %v", err)
	}
	if settlement.Volunteers != 1 {
		t.Errorf("Volunteers = %d, want 1", settlement.Volunteers)
	}
	if settlement.Trees != 3 {
		t.Errorf("Trees = %d, want 3", settlement.Trees)
	}
}

func TestSettleRefusals(t *testing.T) {
	cases := []struct {
		name       string
		activityID string
		want       *errs.Coded
	}{
		{"unknown activity", "AC-NOPE", errs.ActivityNotFound},
		{"canceled activity", "AC-2026-05", errs.ActivityClosed},
		{"already settled", "AC-2026-04", errs.ActivityClosed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newService(t)
			_, err := service.Settle(tc.activityID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Settle returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSettleRefusesAnActivityNobodyTurnedUpTo(t *testing.T) {
	service, st := newService(t)
	activity := &model.Activity{
		ID: "AC-2026-07", Title: "雨天取消的骑行", Date: seed.EcoDay,
		State: model.ActivityPlanned, Capacity: 40, SignedUp: 30,
	}
	if err := st.PutActivity(activity); err != nil {
		t.Fatalf("PutActivity returned %v", err)
	}
	if _, err := service.Settle("AC-2026-07"); !errors.Is(err, errs.BadRequest) {
		t.Fatalf("Settle returned %v, want BadRequest", err)
	}
}

func TestSettleTwiceIsRefused(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Settle("AC-2026-01"); err != nil {
		t.Fatalf("the first Settle returned %v", err)
	}
	if _, err := service.Settle("AC-2026-01"); !errors.Is(err, errs.ActivityClosed) {
		t.Fatalf("the second Settle returned %v", err)
	}
}

func TestSettleDay(t *testing.T) {
	service, _ := newService(t)
	settlements, err := service.SettleDay(seed.EcoDay)
	if err != nil {
		t.Fatalf("SettleDay returned %v", err)
	}
	if len(settlements) != 3 {
		t.Fatalf("SettleDay settled %d activity(s), want 3: %+v", len(settlements), settlements)
	}
	want := map[string]int{"AC-2026-01": 54, "AC-2026-02": 24, "AC-2026-03": 12}
	for _, settlement := range settlements {
		expected, ok := want[settlement.ActivityID]
		if !ok {
			t.Errorf("SettleDay settled an unexpected activity %q", settlement.ActivityID)
			continue
		}
		if settlement.Trees != expected {
			t.Errorf("%s planted %d tree(s), want %d",
				settlement.ActivityID, settlement.Trees, expected)
		}
	}
}

func TestSettleDaySkipsWhatCannotBeSettled(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.SettleDay(seed.EcoDay); err != nil {
		t.Fatalf("SettleDay returned %v", err)
	}
	// The canceled and the already settled activity are left alone.
	activities := service.Activities(seed.EcoDay)
	states := map[string]model.ActivityState{}
	for _, activity := range activities {
		states[activity.ID] = activity.State
	}
	if states["AC-2026-05"] != model.ActivityCanceled {
		t.Errorf("AC-2026-05 is %q, want it left canceled", states["AC-2026-05"])
	}
	if states["AC-2026-04"] != model.ActivitySettled {
		t.Errorf("AC-2026-04 is %q", states["AC-2026-04"])
	}
}

func TestSettleDayOfADayWithoutActivities(t *testing.T) {
	service, _ := newService(t)
	settlements, err := service.SettleDay("2026-09-01")
	if err != nil {
		t.Fatalf("SettleDay returned %v", err)
	}
	if len(settlements) != 0 {
		t.Fatalf("SettleDay settled %d activity(s)", len(settlements))
	}
}

func TestSum(t *testing.T) {
	service, _ := newService(t)
	totals := service.Sum(seed.EcoDay)
	want := campaign.Totals{
		Date: seed.EcoDay, Activities: 4, Settled: 1,
		SignedUp: 570, CheckedIn: 492, Volunteers: 11, Trees: 33, Turnout: 86,
	}
	if totals != want {
		t.Fatalf("Sum = %+v, want %+v", totals, want)
	}
}

func TestSumAfterTheWholeDayIsSettled(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.SettleDay(seed.EcoDay); err != nil {
		t.Fatalf("SettleDay returned %v", err)
	}
	totals := service.Sum(seed.EcoDay)
	if totals.Settled != 4 {
		t.Errorf("Settled = %d, want 4", totals.Settled)
	}
	// 11 seeded volunteers plus 18 + 8 + 4 from the three settlements.
	if totals.Volunteers != 41 {
		t.Errorf("Volunteers = %d, want 41", totals.Volunteers)
	}
	// 33 seeded trees plus 54 + 24 + 12.
	if totals.Trees != 123 {
		t.Errorf("Trees = %d, want 123", totals.Trees)
	}
	if totals.CheckedIn != 492 {
		t.Errorf("CheckedIn = %d, want 492", totals.CheckedIn)
	}
}

func TestSumOfADayWithoutActivities(t *testing.T) {
	service, _ := newService(t)
	totals := service.Sum("2026-09-01")
	if totals.Activities != 0 || totals.Turnout != 0 {
		t.Fatalf("Sum = %+v", totals)
	}
}

func TestBoards(t *testing.T) {
	service, _ := newService(t)
	boards := service.Boards(seed.EcoDay)
	if len(boards) != 5 {
		t.Fatalf("the board holds %d row(s), want 5", len(boards))
	}
	want := map[string]struct {
		state     model.ActivityState
		signedUp  int
		checkedIn int
		free      int
		turnout   int
	}{
		"AC-2026-01": {model.ActivityPlanned, 240, 216, 60, 90},
		"AC-2026-02": {model.ActivityPlanned, 120, 96, 0, 80},
		"AC-2026-03": {model.ActivityPlanned, 60, 48, 20, 80},
		"AC-2026-04": {model.ActivitySettled, 150, 132, 0, 88},
		"AC-2026-05": {model.ActivityCanceled, 0, 0, 60, 0},
	}
	for _, row := range boards {
		expected, ok := want[row.ActivityID]
		if !ok {
			t.Errorf("the board holds an unexpected activity %q", row.ActivityID)
			continue
		}
		if row.State != expected.state {
			t.Errorf("%s: State = %q, want %q", row.ActivityID, row.State, expected.state)
		}
		if row.SignedUp != expected.signedUp || row.CheckedIn != expected.checkedIn {
			t.Errorf("%s: row = %+v", row.ActivityID, row)
		}
		if row.Free != expected.free || row.Turnout != expected.turnout {
			t.Errorf("%s: row = %+v", row.ActivityID, row)
		}
		if row.Title == "" {
			t.Errorf("%s has no title", row.ActivityID)
		}
	}
}
