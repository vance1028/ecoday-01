// This file holds the shapes the HTTP layer hands out.
//
// A view is a plain struct with json tags, so every response is an object with
// every one of its fields.
package api

import (
	"ecoday/internal/model"
	"ecoday/internal/notice"
	"ecoday/internal/report"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// noticeWidth is how wide a notice board is by default, in characters.
const noticeWidth = 8

// StationView is the shape the API hands out for one monitoring point.
type StationView struct {
	ID     string             `json:"id"`
	Name   string             `json:"name"`
	Medium model.Medium       `json:"medium"`
	State  model.StationState `json:"state"`
	// MediumLabel is 天蓝, 水清 or 地绿.
	MediumLabel string   `json:"medium_label"`
	District    string   `json:"district"`
	Indicators  []string `json:"indicators"`
	// Reporting reports whether the point currently sends readings.
	Reporting bool `json:"reporting"`
	// Label is the shortened name a notice board shows.
	Label string `json:"label"`
	// LabelWidth is the length of the label in characters.
	LabelWidth int `json:"label_width"`
	// NameWidth is the length of the full name in characters.
	NameWidth int `json:"name_width"`
	// Readings counts the readings the point has on the books.
	Readings int `json:"readings"`
}

// stationView builds the view of one monitoring point.
func (s *Server) stationView(station model.Station) StationView {
	indicators := make([]string, len(station.Indicators))
	copy(indicators, station.Indicators)
	label := notice.Short(station.Name, noticeWidth)
	return StationView{
		ID:          station.ID,
		Name:        station.Name,
		Medium:      station.Medium,
		State:       station.State,
		MediumLabel: model.MediumLabel(station.Medium),
		District:    station.District,
		Indicators:  indicators,
		Reporting:   station.Reporting(),
		Label:       label,
		LabelWidth:  notice.Width(label),
		NameWidth:   notice.Width(station.Name),
		Readings:    len(s.deps.Store.ListReadings(store.ReadingFilter{StationID: station.ID})),
	}
}

// LimitView is the shape the API hands out for one indicator scale.
type LimitView struct {
	Indicator string          `json:"indicator"`
	Medium    model.Medium    `json:"medium"`
	Bands     []standard.Band `json:"bands"`
	// Threshold is the value the indicator must stay at or below.
	Threshold float64 `json:"threshold"`
}

// limitView builds the view of one indicator scale.
func limitView(limit standard.Limit) LimitView {
	bands := make([]standard.Band, len(limit.Bands))
	copy(bands, limit.Bands)
	return LimitView{
		Indicator: limit.Indicator,
		Medium:    limit.Medium,
		Bands:     bands,
		Threshold: limit.Threshold(),
	}
}

// ActivityView is the shape the API hands out for one activity.
type ActivityView struct {
	ID         string              `json:"id"`
	Title      string              `json:"title"`
	Date       string              `json:"date"`
	District   string              `json:"district"`
	State      model.ActivityState `json:"state"`
	Capacity   int                 `json:"capacity"`
	SignedUp   int                 `json:"signed_up"`
	CheckedIn  int                 `json:"checked_in"`
	Volunteers int                 `json:"volunteers"`
	Trees      int                 `json:"trees"`
	// Free is how many places are still open.
	Free int `json:"free"`
	// Turnout is the share of the list that turned up, in whole percent.
	Turnout int `json:"turnout"`
}

// activityView builds the view of one activity.
func activityView(activity *model.Activity) ActivityView {
	turnout := 0
	if activity.SignedUp > 0 {
		turnout = activity.CheckedIn * 100 / activity.SignedUp
	}
	return ActivityView{
		ID:         activity.ID,
		Title:      activity.Title,
		Date:       activity.Date,
		District:   activity.District,
		State:      activity.State,
		Capacity:   activity.Capacity,
		SignedUp:   activity.SignedUp,
		CheckedIn:  activity.CheckedIn,
		Volunteers: activity.Volunteers,
		Trees:      activity.Trees,
		Free:       activity.Free(),
		Turnout:    turnout,
	}
}

// OverviewView is the shape the API hands out for the dashboard front page.
type OverviewView struct {
	Date              string `json:"date"`
	Stations          int    `json:"stations"`
	OnlineStations    int    `json:"online_stations"`
	BoardStations     int    `json:"board_stations"`
	Indicators        int    `json:"indicators"`
	Readings          int    `json:"readings"`
	Permits           int    `json:"permits"`
	ActivePermits     int    `json:"active_permits"`
	Tasks             int    `json:"tasks"`
	OpenTasks         int    `json:"open_tasks"`
	Findings          int    `json:"findings"`
	Activities        int    `json:"activities"`
	CheckedIn         int    `json:"checked_in"`
	Trees             int    `json:"trees"`
	CompliantStations int    `json:"compliant_stations"`
	OverHours         int    `json:"over_hours"`
	// Rate is the share of the points on the boards that met the standard.
	Rate int `json:"rate"`
}

// overviewView builds the view of the dashboard front page.
func overviewView(overview report.Overview) OverviewView {
	return OverviewView{
		Date:              overview.Date,
		Stations:          overview.Stations,
		OnlineStations:    overview.OnlineStations,
		BoardStations:     overview.BoardStations,
		Indicators:        overview.Indicators,
		Readings:          overview.Readings,
		Permits:           overview.Permits,
		ActivePermits:     overview.ActivePermits,
		Tasks:             overview.Tasks,
		OpenTasks:         overview.OpenTasks,
		Findings:          overview.Findings,
		Activities:        overview.Activities,
		CheckedIn:         overview.CheckedIn,
		Trees:             overview.Trees,
		CompliantStations: overview.CompliantStations,
		OverHours:         overview.OverHours,
		Rate:              overview.Rate(),
	}
}
