// Package report joins the monitoring network, the permits and the activities
// into the views the bureau looks at on the national ecology day.
package report

import (
	"sort"

	"ecoday/internal/board"
	"ecoday/internal/campaign"
	"ecoday/internal/model"
	"ecoday/internal/store"
)

// Service builds the reports.
type Service struct {
	store    *store.Store
	board    *board.Service
	campaign *campaign.Service
}

// New builds a report service.
func New(st *store.Store, boards *board.Service, camp *campaign.Service) *Service {
	return &Service{store: st, board: boards, campaign: camp}
}

// Overview is the front page of the bureau dashboard.
type Overview struct {
	Date string `json:"date"`
	// Stations counts the monitoring points on the books.
	Stations int `json:"stations"`
	// OnlineStations counts the points that report.
	OnlineStations int `json:"online_stations"`
	// Indicators counts the indicators the network measures.
	Indicators int `json:"indicators"`
	// Readings counts the readings on the books.
	Readings int `json:"readings"`
	// Permits counts the discharge permits.
	Permits int `json:"permits"`
	// ActivePermits counts the permits that are still good.
	ActivePermits int `json:"active_permits"`
	// Tasks counts the on-site checks.
	Tasks int `json:"tasks"`
	// OpenTasks counts the checks nobody has walked yet.
	OpenTasks int `json:"open_tasks"`
	// Findings counts the problems the walked checks wrote down.
	Findings int `json:"findings"`
	// Activities counts the activities of the day.
	Activities int `json:"activities"`
	// CheckedIn counts the people who turned up.
	CheckedIn int `json:"checked_in"`
	// Trees counts the trees the day planted.
	Trees int `json:"trees"`
	// BoardStations counts the points the three boards of the day cover; a
	// retired point is on the books but not on a board.
	BoardStations int `json:"board_stations"`
	// CompliantStations counts the points that met the standard on the day.
	CompliantStations int `json:"compliant_stations"`
	// OverHours counts the station hours that went above the limit on the day.
	OverHours int `json:"over_hours"`
}

// Rate returns the share of the points on the boards that met the standard, in
// whole percent.
func (o Overview) Rate() int {
	if o.BoardStations == 0 {
		return 0
	}
	return o.CompliantStations * 100 / o.BoardStations
}

// Overview computes the front page of the dashboard.
func (s *Service) Overview(date string) (Overview, error) {
	overview := Overview{Date: date}

	stations := s.store.ListStations(store.StationFilter{})
	overview.Stations = len(stations)
	for _, station := range stations {
		if station.Reporting() {
			overview.OnlineStations++
		}
	}
	overview.Indicators = len(s.store.ListIndicators())
	overview.Readings = len(s.store.ListReadings(store.ReadingFilter{}))

	permits := s.store.ListPermits("")
	overview.Permits = len(permits)
	for _, permit := range permits {
		if permit.State == model.PermitActive {
			overview.ActivePermits++
		}
	}

	tasks := s.store.ListTasks(store.TaskFilter{})
	overview.Tasks = len(tasks)
	for _, task := range tasks {
		if task.Open() {
			overview.OpenTasks++
		}
		overview.Findings += task.Findings
	}

	totals := s.campaign.Sum(date)
	overview.Activities = totals.Activities
	overview.CheckedIn = totals.CheckedIn
	overview.Trees = totals.Trees

	boards, err := s.board.All(date)
	if err != nil {
		return Overview{}, err
	}
	for _, one := range boards {
		overview.BoardStations += one.Stations
		overview.CompliantStations += one.CompliantStations
		overview.OverHours += one.OverHours
	}
	return overview, nil
}

// MediumRow is one medium's share of the day.
type MediumRow struct {
	Medium model.Medium `json:"medium"`
	// MediumLabel is 天蓝, 水清 or 地绿.
	MediumLabel string `json:"medium_label"`
	// Indicator is the indicator the board leads with.
	Indicator string `json:"indicator"`
	Stations  int    `json:"stations"`
	// CompliantStations is how many points met the standard.
	CompliantStations int `json:"compliant_stations"`
	// OverHours is how many station hours went above the limit.
	OverHours int `json:"over_hours"`
	// Rate is the share of points that met the standard, in whole percent.
	Rate int `json:"rate"`
}

// Media breaks the day down by medium, in the order the bureau reports them.
func (s *Service) Media(date string) ([]MediumRow, error) {
	boards, err := s.board.All(date)
	if err != nil {
		return nil, err
	}
	out := make([]MediumRow, 0, len(boards))
	for _, one := range boards {
		out = append(out, MediumRow{
			Medium:            one.Medium,
			MediumLabel:       one.MediumLabel,
			Indicator:         one.Indicator,
			Stations:          one.Stations,
			CompliantStations: one.CompliantStations,
			OverHours:         one.OverHours,
			Rate:              one.Rate(),
		})
	}
	return out, nil
}

// PermitRow is one permit's standing.
type PermitRow struct {
	PermitID string            `json:"permit_id"`
	Holder   string            `json:"holder"`
	District string            `json:"district"`
	State    model.PermitState `json:"state"`
	// QuotaTons is how much the holder may discharge in the year.
	QuotaTons float64 `json:"quota_tons"`
	// UsedTons is how much of it is reported.
	UsedTons float64 `json:"used_tons"`
	// RemainingTons is what is left.
	RemainingTons float64 `json:"remaining_tons"`
	// UsedPercent is how much of the quota is used, in whole percent.
	UsedPercent int `json:"used_percent"`
	// Tasks counts the on-site checks of the holder.
	Tasks int `json:"tasks"`
	// OpenTasks counts the ones nobody walked yet.
	OpenTasks int `json:"open_tasks"`
	// Findings counts the problems the walked checks wrote down.
	Findings int `json:"findings"`
}

// Permits breaks the permits down, the fullest quota first.
func (s *Service) Permits(district string) []PermitRow {
	permits := s.store.ListPermits(district)
	out := make([]PermitRow, 0, len(permits))
	for _, permit := range permits {
		row := PermitRow{
			PermitID:      permit.ID,
			Holder:        permit.Holder,
			District:      permit.District,
			State:         permit.State,
			QuotaTons:     permit.QuotaTons,
			UsedTons:      permit.UsedTons,
			RemainingTons: permit.RemainingTons(),
		}
		if permit.QuotaTons > 0 {
			row.UsedPercent = int(permit.UsedTons * 100 / permit.QuotaTons)
		}
		for _, task := range s.store.ListTasks(store.TaskFilter{PermitID: permit.ID}) {
			row.Tasks++
			if task.Open() {
				row.OpenTasks++
			}
			row.Findings += task.Findings
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UsedPercent != out[j].UsedPercent {
			return out[i].UsedPercent > out[j].UsedPercent
		}
		return out[i].PermitID < out[j].PermitID
	})
	return out
}

// Districts exposes the per district breakdown of the day.
func (s *Service) Districts(date string) ([]board.District, error) {
	return s.board.Districts(date)
}

// Campaign exposes the activity totals of the day.
func (s *Service) Campaign(date string) campaign.Totals {
	return s.campaign.Sum(date)
}
