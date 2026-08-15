// Package model holds the ecoday domain types.
//
// ecoday is the working ledger of a city environment bureau: the monitoring
// network that watches the air, the water and the soil, the discharge permits
// the bureau issues and checks, and the public activities it runs around the
// national ecology day on 15 August.
//
// 天蓝、地绿、水清三条线各有自己的监测点位与评价口径，法典施行之后排污许可与
// 现场核查的台账要能对得上，生态日活动的报名与签到也要留痕。
package model

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// DateLayout is the calendar date layout used across the whole service.
const DateLayout = "2006-01-02"

// Medium is the part of the environment a station watches.
type Medium string

// The three media the network covers.
const (
	MediumAir   Medium = "air"
	MediumWater Medium = "water"
	MediumSoil  Medium = "soil"
)

// Media returns every medium, in the order the bureau reports them.
func Media() []Medium {
	return []Medium{MediumAir, MediumWater, MediumSoil}
}

// KnownMedium reports whether value names a medium the network covers.
func KnownMedium(value Medium) bool {
	for _, medium := range Media() {
		if medium == value {
			return true
		}
	}
	return false
}

// MediumLabel renders the medium the way the board prints it.
func MediumLabel(medium Medium) string {
	switch medium {
	case MediumAir:
		return "天蓝"
	case MediumWater:
		return "水清"
	case MediumSoil:
		return "地绿"
	default:
		return string(medium)
	}
}

// StationState is whether a station is reporting.
type StationState string

// Station states.
const (
	StationOnline      StationState = "online"
	StationMaintenance StationState = "maintenance"
	StationRetired     StationState = "retired"
)

// Station is one monitoring point of the network.
type Station struct {
	ID string `json:"id"`
	// Name is the full name of the point, as the public notice prints it.
	Name   string       `json:"name"`
	Medium Medium       `json:"medium"`
	State  StationState `json:"state"`
	// District is the administrative district the point sits in.
	District string `json:"district"`
	// Indicators lists the indicator codes the point reports.
	Indicators []string `json:"indicators"`
}

// Reporting reports whether the station currently sends readings.
func (s Station) Reporting() bool {
	return s.State == StationOnline
}

// Clone copies the station value, including its indicator list.
func (s Station) Clone() Station {
	out := s
	if s.Indicators != nil {
		out.Indicators = make([]string, len(s.Indicators))
		copy(out.Indicators, s.Indicators)
	}
	return out
}

// Indicator is one thing the network measures.
type Indicator struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Medium Medium `json:"medium"`
	// Unit is how the value is reported, for example "µg/m³".
	Unit string `json:"unit"`
	// Decimals is how many decimal places the value is reported with.
	Decimals int `json:"decimals"`
}

// Reading is one measurement of one indicator at one station.
type Reading struct {
	ID        string `json:"id"`
	StationID string `json:"station_id"`
	Indicator string `json:"indicator"`
	Date      string `json:"date"`
	// Hour is the hour of the day the measurement belongs to, 0 to 23.
	Hour int `json:"hour"`
	// Value is the measured value in the unit of the indicator.
	Value float64 `json:"value"`
}

// Slot renders the hour the reading belongs to.
func (r Reading) Slot() string {
	return fmt.Sprintf("%s %02d:00", r.Date, r.Hour)
}

// Key identifies the slot a reading occupies, so a station cannot report the
// same indicator twice for the same hour.
func (r Reading) Key() string {
	return strings.Join([]string{r.StationID, r.Indicator, r.Date, fmt.Sprintf("%02d", r.Hour)}, "|")
}

// PermitState is where a discharge permit stands.
type PermitState string

// Permit states.
const (
	PermitActive    PermitState = "active"
	PermitSuspended PermitState = "suspended"
	PermitRevoked   PermitState = "revoked"
)

// Permit is one discharge permit the bureau issued.
type Permit struct {
	ID string `json:"id"`
	// Holder is the company the permit belongs to.
	Holder   string      `json:"holder"`
	District string      `json:"district"`
	State    PermitState `json:"state"`
	// ValidUntil is the last day the permit is good for.
	ValidUntil string `json:"valid_until"`
	// QuotaTons is how much the holder may discharge in the year, in tons.
	QuotaTons float64 `json:"quota_tons"`
	// UsedTons is how much of the quota is already reported.
	UsedTons float64 `json:"used_tons"`
}

// RemainingTons returns how much of the quota is left.
func (p Permit) RemainingTons() float64 {
	left := p.QuotaTons - p.UsedTons
	if left < 0 {
		return 0
	}
	return left
}

// Clone copies the permit value.
func (p *Permit) Clone() *Permit {
	if p == nil {
		return nil
	}
	out := *p
	return &out
}

// TaskState is where an on-site check stands.
type TaskState string

// Task states.
const (
	TaskOpen  TaskState = "open"
	TaskDone  TaskState = "done"
	TaskDrop  TaskState = "dropped"
	TaskStale TaskState = "stale"
)

// Task is one on-site check of one permit holder.
type Task struct {
	ID       string    `json:"id"`
	PermitID string    `json:"permit_id"`
	State    TaskState `json:"state"`
	// Date is the day the check is planned for.
	Date string `json:"date"`
	// Findings counts the problems the check wrote down.
	Findings int `json:"findings"`
	// Note carries what the inspector wrote down.
	Note string `json:"note,omitempty"`
}

// Open reports whether the check still has to be walked.
func (t Task) Open() bool {
	return t.State == TaskOpen
}

// Clone copies the task value.
func (t *Task) Clone() *Task {
	if t == nil {
		return nil
	}
	out := *t
	return &out
}

// ActivityState is where a public activity stands.
type ActivityState string

// Activity states.
const (
	ActivityPlanned  ActivityState = "planned"
	ActivitySettled  ActivityState = "settled"
	ActivityCanceled ActivityState = "canceled"
)

// Activity is one public activity around the national ecology day.
type Activity struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Date is the day the activity runs on.
	Date     string        `json:"date"`
	District string        `json:"district"`
	State    ActivityState `json:"state"`
	// Capacity is how many people may sign up.
	Capacity int `json:"capacity"`
	// SignedUp counts the people who signed up.
	SignedUp int `json:"signed_up"`
	// CheckedIn counts the people who actually turned up.
	CheckedIn int `json:"checked_in"`
	// Volunteers counts the volunteers who ran the activity.
	Volunteers int `json:"volunteers"`
	// Trees counts the trees the activity planted.
	Trees int `json:"trees"`
}

// Free returns how many places are still open.
func (a Activity) Free() int {
	left := a.Capacity - a.SignedUp
	if left < 0 {
		return 0
	}
	return left
}

// Clone copies the activity value.
func (a *Activity) Clone() *Activity {
	if a == nil {
		return nil
	}
	out := *a
	return &out
}

// LedgerEntry is one line of the activity ledger.
//
// The ledger is what the bureau keeps for the record, so its numbers have to be
// the ones the activity finished with, not the ones it started from.
type LedgerEntry struct {
	ActivityID string `json:"activity_id"`
	Title      string `json:"title"`
	Date       string `json:"date"`
	CheckedIn  int    `json:"checked_in"`
	Volunteers int    `json:"volunteers"`
	Trees      int    `json:"trees"`
	// Outcome says how the settlement went.
	Outcome string `json:"outcome"`
}

// ParseDate parses a calendar date in the service wide layout.
func ParseDate(value string) (time.Time, error) {
	return time.Parse(DateLayout, value)
}

// FormatDate renders a calendar date in the service wide layout.
func FormatDate(t time.Time) string {
	return t.Format(DateLayout)
}

// Round renders a value with the given number of decimal places.
func Round(value float64, decimals int) string {
	if decimals < 0 {
		decimals = 0
	}
	return fmt.Sprintf("%.*f", decimals, value)
}

// SortReadings orders readings by date, hour, station and indicator, in place.
func SortReadings(readings []Reading) {
	sort.Slice(readings, func(i, j int) bool {
		if readings[i].Date != readings[j].Date {
			return readings[i].Date < readings[j].Date
		}
		if readings[i].Hour != readings[j].Hour {
			return readings[i].Hour < readings[j].Hour
		}
		if readings[i].StationID != readings[j].StationID {
			return readings[i].StationID < readings[j].StationID
		}
		return readings[i].Indicator < readings[j].Indicator
	})
}
