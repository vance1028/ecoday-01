package report_test

import (
	"errors"
	"testing"

	"ecoday/internal/board"
	"ecoday/internal/campaign"
	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/report"
	"ecoday/internal/seed"
	"ecoday/internal/store"
)

// newService builds the report service on the demo data set.
func newService(t *testing.T) (*report.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	table := seed.Table()
	mon := monitor.New(st, table)
	boards := board.New(st, mon, table)
	camp := campaign.New(st)
	return report.New(st, boards, camp), st
}

func TestOverview(t *testing.T) {
	service, _ := newService(t)
	overview, err := service.Overview(seed.EcoDay)
	if err != nil {
		t.Fatalf("Overview returned %v", err)
	}
	want := report.Overview{
		Date:              seed.EcoDay,
		Stations:          10,
		OnlineStations:    8,
		BoardStations:     9,
		Indicators:        8,
		Readings:          223,
		Permits:           5,
		ActivePermits:     3,
		Tasks:             6,
		OpenTasks:         4,
		Findings:          2,
		Activities:        4,
		CheckedIn:         492,
		Trees:             33,
		CompliantStations: 5,
		OverHours:         37,
	}
	if overview != want {
		t.Fatalf("Overview = %+v, want %+v", overview, want)
	}
	if got := overview.Rate(); got != 55 {
		t.Errorf("Rate = %d, want 55", got)
	}
}

func TestOverviewOfThePreviousDay(t *testing.T) {
	service, _ := newService(t)
	overview, err := service.Overview(seed.PreviousDay)
	if err != nil {
		t.Fatalf("Overview returned %v", err)
	}
	// The network and the permits do not change with the day, only what the day
	// itself produced does.
	if overview.Stations != 10 || overview.Readings != 223 {
		t.Errorf("overview = %+v", overview)
	}
	if overview.CompliantStations != 1 || overview.OverHours != 0 {
		t.Errorf("the day before = %+v", overview)
	}
	if overview.Activities != 0 || overview.CheckedIn != 0 || overview.Trees != 0 {
		t.Errorf("the day before held no activities but overview = %+v", overview)
	}
	if got := overview.Rate(); got != 11 {
		t.Errorf("Rate = %d, want 11", got)
	}
}

func TestOverviewRefusesABrokenDate(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Overview("今天"); !errors.Is(err, errs.BadRequest) {
		t.Fatalf("Overview returned %v, want BadRequest", err)
	}
}

func TestOverviewRateOfAnEmptyDay(t *testing.T) {
	if got := (report.Overview{}).Rate(); got != 0 {
		t.Fatalf("the rate of an empty overview is %d", got)
	}
}

func TestOverviewFollowsANewReading(t *testing.T) {
	service, st := newService(t)
	before, err := service.Overview(seed.EcoDay)
	if err != nil {
		t.Fatalf("Overview returned %v", err)
	}

	mon := monitor.New(st, seed.Table())
	if _, err := mon.Accept(monitor.Submission{
		StationID: "ST-AIR01", Indicator: "NO2", Date: seed.EcoDay, Hour: 1, Value: 30,
	}); err != nil {
		t.Fatalf("Accept returned %v", err)
	}

	after, err := service.Overview(seed.EcoDay)
	if err != nil {
		t.Fatalf("Overview returned %v", err)
	}
	if after.Readings != before.Readings+1 {
		t.Errorf("Readings went from %d to %d", before.Readings, after.Readings)
	}
	if after.OverHours != before.OverHours {
		t.Errorf("a compliant hour changed OverHours from %d to %d",
			before.OverHours, after.OverHours)
	}
}

func TestMedia(t *testing.T) {
	service, _ := newService(t)
	rows, err := service.Media(seed.EcoDay)
	if err != nil {
		t.Fatalf("Media returned %v", err)
	}
	want := []report.MediumRow{
		{Medium: model.MediumAir, MediumLabel: "天蓝", Indicator: "PM25",
			Stations: 4, CompliantStations: 2, OverHours: 8, Rate: 50},
		{Medium: model.MediumWater, MediumLabel: "水清", Indicator: "CODMN",
			Stations: 3, CompliantStations: 2, OverHours: 26, Rate: 66},
		{Medium: model.MediumSoil, MediumLabel: "地绿", Indicator: "PBSOIL",
			Stations: 2, CompliantStations: 1, OverHours: 3, Rate: 50},
	}
	if len(rows) != len(want) {
		t.Fatalf("Media returned %d row(s), want %d: %+v", len(rows), len(want), rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestMediaAddUpToTheOverview(t *testing.T) {
	service, _ := newService(t)
	overview, err := service.Overview(seed.EcoDay)
	if err != nil {
		t.Fatalf("Overview returned %v", err)
	}
	rows, err := service.Media(seed.EcoDay)
	if err != nil {
		t.Fatalf("Media returned %v", err)
	}
	stations, compliant, over := 0, 0, 0
	for _, row := range rows {
		stations += row.Stations
		compliant += row.CompliantStations
		over += row.OverHours
	}
	if stations != overview.BoardStations {
		t.Errorf("the media cover %d point(s) but the overview says %d",
			stations, overview.BoardStations)
	}
	if compliant != overview.CompliantStations {
		t.Errorf("the media report %d compliant point(s) but the overview says %d",
			compliant, overview.CompliantStations)
	}
	if over != overview.OverHours {
		t.Errorf("the media report %d exceeding hour(s) but the overview says %d",
			over, overview.OverHours)
	}
}

func TestMediaRefusesABrokenDate(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Media("nope"); !errors.Is(err, errs.BadRequest) {
		t.Fatalf("Media returned %v, want BadRequest", err)
	}
}

func TestPermits(t *testing.T) {
	service, _ := newService(t)
	rows := service.Permits("")
	want := []report.PermitRow{
		{PermitID: "PM-2026-004", Holder: "江南镀锌厂", District: "江南区",
			State: model.PermitRevoked, QuotaTons: 60, UsedTons: 60, RemainingTons: 0,
			UsedPercent: 100, Tasks: 1, OpenTasks: 0, Findings: 0},
		{PermitID: "PM-2026-003", Holder: "湖西造纸厂", District: "湖西区",
			State: model.PermitSuspended, QuotaTons: 80, UsedTons: 78.4, RemainingTons: 1.6000000000000014,
			UsedPercent: 98, Tasks: 1, OpenTasks: 1, Findings: 0},
		{PermitID: "PM-2026-001", Holder: "江南化工股份有限公司", District: "江南区",
			State: model.PermitActive, QuotaTons: 120, UsedTons: 96, RemainingTons: 24,
			UsedPercent: 80, Tasks: 2, OpenTasks: 1, Findings: 2},
		{PermitID: "PM-2026-002", Holder: "城东热力有限公司", District: "城东区",
			State: model.PermitActive, QuotaTons: 200, UsedTons: 50, RemainingTons: 150,
			UsedPercent: 25, Tasks: 1, OpenTasks: 1, Findings: 0},
		{PermitID: "PM-2026-005", Holder: "城东食品加工厂", District: "城东区",
			State: model.PermitActive, QuotaTons: 40, UsedTons: 4, RemainingTons: 36,
			UsedPercent: 10, Tasks: 1, OpenTasks: 1, Findings: 0},
	}
	if len(rows) != len(want) {
		t.Fatalf("Permits returned %d row(s), want %d", len(rows), len(want))
	}
	for i := range want {
		got := rows[i]
		if got.PermitID != want[i].PermitID {
			t.Errorf("row %d is %s, want %s", i, got.PermitID, want[i].PermitID)
			continue
		}
		if got.Holder != want[i].Holder || got.District != want[i].District {
			t.Errorf("%s: %+v", got.PermitID, got)
		}
		if got.UsedPercent != want[i].UsedPercent {
			t.Errorf("%s: UsedPercent = %d, want %d", got.PermitID, got.UsedPercent, want[i].UsedPercent)
		}
		if got.Tasks != want[i].Tasks || got.OpenTasks != want[i].OpenTasks {
			t.Errorf("%s: %+v", got.PermitID, got)
		}
		if got.Findings != want[i].Findings {
			t.Errorf("%s: Findings = %d, want %d", got.PermitID, got.Findings, want[i].Findings)
		}
	}
}

func TestPermitsOfOneDistrict(t *testing.T) {
	service, _ := newService(t)
	rows := service.Permits("城东区")
	if len(rows) != 2 {
		t.Fatalf("城东区 holds %d permit(s), want 2", len(rows))
	}
	for _, row := range rows {
		if row.District != "城东区" {
			t.Errorf("%s sits in %q", row.PermitID, row.District)
		}
	}
	if got := len(service.Permits("海北区")); got != 0 {
		t.Errorf("an unknown district holds %d permit(s)", got)
	}
}

func TestPermitsAreSortedByHowFullTheQuotaIs(t *testing.T) {
	service, _ := newService(t)
	rows := service.Permits("")
	for i := 1; i < len(rows); i++ {
		if rows[i-1].UsedPercent < rows[i].UsedPercent {
			t.Fatalf("the permits are not sorted: %d%% then %d%%",
				rows[i-1].UsedPercent, rows[i].UsedPercent)
		}
	}
}

func TestDistricts(t *testing.T) {
	service, _ := newService(t)
	rows, err := service.Districts(seed.EcoDay)
	if err != nil {
		t.Fatalf("Districts returned %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("Districts returned %d row(s), want 3", len(rows))
	}
	if rows[0].District != "江南区" {
		t.Errorf("the worst district is %q, want 江南区", rows[0].District)
	}
	if _, err := service.Districts("nope"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Districts of a broken date returned %v", err)
	}
}

func TestCampaignTotals(t *testing.T) {
	service, _ := newService(t)
	totals := service.Campaign(seed.EcoDay)
	if totals.Activities != 4 || totals.CheckedIn != 492 || totals.Trees != 33 {
		t.Fatalf("Campaign = %+v", totals)
	}
	if totals.Turnout != 86 {
		t.Errorf("Turnout = %d, want 86", totals.Turnout)
	}
}

func TestOverviewOfAnEmptyStore(t *testing.T) {
	st := store.New()
	table := seed.Table()
	mon := monitor.New(st, table)
	boards := board.New(st, mon, table)
	service := report.New(st, boards, campaign.New(st))

	overview, err := service.Overview(seed.EcoDay)
	if err != nil {
		t.Fatalf("Overview returned %v", err)
	}
	if overview != (report.Overview{Date: seed.EcoDay}) {
		t.Fatalf("Overview of an empty store = %+v", overview)
	}
	if got := overview.Rate(); got != 0 {
		t.Errorf("Rate = %d", got)
	}
}
