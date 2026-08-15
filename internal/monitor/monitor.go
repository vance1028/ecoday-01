// Package monitor takes the readings the network reports and judges them.
//
// 录一条读数要过三道关：点位在不在、指标报不报、这个小时有没有已经报过。三道关
// 都过了才落库。落库之后再看它有没有越过限值——那是评价，不是录入失败，所以越
// 标的读数照样入库，只是会被记成一次超标。
package monitor

import (
	"sort"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// Service records readings and judges them against the standard table.
type Service struct {
	store *store.Store
	table *standard.Table
}

// New builds a monitoring service.
func New(st *store.Store, table *standard.Table) *Service {
	return &Service{store: st, table: table}
}

// Submission is the payload accepted by Accept.
type Submission struct {
	StationID string  `json:"station_id"`
	Indicator string  `json:"indicator"`
	Date      string  `json:"date"`
	Hour      int     `json:"hour"`
	Value     float64 `json:"value"`
}

// Accept records one reading.
//
// It refuses a point that is not on the books, a point that is not reporting, an
// indicator the point does not carry, an hour outside the day, a negative value
// and a slot the point already filled. A reading that is above the limit is not
// refused: it is a valid reading of a bad hour, so it is stored and shows up on
// the exceedance board.
func (s *Service) Accept(req Submission) (model.Reading, error) {
	if req.Hour < 0 || req.Hour > 23 {
		return model.Reading{}, errs.New(errs.CodeReadingInvalid,
			"hour %d is outside the day", req.Hour)
	}
	if req.Value < 0 {
		return model.Reading{}, errs.New(errs.CodeReadingInvalid,
			"value %s is negative", model.Round(req.Value, 2))
	}
	if _, err := model.ParseDate(req.Date); err != nil {
		return model.Reading{}, errs.New(errs.CodeReadingInvalid,
			"date %q is not a date", req.Date)
	}

	station, err := s.store.Station(req.StationID)
	if err != nil {
		return model.Reading{}, err
	}
	if !station.Reporting() {
		return model.Reading{}, errs.New(errs.CodeStationOffline,
			"station %s is %s and does not report", station.ID, station.State)
	}
	if !carries(station.Indicators, req.Indicator) {
		return model.Reading{}, errs.New(errs.CodeIndicatorUnknown,
			"station %s does not report %s", station.ID, req.Indicator)
	}
	if _, err := s.store.Indicator(req.Indicator); err != nil {
		return model.Reading{}, err
	}
	if _, err := s.table.Limit(req.Indicator); err != nil {
		return model.Reading{}, err
	}

	reading := model.Reading{
		ID:        s.store.NextReadingID(),
		StationID: station.ID,
		Indicator: req.Indicator,
		Date:      req.Date,
		Hour:      req.Hour,
		Value:     req.Value,
	}
	if err := s.store.PutReading(reading); err != nil {
		return model.Reading{}, err
	}
	return reading, nil
}

// AcceptBatch records a whole list of readings, keeping the order of the input.
//
// A refused reading never stops the batch: every submission is tried on its own
// and the failures are collected.
type BatchOutcome struct {
	StationID string `json:"station_id"`
	Indicator string `json:"indicator"`
	Hour      int    `json:"hour"`
	ReadingID string `json:"reading_id,omitempty"`
	// Code is the code of the failure, empty when the reading was stored.
	Code errs.Code `json:"code,omitempty"`
	// Detail is the human readable part of the failure.
	Detail string `json:"detail,omitempty"`
}

// Stored reports whether the submission produced a reading.
func (o BatchOutcome) Stored() bool {
	return o.ReadingID != ""
}

// BatchResult is the outcome of one batch of submissions.
type BatchResult struct {
	Submitted int            `json:"submitted"`
	Stored    int            `json:"stored"`
	Refused   int            `json:"refused"`
	Outcomes  []BatchOutcome `json:"outcomes"`
}

// AcceptBatch works through a list of submissions.
func (s *Service) AcceptBatch(requests []Submission) BatchResult {
	result := BatchResult{Submitted: len(requests), Outcomes: make([]BatchOutcome, 0, len(requests))}
	for _, req := range requests {
		outcome := BatchOutcome{StationID: req.StationID, Indicator: req.Indicator, Hour: req.Hour}
		reading, err := s.Accept(req)
		if err == nil {
			outcome.ReadingID = reading.ID
			result.Stored++
			result.Outcomes = append(result.Outcomes, outcome)
			continue
		}
		result.Refused++
		outcome.Code = errs.CodeOf(err)
		outcome.Detail = errs.DetailOf(err)
		result.Outcomes = append(result.Outcomes, outcome)
	}
	return result
}

// Drop takes a reading off the books.
func (s *Service) Drop(readingID string) error {
	return s.store.DeleteReading(readingID)
}

// Readings returns the readings that match a filter.
func (s *Service) Readings(filter store.ReadingFilter) []model.Reading {
	return s.store.ListReadings(filter)
}

// Judge evaluates one stored reading.
func (s *Service) Judge(readingID string) (standard.Verdict, error) {
	reading, err := s.store.Reading(readingID)
	if err != nil {
		return standard.Verdict{}, err
	}
	return s.table.Judge(reading)
}

// Check reports whether one stored reading meets the standard.
//
// It answers with an error so a caller can treat "this reading is above the
// limit" like any other failure: nil means the reading meets the standard.
func (s *Service) Check(readingID string) error {
	reading, err := s.store.Reading(readingID)
	if err != nil {
		return err
	}
	limit, err := s.table.Limit(reading.Indicator)
	if err != nil {
		return err
	}
	// standard.Violation answers a *Coded, which is a concrete pointer type. A
	// nil *Coded that has been put into an error interface is not a nil error,
	// so turn "no violation" into a real nil error here before handing it back.
	violation := standard.Violation(reading, limit)
	if violation == nil {
		return nil
	}
	return violation
}

// CheckDaily reports whether the daily average of one indicator at one point
// meets the standard.
//
// It answers the same way Check does: nil means the day met the standard.
func (s *Service) CheckDaily(stationID, indicator, date string) error {
	average, err := s.Daily(stationID, indicator, date)
	if err != nil {
		return err
	}
	limit, err := s.table.Limit(indicator)
	if err != nil {
		return err
	}
	// Same story as in Check: hand the answer of Violation straight back, but
	// turn "no violation" into a real nil error rather than a nil *Coded.
	violation := standard.Violation(model.Reading{
		StationID: average.StationID,
		Indicator: average.Indicator,
		Date:      average.Date,
		Value:     average.Value,
	}, limit)
	if violation == nil {
		return nil
	}
	return violation
}

// Average is the daily average of one indicator at one station.
type Average struct {
	StationID string  `json:"station_id"`
	Indicator string  `json:"indicator"`
	Date      string  `json:"date"`
	Hours     int     `json:"hours"`
	Value     float64 `json:"value"`
	// Grade is the band the average falls into.
	Grade standard.Grade `json:"grade"`
	// GradeLabel is the band the board prints.
	GradeLabel string `json:"grade_label"`
	// Compliant reports whether the average meets the standard.
	Compliant bool `json:"compliant"`
}

// Daily returns the daily average of one indicator at one station.
//
// The average needs at least twenty hours of the day to be worth reporting,
// which is the rule the bureau works to.
const MinHoursPerDay = 20

// Daily works out the daily average of one indicator at one station.
func (s *Service) Daily(stationID, indicator, date string) (Average, error) {
	if _, err := s.store.Station(stationID); err != nil {
		return Average{}, err
	}
	limit, err := s.table.Limit(indicator)
	if err != nil {
		return Average{}, err
	}

	readings := s.store.ListReadings(store.ReadingFilter{
		StationID: stationID, Indicator: indicator, Date: date,
	})
	if len(readings) == 0 {
		return Average{}, errs.New(errs.CodeReadingNotFound,
			"station %s reported no %s on %s", stationID, indicator, date)
	}

	sum := 0.0
	for _, reading := range readings {
		sum += reading.Value
	}
	value := sum / float64(len(readings))
	grade := limit.Grade(value)
	return Average{
		StationID:  stationID,
		Indicator:  indicator,
		Date:       date,
		Hours:      len(readings),
		Value:      value,
		Grade:      grade,
		GradeLabel: standard.GradeLabel(grade),
		Compliant:  standard.Compliant(grade),
	}, nil
}

// Complete reports whether a daily average rests on enough hours.
func (a Average) Complete() bool {
	return a.Hours >= MinHoursPerDay
}

// Exceedance is one hour a station spent above the limit.
type Exceedance struct {
	ReadingID string         `json:"reading_id"`
	StationID string         `json:"station_id"`
	Indicator string         `json:"indicator"`
	Date      string         `json:"date"`
	Hour      int            `json:"hour"`
	Value     float64        `json:"value"`
	Grade     standard.Grade `json:"grade"`
	// GradeLabel is the band the board prints.
	GradeLabel string `json:"grade_label"`
}

// Exceedances returns the hours that went above the limit, oldest first.
func (s *Service) Exceedances(filter store.ReadingFilter) []Exceedance {
	readings := s.store.ListReadings(filter)
	out := make([]Exceedance, 0, len(readings))
	for _, reading := range readings {
		limit, err := s.table.Limit(reading.Indicator)
		if err != nil {
			continue
		}
		grade := limit.Grade(reading.Value)
		if standard.Compliant(grade) {
			continue
		}
		out = append(out, Exceedance{
			ReadingID:  reading.ID,
			StationID:  reading.StationID,
			Indicator:  reading.Indicator,
			Date:       reading.Date,
			Hour:       reading.Hour,
			Value:      reading.Value,
			Grade:      grade,
			GradeLabel: standard.GradeLabel(grade),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		if out[i].Hour != out[j].Hour {
			return out[i].Hour < out[j].Hour
		}
		return out[i].StationID < out[j].StationID
	})
	return out
}

func carries(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
