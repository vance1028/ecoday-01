// Package api exposes the ecoday use cases over HTTP.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"ecoday/internal/board"
	"ecoday/internal/campaign"
	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/notice"
	"ecoday/internal/patrol"
	"ecoday/internal/report"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// Deps are the services the HTTP layer talks to.
type Deps struct {
	Store    *store.Store
	Table    *standard.Table
	Monitor  *monitor.Service
	Board    *board.Service
	Campaign *campaign.Service
	Report   *report.Service
	Patrol   *patrol.Runner
	// Today is the day the service reports on by default.
	Today  string
	Logger *log.Logger
}

// Server is the ecoday HTTP handler.
type Server struct {
	deps Deps
	mux  *http.ServeMux
}

// NewServer wires the routes.
func NewServer(deps Deps) *Server {
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler and turns panics into 500 responses.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			if s.deps.Logger != nil {
				s.deps.Logger.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, rec)
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"code":   string(errs.CodeBusy),
				"detail": "internal error",
			})
		}
	}()
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)

	s.mux.HandleFunc("GET /api/stations", s.listStations)
	s.mux.HandleFunc("GET /api/stations/{id}", s.station)
	s.mux.HandleFunc("GET /api/stations/{id}/daily", s.daily)
	s.mux.HandleFunc("GET /api/indicators", s.listIndicators)
	s.mux.HandleFunc("GET /api/limits", s.listLimits)

	s.mux.HandleFunc("GET /api/readings", s.listReadings)
	s.mux.HandleFunc("POST /api/readings", s.acceptReading)
	s.mux.HandleFunc("POST /api/readings/batch", s.acceptBatch)
	s.mux.HandleFunc("DELETE /api/readings/{id}", s.dropReading)
	s.mux.HandleFunc("GET /api/readings/{id}/verdict", s.verdict)
	s.mux.HandleFunc("GET /api/readings/{id}/check", s.check)
	s.mux.HandleFunc("GET /api/exceedances", s.exceedances)

	s.mux.HandleFunc("GET /api/boards", s.boards)
	s.mux.HandleFunc("GET /api/boards/{medium}", s.oneBoard)
	s.mux.HandleFunc("GET /api/boards/{medium}/notice", s.boardNotice)

	s.mux.HandleFunc("GET /api/permits", s.listPermits)
	s.mux.HandleFunc("GET /api/tasks", s.listTasks)
	s.mux.HandleFunc("POST /api/tasks/walk", s.walk)

	s.mux.HandleFunc("GET /api/activities", s.listActivities)
	s.mux.HandleFunc("GET /api/activities/{id}", s.activity)
	s.mux.HandleFunc("POST /api/activities/{id}/signup", s.signUp)
	s.mux.HandleFunc("POST /api/activities/{id}/checkin", s.checkIn)
	s.mux.HandleFunc("POST /api/activities/{id}/settle", s.settle)
	s.mux.HandleFunc("POST /api/activities/{id}/cancel", s.cancel)
	s.mux.HandleFunc("GET /api/ledger", s.ledger)

	s.mux.HandleFunc("GET /api/report/overview", s.overview)
	s.mux.HandleFunc("GET /api/report/media", s.media)
	s.mux.HandleFunc("GET /api/report/districts", s.districts)
	s.mux.HandleFunc("GET /api/report/permits", s.permitRows)
	s.mux.HandleFunc("GET /api/report/campaign", s.campaignTotals)
}

// day returns the day a request reports on.
func (s *Server) day(r *http.Request) string {
	if date := r.URL.Query().Get("date"); date != "" {
		return date
	}
	return s.deps.Today
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"today":          s.deps.Today,
		"eco_day":        s.deps.Today,
		"code_effective": true,
	})
}

func (s *Server) listStations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	stations := s.deps.Store.ListStations(store.StationFilter{
		Medium:   model.Medium(q.Get("medium")),
		State:    model.StationState(q.Get("state")),
		District: q.Get("district"),
	})
	items := make([]StationView, 0, len(stations))
	for _, station := range stations {
		items = append(items, s.stationView(station))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) station(w http.ResponseWriter, r *http.Request) {
	station, err := s.deps.Store.Station(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.stationView(station))
}

func (s *Server) daily(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	indicator := q.Get("indicator")
	if indicator == "" {
		writeError(w, errs.New(errs.CodeBadRequest, "daily: indicator is required"))
		return
	}
	average, err := s.deps.Monitor.Daily(r.PathValue("id"), indicator, s.day(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"station_id":  average.StationID,
		"indicator":   average.Indicator,
		"date":        average.Date,
		"hours":       average.Hours,
		"value":       average.Value,
		"grade":       average.Grade,
		"grade_label": average.GradeLabel,
		"compliant":   average.Compliant,
		"complete":    average.Complete(),
	})
}

func (s *Server) listIndicators(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Store.ListIndicators()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listLimits(w http.ResponseWriter, _ *http.Request) {
	codes := s.deps.Table.Indicators()
	items := make([]LimitView, 0, len(codes))
	for _, code := range codes {
		limit, err := s.deps.Table.Limit(code)
		if err != nil {
			continue
		}
		items = append(items, limitView(limit))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listReadings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	readings := s.deps.Monitor.Readings(store.ReadingFilter{
		StationID: q.Get("station_id"),
		Indicator: q.Get("indicator"),
		Date:      q.Get("date"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": readings, "count": len(readings)})
}

func (s *Server) acceptReading(w http.ResponseWriter, r *http.Request) {
	var req monitor.Submission
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	reading, err := s.deps.Monitor.Accept(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, reading)
}

func (s *Server) acceptBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Readings []monitor.Submission `json:"readings"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result := s.deps.Monitor.AcceptBatch(req.Readings)
	status := http.StatusOK
	if result.Refused > 0 {
		status = http.StatusMultiStatus
	}
	writeJSON(w, status, result)
}

func (s *Server) dropReading(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Monitor.Drop(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"dropped": r.PathValue("id")})
}

func (s *Server) verdict(w http.ResponseWriter, r *http.Request) {
	verdict, err := s.deps.Monitor.Judge(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, verdict)
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Monitor.Check(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reading_id": r.PathValue("id"),
		"compliant":  true,
	})
}

func (s *Server) exceedances(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items := s.deps.Monitor.Exceedances(store.ReadingFilter{
		StationID: q.Get("station_id"),
		Indicator: q.Get("indicator"),
		Date:      s.day(r),
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) boards(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Board.All(s.day(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) oneBoard(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Board.Build(model.Medium(r.PathValue("medium")), s.day(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, one)
}

func (s *Server) boardNotice(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Board.Build(model.Medium(r.PathValue("medium")), s.day(r))
	if err != nil {
		writeError(w, err)
		return
	}
	width := noticeWidth
	if raw := r.URL.Query().Get("width"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value > 0 {
			width = value
		}
	}
	lines := make([]notice.Line, 0, len(one.Rows))
	for _, row := range one.Rows {
		value := row.AverageLabel
		if value == "" {
			value = "无数据"
		}
		lines = append(lines, notice.Compose(row.Name, value, width))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"medium":       one.Medium,
		"medium_label": one.MediumLabel,
		"date":         one.Date,
		"width":        width,
		"items":        lines,
		"count":        len(lines),
	})
}

func (s *Server) listPermits(w http.ResponseWriter, r *http.Request) {
	items := s.deps.Store.ListPermits(r.URL.Query().Get("district"))
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items := s.deps.Store.ListTasks(store.TaskFilter{
		PermitID: q.Get("permit_id"),
		State:    model.TaskState(q.Get("state")),
		Date:     q.Get("date"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) walk(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PermitID string `json:"permit_id"`
		Date     string `json:"date"`
		// TimeoutMs bounds the whole round; zero means the request context decides.
		TimeoutMs int `json:"timeout_ms"`
	}
	if r.ContentLength > 0 {
		if err := decode(r, &req); err != nil {
			writeError(w, err)
			return
		}
	}
	if s.deps.Patrol == nil {
		writeError(w, errs.New(errs.CodeBadRequest, "walk: no patrol runner wired"))
		return
	}

	ctx := r.Context()
	if req.TimeoutMs > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutMs)*time.Millisecond)
		defer cancel()
	}

	summary, err := s.deps.Patrol.Walk(ctx, store.TaskFilter{
		PermitID: req.PermitID,
		State:    model.TaskOpen,
		Date:     req.Date,
	})
	if err == nil {
		writeJSON(w, http.StatusOK, summary)
		return
	}
	writeJSON(w, http.StatusMultiStatus, map[string]any{
		"total":    summary.Total,
		"walked":   summary.Walked,
		"skipped":  summary.Skipped,
		"failed":   summary.Failed,
		"findings": summary.Findings,
		"stopped":  summary.Stopped,
		"reason":   summary.Reason,
		"results":  summary.Results,
		"code":     string(errs.CodeOf(err)),
		"detail":   err.Error(),
	})
}

func (s *Server) listActivities(w http.ResponseWriter, r *http.Request) {
	items := s.deps.Campaign.Boards(s.day(r))
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	activity, err := s.deps.Store.Activity(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, activityView(activity))
}

func (s *Server) signUp(w http.ResponseWriter, r *http.Request) {
	people, err := peopleOf(r)
	if err != nil {
		writeError(w, err)
		return
	}
	activity, err := s.deps.Campaign.SignUp(r.PathValue("id"), people)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, activityView(activity))
}

func (s *Server) checkIn(w http.ResponseWriter, r *http.Request) {
	people, err := peopleOf(r)
	if err != nil {
		writeError(w, err)
		return
	}
	activity, err := s.deps.Campaign.CheckIn(r.PathValue("id"), people)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, activityView(activity))
}

func (s *Server) settle(w http.ResponseWriter, r *http.Request) {
	settlement, err := s.deps.Campaign.Settle(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settlement)
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	activity, err := s.deps.Campaign.Cancel(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, activityView(activity))
}

func (s *Server) ledger(w http.ResponseWriter, r *http.Request) {
	items := s.deps.Campaign.Ledger(r.URL.Query().Get("activity_id"))
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	overview, err := s.deps.Report.Overview(s.day(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, overviewView(overview))
}

func (s *Server) media(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Report.Media(s.day(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) districts(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Report.Districts(s.day(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) permitRows(w http.ResponseWriter, r *http.Request) {
	items := s.deps.Report.Permits(r.URL.Query().Get("district"))
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) campaignTotals(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.deps.Report.Campaign(s.day(r)))
}

func peopleOf(r *http.Request) (int, error) {
	var req struct {
		People int `json:"people"`
	}
	if err := decode(r, &req); err != nil {
		return 0, err
	}
	return req.People, nil
}

func decode(r *http.Request, target any) error {
	if r.Body == nil {
		return errs.New(errs.CodeBadRequest, "decode body: empty body")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return errs.New(errs.CodeBadRequest, "decode body: %v", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, StatusFor(err), map[string]string{
		"code":   string(errs.CodeOf(err)),
		"detail": err.Error(),
	})
}

// StatusFor maps a failure onto an HTTP status code.
//
// The mapping classifies the failure with errors.Is against the failures of
// package errs, so a failure keeps its status however deeply it is wrapped.
func StatusFor(err error) int {
	switch {
	case err == nil:
		return http.StatusOK

	case errors.Is(err, errs.StationNotFound),
		errors.Is(err, errs.ReadingNotFound),
		errors.Is(err, errs.PermitNotFound),
		errors.Is(err, errs.TaskNotFound),
		errors.Is(err, errs.ActivityNotFound),
		errors.Is(err, errs.IndicatorUnknown),
		errors.Is(err, errs.LimitMissing):
		return http.StatusNotFound

	case errors.Is(err, errs.ReadingDuplicate):
		return http.StatusConflict

	case errors.Is(err, errs.LimitExceeded),
		errors.Is(err, errs.StationOffline),
		errors.Is(err, errs.PermitExpired),
		errors.Is(err, errs.PermitOverload),
		errors.Is(err, errs.TaskClosed),
		errors.Is(err, errs.ActivityFull),
		errors.Is(err, errs.ActivityClosed),
		errors.Is(err, errs.NameTooLong),
		errors.Is(err, errs.ReadingInvalid):
		return http.StatusUnprocessableEntity

	case errors.Is(err, errs.Deadline), errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	case errors.Is(err, errs.BadRequest):
		return http.StatusBadRequest
	case errors.Is(err, errs.Busy):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
