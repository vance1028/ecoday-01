// Package board builds the three boards the bureau hangs up: 天蓝, 水清, 地绿.
//
// 每条线一张榜，一行一个点位，行里既有当天的日均值，也有当天越标的那几个小时。
// 三张榜是同一天的横切面，所以它们必须彼此一致：某个点位在榜上写了几个超标小时，
// 就一定能在超标清单里找到那几个小时。
package board

import (
	"sort"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// Service builds the boards.
type Service struct {
	store   *store.Store
	monitor *monitor.Service
	table   *standard.Table
}

// New builds a board service.
func New(st *store.Store, mon *monitor.Service, table *standard.Table) *Service {
	return &Service{store: st, monitor: mon, table: table}
}

// Row is one line of one board.
type Row struct {
	StationID string       `json:"station_id"`
	Name      string       `json:"name"`
	District  string       `json:"district"`
	Medium    model.Medium `json:"medium"`
	// Indicator is the indicator this line reports.
	Indicator string `json:"indicator"`
	// Hours is how many hours of the day the point reported.
	Hours int `json:"hours"`
	// Average is the daily average of the indicator.
	Average float64 `json:"average"`
	// AverageLabel is the average rendered in the unit of the indicator.
	AverageLabel string `json:"average_label"`
	// Grade is the band the average falls into.
	Grade standard.Grade `json:"grade"`
	// GradeLabel is the band the board prints.
	GradeLabel string `json:"grade_label"`
	// Compliant reports whether the average meets the standard.
	Compliant bool `json:"compliant"`
	// OverHours lists the hours of the day that went above the limit, ascending.
	OverHours []int `json:"over_hours"`
}

// Over returns how many hours of the day went above the limit.
func (r Row) Over() int {
	return len(r.OverHours)
}

// overHours collects the hours one station spent above the limit on one day.
//
// Every row gets a list of its own: a list that is shared between rows would be
// overwritten by whichever station happens to be walked last, and the board
// would report the same hours for everybody.
func (s *Service) overHours(stationID, indicator, date string) []int {
	hours := make([]int, 0, 24)
	for _, reading := range s.store.ListReadings(store.ReadingFilter{
		StationID: stationID, Indicator: indicator, Date: date,
	}) {
		limit, err := s.table.Limit(reading.Indicator)
		if err != nil {
			continue
		}
		if standard.Compliant(limit.Grade(reading.Value)) {
			continue
		}
		hours = append(hours, reading.Hour)
	}
	sort.Ints(hours)
	return hours
}

// Board is one of the three boards.
type Board struct {
	Medium model.Medium `json:"medium"`
	// MediumLabel is 天蓝, 水清 or 地绿.
	MediumLabel string `json:"medium_label"`
	Date        string `json:"date"`
	// Indicator is the indicator the board leads with.
	Indicator string `json:"indicator"`
	Rows      []Row  `json:"rows"`
	// Stations is how many points the board covers.
	Stations int `json:"stations"`
	// CompliantStations is how many of them met the standard.
	CompliantStations int `json:"compliant_stations"`
	// OverHours is how many station hours went above the limit.
	OverHours int `json:"over_hours"`
}

// Rate returns the share of points that met the standard, in whole percent.
func (b Board) Rate() int {
	if b.Stations == 0 {
		return 0
	}
	return b.CompliantStations * 100 / b.Stations
}

// LeadIndicator is the indicator each board leads with.
func LeadIndicator(medium model.Medium) string {
	switch medium {
	case model.MediumAir:
		return "PM25"
	case model.MediumWater:
		return "CODMN"
	case model.MediumSoil:
		return "PBSOIL"
	default:
		return ""
	}
}

// Build builds the board of one medium on one day.
func (s *Service) Build(medium model.Medium, date string) (Board, error) {
	if !model.KnownMedium(medium) {
		return Board{}, errs.New(errs.CodeBadRequest, "medium %q is not one the network covers", medium)
	}
	if _, err := model.ParseDate(date); err != nil {
		return Board{}, errs.New(errs.CodeBadRequest, "date %q is not a date", date)
	}

	indicator := LeadIndicator(medium)
	board := Board{
		Medium:      medium,
		MediumLabel: model.MediumLabel(medium),
		Date:        date,
		Indicator:   indicator,
		Rows:        make([]Row, 0),
	}

	for _, station := range s.store.ListStations(store.StationFilter{Medium: medium}) {
		if station.State == model.StationRetired {
			continue
		}
		row := Row{
			StationID: station.ID,
			Name:      station.Name,
			District:  station.District,
			Medium:    station.Medium,
			Indicator: indicator,
			OverHours: make([]int, 0),
		}
		if average, err := s.monitor.Daily(station.ID, indicator, date); err == nil {
			row.Hours = average.Hours
			row.Average = average.Value
			row.Grade = average.Grade
			row.GradeLabel = average.GradeLabel
			row.Compliant = average.Compliant
			if indicatorRow, err := s.store.Indicator(indicator); err == nil {
				row.AverageLabel = model.Round(average.Value, indicatorRow.Decimals) + " " + indicatorRow.Unit
			}
			row.OverHours = s.overHours(station.ID, indicator, date)
		}
		board.Rows = append(board.Rows, row)
		board.Stations++
		if row.Compliant {
			board.CompliantStations++
		}
		board.OverHours += row.Over()
	}
	return board, nil
}

// All builds all three boards of one day, in the order the bureau reports them.
func (s *Service) All(date string) ([]Board, error) {
	out := make([]Board, 0, len(model.Media()))
	for _, medium := range model.Media() {
		board, err := s.Build(medium, date)
		if err != nil {
			return nil, err
		}
		out = append(out, board)
	}
	return out, nil
}

// District is one district's share of one day.
type District struct {
	District string `json:"district"`
	Stations int    `json:"stations"`
	// CompliantStations is how many points met the standard.
	CompliantStations int `json:"compliant_stations"`
	// OverHours is how many station hours went above the limit.
	OverHours int `json:"over_hours"`
}

// Districts breaks one day down by district, the worst district first.
func (s *Service) Districts(date string) ([]District, error) {
	boards, err := s.All(date)
	if err != nil {
		return nil, err
	}

	rows := map[string]*District{}
	for _, board := range boards {
		for _, row := range board.Rows {
			entry, ok := rows[row.District]
			if !ok {
				entry = &District{District: row.District}
				rows[row.District] = entry
			}
			entry.Stations++
			if row.Compliant {
				entry.CompliantStations++
			}
			entry.OverHours += row.Over()
		}
	}

	out := make([]District, 0, len(rows))
	for _, entry := range rows {
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].OverHours != out[j].OverHours {
			return out[i].OverHours > out[j].OverHours
		}
		return out[i].District < out[j].District
	})
	return out, nil
}
