package campaign_test

import (
	"testing"

	"ecoday/internal/campaign"
	"ecoday/internal/model"
	"ecoday/internal/seed"
)

// The tests in this file pin what the activity ledger records.
//
// 台账是留痕用的，一场活动结算之后必然多一行，行里写的是这场活动最后落定的数字：
// 标题、日期、实际签到人数、志愿者人数、植树棵数，以及这次结算到底成没成。这些
// 数字是在结算过程中算出来的，所以那一行必须在结算完成之后才组装，不能在结算刚
// 开始的时候就把当时的空值定下来。

func TestLedgerNumbersStartFromTheSeededLine(t *testing.T) {
	service, _ := newService(t)
	lines := service.Ledger("")
	if len(lines) != 1 {
		t.Fatalf("the ledger starts with %d line(s), want 1", len(lines))
	}
	seeded := lines[0]
	want := model.LedgerEntry{
		ActivityID: seed.SettledActivityID, Title: "绿色低碳骑行", Date: seed.EcoDay,
		CheckedIn: 132, Volunteers: 11, Trees: 33, Outcome: "settled",
	}
	if seeded != want {
		t.Fatalf("the seeded line = %+v, want %+v", seeded, want)
	}
}

func TestLedgerNumbersRecordTheSettledActivity(t *testing.T) {
	cases := []struct {
		activityID string
		title      string
		checkedIn  int
		volunteers int
		trees      int
	}{
		{"AC-2026-01", "全国生态日主题科普展", 216, 18, 54},
		{"AC-2026-02", "河湖净滩志愿行动", 96, 8, 24},
		{"AC-2026-03", "社区义务植树", 48, 4, 12},
	}
	for _, tc := range cases {
		t.Run(tc.activityID, func(t *testing.T) {
			service, _ := newService(t)
			settlement, err := service.Settle(tc.activityID)
			if err != nil {
				t.Fatalf("Settle returned %v", err)
			}

			lines := service.Ledger(tc.activityID)
			if len(lines) != 1 {
				t.Fatalf("the activity has %d ledger line(s), want 1", len(lines))
			}
			line := lines[0]
			want := model.LedgerEntry{
				ActivityID: tc.activityID, Title: tc.title, Date: seed.EcoDay,
				CheckedIn: tc.checkedIn, Volunteers: tc.volunteers, Trees: tc.trees,
				Outcome: "settled",
			}
			if line != want {
				t.Fatalf("the ledger line = %+v, want %+v", line, want)
			}
			// The ledger and the settlement are two views of the same event.
			if line.CheckedIn != settlement.CheckedIn ||
				line.Volunteers != settlement.Volunteers ||
				line.Trees != settlement.Trees {
				t.Fatalf("the ledger line %+v does not match the settlement %+v", line, settlement)
			}
		})
	}
}

func TestLedgerNumbersAreNotZero(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Settle("AC-2026-01"); err != nil {
		t.Fatalf("Settle returned %v", err)
	}
	lines := service.Ledger("AC-2026-01")
	if len(lines) != 1 {
		t.Fatalf("the activity has %d ledger line(s), want 1", len(lines))
	}
	line := lines[0]
	if line.CheckedIn == 0 {
		t.Error("the ledger recorded nobody turning up, but 216 people did")
	}
	if line.Volunteers == 0 {
		t.Error("the ledger recorded no volunteers, but 18 ran the activity")
	}
	if line.Trees == 0 {
		t.Error("the ledger recorded no trees, but 54 were planted")
	}
	if line.Title == "" {
		t.Error("the ledger recorded no title")
	}
	if line.Date == "" {
		t.Error("the ledger recorded no date")
	}
}

func TestLedgerNumbersMarkASettlementAsSettled(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Settle("AC-2026-02"); err != nil {
		t.Fatalf("Settle returned %v", err)
	}
	lines := service.Ledger("AC-2026-02")
	if len(lines) != 1 {
		t.Fatalf("the activity has %d ledger line(s), want 1", len(lines))
	}
	if lines[0].Outcome != "settled" {
		t.Fatalf("Outcome = %q, want settled: the settlement went through", lines[0].Outcome)
	}
}

func TestLedgerNumbersMarkARefusalAsRefused(t *testing.T) {
	cases := []struct {
		name       string
		activityID string
	}{
		{"canceled activity", "AC-2026-05"},
		{"already settled", seed.SettledActivityID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newService(t)
			before := len(service.Ledger(tc.activityID))
			if _, err := service.Settle(tc.activityID); err == nil {
				t.Fatal("Settle reported success")
			}
			lines := service.Ledger(tc.activityID)
			if len(lines) != before+1 {
				t.Fatalf("the refusal added %d line(s), want 1", len(lines)-before)
			}
			last := lines[len(lines)-1]
			if last.Outcome != "refused" {
				t.Fatalf("Outcome = %q, want refused", last.Outcome)
			}
		})
	}
}

func TestLedgerNumbersRecordAnUnknownActivity(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Settle("AC-NOPE"); err == nil {
		t.Fatal("Settle of an unknown activity reported success")
	}
	lines := service.Ledger("AC-NOPE")
	if len(lines) != 1 {
		t.Fatalf("the refusal wrote %d line(s), want 1", len(lines))
	}
	if lines[0].Outcome != "refused" {
		t.Errorf("Outcome = %q, want refused", lines[0].Outcome)
	}
	if lines[0].ActivityID != "AC-NOPE" {
		t.Errorf("ActivityID = %q", lines[0].ActivityID)
	}
}

func TestLedgerNumbersOfTheWholeDay(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.SettleDay(seed.EcoDay); err != nil {
		t.Fatalf("SettleDay returned %v", err)
	}

	lines := service.Ledger("")
	// The seeded line plus one per activity that was settled.
	if len(lines) != 4 {
		t.Fatalf("the ledger holds %d line(s), want 4: %+v", len(lines), lines)
	}
	for _, line := range lines {
		if line.Outcome != "settled" {
			t.Errorf("%s: Outcome = %q, want settled", line.ActivityID, line.Outcome)
		}
		if line.CheckedIn <= 0 || line.Volunteers <= 0 || line.Trees <= 0 {
			t.Errorf("%s: the line carries %+v", line.ActivityID, line)
		}
		if line.Title == "" || line.Date != seed.EcoDay {
			t.Errorf("%s: the line carries %+v", line.ActivityID, line)
		}
	}
}

func TestLedgerNumbersTotalsMatchTheDay(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.SettleDay(seed.EcoDay); err != nil {
		t.Fatalf("SettleDay returned %v", err)
	}

	fromLedger := service.LedgerTotals(seed.EcoDay)
	want := campaign.Totals{
		Date: seed.EcoDay, Activities: 4, Settled: 4,
		CheckedIn: 492, Volunteers: 41, Trees: 123,
	}
	if fromLedger != want {
		t.Fatalf("LedgerTotals = %+v, want %+v", fromLedger, want)
	}

	// The ledger and the live activities have to tell the same story once the day
	// is fully settled.
	live := service.Sum(seed.EcoDay)
	if fromLedger.CheckedIn != live.CheckedIn {
		t.Errorf("the ledger counts %d people but the activities count %d",
			fromLedger.CheckedIn, live.CheckedIn)
	}
	if fromLedger.Volunteers != live.Volunteers {
		t.Errorf("the ledger counts %d volunteer(s) but the activities count %d",
			fromLedger.Volunteers, live.Volunteers)
	}
	if fromLedger.Trees != live.Trees {
		t.Errorf("the ledger counts %d tree(s) but the activities count %d",
			fromLedger.Trees, live.Trees)
	}
}

func TestLedgerNumbersTotalsBeforeAnythingIsSettled(t *testing.T) {
	service, _ := newService(t)
	totals := service.LedgerTotals(seed.EcoDay)
	want := campaign.Totals{
		Date: seed.EcoDay, Activities: 1, Settled: 1,
		CheckedIn: 132, Volunteers: 11, Trees: 33,
	}
	if totals != want {
		t.Fatalf("LedgerTotals = %+v, want %+v", totals, want)
	}
}

func TestLedgerNumbersTotalsIgnoreARefusal(t *testing.T) {
	service, _ := newService(t)
	before := service.LedgerTotals(seed.EcoDay)
	if _, err := service.Settle("AC-2026-05"); err == nil {
		t.Fatal("Settle of a canceled activity reported success")
	}
	after := service.LedgerTotals(seed.EcoDay)
	if after != before {
		t.Fatalf("a refused settlement changed the totals from %+v to %+v", before, after)
	}
}

func TestLedgerNumbersFollowARetryAfterARefusal(t *testing.T) {
	service, st := newService(t)
	activity := &model.Activity{
		ID: "AC-2026-08", Title: "湿地科普讲座", Date: seed.EcoDay, District: "湖西区",
		State: model.ActivityPlanned, Capacity: 60, SignedUp: 48,
	}
	if err := st.PutActivity(activity); err != nil {
		t.Fatalf("PutActivity returned %v", err)
	}

	// Nobody has checked in yet, so the first settlement is refused.
	if _, err := service.Settle("AC-2026-08"); err == nil {
		t.Fatal("Settle reported success even though nobody turned up")
	}
	lines := service.Ledger("AC-2026-08")
	if len(lines) != 1 || lines[0].Outcome != "refused" {
		t.Fatalf("after the refusal the ledger holds %+v", lines)
	}
	if lines[0].CheckedIn != 0 {
		t.Errorf("the refusal recorded %d person(s) turning up", lines[0].CheckedIn)
	}

	// People turn up and the settlement goes through, which has to add a second
	// line carrying the real numbers.
	if _, err := service.CheckIn("AC-2026-08", 36); err != nil {
		t.Fatalf("CheckIn returned %v", err)
	}
	if _, err := service.Settle("AC-2026-08"); err != nil {
		t.Fatalf("Settle returned %v", err)
	}
	lines = service.Ledger("AC-2026-08")
	if len(lines) != 2 {
		t.Fatalf("the ledger holds %d line(s), want 2", len(lines))
	}
	second := lines[1]
	want := model.LedgerEntry{
		ActivityID: "AC-2026-08", Title: "湿地科普讲座", Date: seed.EcoDay,
		CheckedIn: 36, Volunteers: 3, Trees: 9, Outcome: "settled",
	}
	if second != want {
		t.Fatalf("the second line = %+v, want %+v", second, want)
	}
}

func TestLedgerNumbersKeepTheOrderTheDayRanIn(t *testing.T) {
	service, _ := newService(t)
	order := []string{"AC-2026-03", "AC-2026-01", "AC-2026-02"}
	for _, id := range order {
		if _, err := service.Settle(id); err != nil {
			t.Fatalf("Settle(%s) returned %v", id, err)
		}
	}
	lines := service.Ledger("")
	if len(lines) != 4 {
		t.Fatalf("the ledger holds %d line(s), want 4", len(lines))
	}
	// The seeded line first, then the three settlements in the order they ran.
	want := append([]string{seed.SettledActivityID}, order...)
	for i, id := range want {
		if lines[i].ActivityID != id {
			t.Errorf("line %d is %s, want %s", i, lines[i].ActivityID, id)
		}
	}
}

func TestLedgerNumbersOfOneActivityOnly(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.SettleDay(seed.EcoDay); err != nil {
		t.Fatalf("SettleDay returned %v", err)
	}
	for _, id := range []string{"AC-2026-01", "AC-2026-02", "AC-2026-03"} {
		lines := service.Ledger(id)
		if len(lines) != 1 {
			t.Errorf("%s holds %d ledger line(s), want 1", id, len(lines))
			continue
		}
		if lines[0].ActivityID != id {
			t.Errorf("the line of %s carries %q", id, lines[0].ActivityID)
		}
	}
}
