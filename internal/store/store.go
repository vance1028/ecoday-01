// Package store is the in-memory persistence layer of ecoday.
//
// Reads hand out copies so callers cannot mutate stored records by accident;
// writes take the store lock for the whole operation.
package store

import (
	"sort"
	"sync"

	"ecoday/internal/errs"
	"ecoday/internal/model"
)

// Store keeps every ecoday record in memory.
type Store struct {
	mu         sync.RWMutex
	stations   map[string]model.Station
	indicators map[string]model.Indicator
	readings   map[string]model.Reading
	readingKey map[string]string
	permits    map[string]*model.Permit
	tasks      map[string]*model.Task
	activities map[string]*model.Activity
	ledger     []model.LedgerEntry

	readingSeq int
}

// New returns an empty store.
func New() *Store {
	return &Store{
		stations:   map[string]model.Station{},
		indicators: map[string]model.Indicator{},
		readings:   map[string]model.Reading{},
		readingKey: map[string]string{},
		permits:    map[string]*model.Permit{},
		tasks:      map[string]*model.Task{},
		activities: map[string]*model.Activity{},
		ledger:     []model.LedgerEntry{},
	}
}

// NextReadingID hands out the next reading number.
func (s *Store) NextReadingID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readingSeq++
	return sequence("RD", s.readingSeq)
}

func sequence(prefix string, n int) string {
	digits := []byte("000000")
	for i := len(digits) - 1; i >= 0 && n > 0; i-- {
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return prefix + "-" + string(digits)
}

// PutStation stores a monitoring point.
func (s *Store) PutStation(station model.Station) error {
	if station.ID == "" {
		return errs.New(errs.CodeBadRequest, "put station: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stations[station.ID] = station.Clone()
	return nil
}

// Station returns one monitoring point.
func (s *Store) Station(id string) (model.Station, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	station, ok := s.stations[id]
	if !ok {
		return model.Station{}, errs.New(errs.CodeStationNotFound, "station %s", id)
	}
	return station.Clone(), nil
}

// StationFilter narrows a station listing.
type StationFilter struct {
	Medium   model.Medium
	State    model.StationState
	District string
}

func (f StationFilter) matches(station model.Station) bool {
	if f.Medium != "" && station.Medium != f.Medium {
		return false
	}
	if f.State != "" && station.State != f.State {
		return false
	}
	if f.District != "" && station.District != f.District {
		return false
	}
	return true
}

// ListStations returns matching points sorted by identifier.
func (s *Store) ListStations(filter StationFilter) []model.Station {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Station, 0, len(s.stations))
	for _, station := range s.stations {
		if filter.matches(station) {
			out = append(out, station.Clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutIndicator stores an indicator.
func (s *Store) PutIndicator(indicator model.Indicator) error {
	if indicator.Code == "" {
		return errs.New(errs.CodeBadRequest, "put indicator: code is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.indicators[indicator.Code] = indicator
	return nil
}

// Indicator returns one indicator.
func (s *Store) Indicator(code string) (model.Indicator, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	indicator, ok := s.indicators[code]
	if !ok {
		return model.Indicator{}, errs.New(errs.CodeIndicatorUnknown, "indicator %s", code)
	}
	return indicator, nil
}

// ListIndicators returns every indicator sorted by code.
func (s *Store) ListIndicators() []model.Indicator {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Indicator, 0, len(s.indicators))
	for _, indicator := range s.indicators {
		out = append(out, indicator)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// PutReading stores a reading, refusing a slot that is already taken.
func (s *Store) PutReading(reading model.Reading) error {
	if reading.ID == "" {
		return errs.New(errs.CodeBadRequest, "put reading: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if held, ok := s.readingKey[reading.Key()]; ok && held != reading.ID {
		return errs.New(errs.CodeReadingDuplicate,
			"reading %s already holds %s", held, reading.Slot())
	}
	s.readings[reading.ID] = reading
	s.readingKey[reading.Key()] = reading.ID
	return nil
}

// Reading returns one reading.
func (s *Store) Reading(id string) (model.Reading, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	reading, ok := s.readings[id]
	if !ok {
		return model.Reading{}, errs.New(errs.CodeReadingNotFound, "reading %s", id)
	}
	return reading, nil
}

// ReadingFilter narrows a reading listing.
type ReadingFilter struct {
	StationID string
	Indicator string
	Date      string
}

func (f ReadingFilter) matches(reading model.Reading) bool {
	if f.StationID != "" && reading.StationID != f.StationID {
		return false
	}
	if f.Indicator != "" && reading.Indicator != f.Indicator {
		return false
	}
	if f.Date != "" && reading.Date != f.Date {
		return false
	}
	return true
}

// ListReadings returns matching readings sorted by date, hour, station and
// indicator.
func (s *Store) ListReadings(filter ReadingFilter) []model.Reading {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Reading, 0, len(s.readings))
	for _, reading := range s.readings {
		if filter.matches(reading) {
			out = append(out, reading)
		}
	}
	model.SortReadings(out)
	return out
}

// DeleteReading drops a reading.
func (s *Store) DeleteReading(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	reading, ok := s.readings[id]
	if !ok {
		return errs.New(errs.CodeReadingNotFound, "reading %s", id)
	}
	delete(s.readings, id)
	delete(s.readingKey, reading.Key())
	return nil
}

// PutPermit stores a discharge permit.
func (s *Store) PutPermit(permit *model.Permit) error {
	if permit == nil || permit.ID == "" {
		return errs.New(errs.CodeBadRequest, "put permit: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.permits[permit.ID] = permit.Clone()
	return nil
}

// Permit returns a copy of one permit.
func (s *Store) Permit(id string) (*model.Permit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	permit, ok := s.permits[id]
	if !ok {
		return nil, errs.New(errs.CodePermitNotFound, "permit %s", id)
	}
	return permit.Clone(), nil
}

// ListPermits returns every permit sorted by identifier.
func (s *Store) ListPermits(district string) []*model.Permit {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Permit, 0, len(s.permits))
	for _, permit := range s.permits {
		if district != "" && permit.District != district {
			continue
		}
		out = append(out, permit.Clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutTask stores an on-site check.
func (s *Store) PutTask(task *model.Task) error {
	if task == nil || task.ID == "" {
		return errs.New(errs.CodeBadRequest, "put task: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[task.ID] = task.Clone()
	return nil
}

// Task returns a copy of one check.
func (s *Store) Task(id string) (*model.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[id]
	if !ok {
		return nil, errs.New(errs.CodeTaskNotFound, "task %s", id)
	}
	return task.Clone(), nil
}

// TaskFilter narrows a task listing.
type TaskFilter struct {
	PermitID string
	State    model.TaskState
	Date     string
}

func (f TaskFilter) matches(task *model.Task) bool {
	if f.PermitID != "" && task.PermitID != f.PermitID {
		return false
	}
	if f.State != "" && task.State != f.State {
		return false
	}
	if f.Date != "" && task.Date != f.Date {
		return false
	}
	return true
}

// ListTasks returns matching checks sorted by identifier.
func (s *Store) ListTasks(filter TaskFilter) []*model.Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		if filter.matches(task) {
			out = append(out, task.Clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutActivity stores a public activity.
func (s *Store) PutActivity(activity *model.Activity) error {
	if activity == nil || activity.ID == "" {
		return errs.New(errs.CodeBadRequest, "put activity: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activities[activity.ID] = activity.Clone()
	return nil
}

// Activity returns a copy of one activity.
func (s *Store) Activity(id string) (*model.Activity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	activity, ok := s.activities[id]
	if !ok {
		return nil, errs.New(errs.CodeActivityNotFound, "activity %s", id)
	}
	return activity.Clone(), nil
}

// ListActivities returns the activities of a date, or of every date when date is
// empty, sorted by identifier.
func (s *Store) ListActivities(date string) []*model.Activity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Activity, 0, len(s.activities))
	for _, activity := range s.activities {
		if date != "" && activity.Date != date {
			continue
		}
		out = append(out, activity.Clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AppendLedger writes one line into the activity ledger.
func (s *Store) AppendLedger(entry model.LedgerEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ledger = append(s.ledger, entry)
}

// Ledger returns the ledger lines of one activity, or of every activity when
// activityID is empty, in the order they were written.
func (s *Store) Ledger(activityID string) []model.LedgerEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.LedgerEntry, 0, len(s.ledger))
	for _, entry := range s.ledger {
		if activityID != "" && entry.ActivityID != activityID {
			continue
		}
		out = append(out, entry)
	}
	return out
}
