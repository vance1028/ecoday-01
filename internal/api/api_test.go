package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"ecoday/internal/api"
	"ecoday/internal/errs"
	"ecoday/internal/seed"
)

func TestHealth(t *testing.T) {
	server, _ := newServer(t)
	var body struct {
		Status        string `json:"status"`
		Today         string `json:"today"`
		CodeEffective bool   `json:"code_effective"`
	}
	getJSON(t, server, "/healthz", &body)
	if body.Status != "ok" {
		t.Errorf("status = %q", body.Status)
	}
	if body.Today != seed.EcoDay {
		t.Errorf("today = %q, want the ecology day", body.Today)
	}
	if !body.CodeEffective {
		t.Error("the environment code should be in effect")
	}
}

func TestListStations(t *testing.T) {
	server, _ := newServer(t)
	var body listBody
	getJSON(t, server, "/api/stations", &body)
	if body.Count != 10 {
		t.Fatalf("count = %d, want 10", body.Count)
	}
	for path, want := range map[string]int{
		"/api/stations?medium=air":                           4,
		"/api/stations?medium=water":                         3,
		"/api/stations?medium=soil":                          3,
		"/api/stations?state=online":                         8,
		"/api/stations?state=maintenance":                    1,
		"/api/stations?state=retired":                        1,
		"/api/stations?district=%E5%9F%8E%E4%B8%9C%E5%8C%BA": 3,
		"/api/stations?medium=air&state=online":              3,
		"/api/stations?district=nowhere":                     0,
	} {
		getJSON(t, server, path, &body)
		if body.Count != want {
			t.Errorf("GET %s answered %d point(s), want %d", path, body.Count, want)
		}
	}
}

func TestStationView(t *testing.T) {
	server, _ := newServer(t)
	var view api.StationView
	getJSON(t, server, "/api/stations/ST-AIR02", &view)
	if view.ID != "ST-AIR02" || view.Name != "湿地公园空气自动监测站" {
		t.Fatalf("view = %+v", view)
	}
	if view.MediumLabel != "天蓝" || !view.Reporting {
		t.Errorf("view = %+v", view)
	}
	if view.NameWidth != 11 {
		t.Errorf("NameWidth = %d, want 11 characters", view.NameWidth)
	}
	if view.LabelWidth != 8 || view.Label == view.Name {
		t.Errorf("the label was not cut down: %+v", view)
	}
	if view.Readings != 24 {
		t.Errorf("Readings = %d, want 24", view.Readings)
	}
	if len(view.Indicators) != 2 {
		t.Errorf("Indicators = %v", view.Indicators)
	}

	rec := do(t, server, http.MethodGet, "/api/stations/ST-NOPE", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown point answered %d", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != string(errs.CodeStationNotFound) {
		t.Errorf("code = %q", got)
	}
}

func TestDailyEndpoint(t *testing.T) {
	server, _ := newServer(t)
	var body struct {
		StationID  string  `json:"station_id"`
		Hours      int     `json:"hours"`
		Value      float64 `json:"value"`
		GradeLabel string  `json:"grade_label"`
		Compliant  bool    `json:"compliant"`
		Complete   bool    `json:"complete"`
	}
	getJSON(t, server, "/api/stations/ST-AIR01/daily?indicator=PM25", &body)
	if body.StationID != "ST-AIR01" || body.Hours != 24 {
		t.Fatalf("body = %+v", body)
	}
	if body.Value != 67 || body.GradeLabel != "良" || !body.Compliant || !body.Complete {
		t.Fatalf("body = %+v", body)
	}

	getJSON(t, server, "/api/stations/ST-SOL01/daily?indicator=PBSOIL", &body)
	if body.Hours != 4 || body.Complete {
		t.Fatalf("a point that reported four hours = %+v", body)
	}

	if rec := do(t, server, http.MethodGet, "/api/stations/ST-AIR01/daily", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a request without an indicator answered %d", rec.Code)
	}
	if rec := do(t, server, http.MethodGet,
		"/api/stations/ST-AIR01/daily?indicator=NO2", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an indicator with no readings answered %d", rec.Code)
	}
}

func TestListIndicatorsAndLimits(t *testing.T) {
	server, _ := newServer(t)
	var body listBody
	getJSON(t, server, "/api/indicators", &body)
	if body.Count != 8 {
		t.Errorf("indicators = %d, want 8", body.Count)
	}

	var limits struct {
		Count int             `json:"count"`
		Items []api.LimitView `json:"items"`
	}
	getJSON(t, server, "/api/limits", &limits)
	if limits.Count != 8 {
		t.Fatalf("limits = %d, want 8", limits.Count)
	}
	for _, limit := range limits.Items {
		if len(limit.Bands) != 5 {
			t.Errorf("%s has %d band(s), want 5", limit.Indicator, len(limit.Bands))
		}
		if limit.Threshold <= 0 {
			t.Errorf("%s has a threshold of %v", limit.Indicator, limit.Threshold)
		}
	}
}

func TestListReadings(t *testing.T) {
	server, _ := newServer(t)
	var body listBody
	getJSON(t, server, "/api/readings", &body)
	if body.Count != 223 {
		t.Errorf("readings = %d, want 223", body.Count)
	}
	for path, want := range map[string]int{
		"/api/readings?date=2026-08-15":                  199,
		"/api/readings?date=2026-08-14":                  24,
		"/api/readings?station_id=ST-AIR01":              72,
		"/api/readings?indicator=PBSOIL":                 7,
		"/api/readings?station_id=ST-AIR01&indicator=O3": 24,
		"/api/readings?station_id=ST-NOPE":               0,
	} {
		getJSON(t, server, path, &body)
		if body.Count != want {
			t.Errorf("GET %s answered %d reading(s), want %d", path, body.Count, want)
		}
	}
}

func TestAcceptReading(t *testing.T) {
	server, _ := newServer(t)
	rec := do(t, server, http.MethodPost, "/api/readings",
		`{"station_id":"ST-AIR01","indicator":"NO2","date":"2026-08-15","hour":1,"value":36}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST answered %d: %s", rec.Code, rec.Body.String())
	}
	var reading struct {
		ID    string  `json:"id"`
		Value float64 `json:"value"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reading); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if reading.ID == "" || reading.Value != 36 {
		t.Fatalf("reading = %+v", reading)
	}
}

func TestAcceptReadingRefusals(t *testing.T) {
	cases := []struct {
		name string
		body string
		code int
	}{
		{"broken json", `{`, http.StatusBadRequest},
		{"unknown field", `{"station_id":"ST-AIR01","nope":1}`, http.StatusBadRequest},
		{
			"unknown point",
			`{"station_id":"ST-NOPE","indicator":"NO2","date":"2026-08-15","hour":1,"value":1}`,
			http.StatusNotFound,
		},
		{
			"point under maintenance",
			`{"station_id":"ST-AIR04","indicator":"PM25","date":"2026-08-15","hour":1,"value":1}`,
			http.StatusUnprocessableEntity,
		},
		{
			"slot already filled",
			`{"station_id":"ST-AIR01","indicator":"PM25","date":"2026-08-15","hour":8,"value":1}`,
			http.StatusConflict,
		},
		{
			"hour outside the day",
			`{"station_id":"ST-AIR01","indicator":"NO2","date":"2026-08-15","hour":24,"value":1}`,
			http.StatusUnprocessableEntity,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, _ := newServer(t)
			rec := do(t, server, http.MethodPost, "/api/readings", tc.body)
			if rec.Code != tc.code {
				t.Fatalf("answered %d, want %d: %s", rec.Code, tc.code, rec.Body.String())
			}
			if got := decodeError(t, rec).Code; got == "" {
				t.Error("the failure carries no code")
			}
		})
	}
}

func TestAcceptBatch(t *testing.T) {
	server, _ := newServer(t)
	rec := do(t, server, http.MethodPost, "/api/readings/batch", `{"readings":[
		{"station_id":"ST-AIR01","indicator":"NO2","date":"2026-08-15","hour":1,"value":30},
		{"station_id":"ST-NOPE","indicator":"NO2","date":"2026-08-15","hour":1,"value":30}]}`)
	if rec.Code != http.StatusMultiStatus {
		t.Fatalf("a partly refused batch answered %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Submitted int `json:"submitted"`
		Stored    int `json:"stored"`
		Refused   int `json:"refused"`
		Outcomes  []struct {
			ReadingID string `json:"reading_id"`
			Code      string `json:"code"`
		} `json:"outcomes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if body.Submitted != 2 || body.Stored != 1 || body.Refused != 1 {
		t.Fatalf("body = %+v", body)
	}
	if body.Outcomes[0].ReadingID == "" {
		t.Error("the first submission should have been stored")
	}
	if body.Outcomes[1].Code != string(errs.CodeStationNotFound) {
		t.Errorf("outcome 1 carries %q", body.Outcomes[1].Code)
	}
}

func TestAcceptBatchOfWhatWorks(t *testing.T) {
	server, _ := newServer(t)
	rec := do(t, server, http.MethodPost, "/api/readings/batch", `{"readings":[
		{"station_id":"ST-AIR01","indicator":"NO2","date":"2026-08-15","hour":1,"value":30}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("a batch that worked answered %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDropReading(t *testing.T) {
	server, st := newServer(t)
	readings := st.ListReadings(storeFilterOf("ST-AIR01", "PM25"))
	if len(readings) == 0 {
		t.Fatal("the point reported nothing")
	}
	id := readings[0].ID
	if rec := do(t, server, http.MethodDelete, "/api/readings/"+id, ""); rec.Code != http.StatusOK {
		t.Fatalf("DELETE answered %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, server, http.MethodDelete, "/api/readings/"+id, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("dropping twice answered %d", rec.Code)
	}
}

func TestVerdictAndCheckEndpoints(t *testing.T) {
	server, st := newServer(t)
	var compliant, exceeding string
	for _, reading := range st.ListReadings(storeFilterOf("ST-AIR01", "PM25")) {
		switch reading.Hour {
		case 0:
			compliant = reading.ID
		case 8:
			exceeding = reading.ID
		}
	}
	if compliant == "" || exceeding == "" {
		t.Fatal("the seeded hours were not found")
	}

	var verdict struct {
		Grade      string  `json:"grade"`
		Compliant  bool    `json:"compliant"`
		Threshold  float64 `json:"threshold"`
		GradeLabel string  `json:"grade_label"`
	}
	getJSON(t, server, "/api/readings/"+compliant+"/verdict", &verdict)
	if !verdict.Compliant || verdict.GradeLabel != "良" {
		t.Fatalf("the compliant hour = %+v", verdict)
	}
	getJSON(t, server, "/api/readings/"+exceeding+"/verdict", &verdict)
	if verdict.Compliant || verdict.GradeLabel != "中度超标" {
		t.Fatalf("the exceeding hour = %+v", verdict)
	}

	// The check endpoint answers 200 for a compliant hour and 422 for a bad one.
	var check struct {
		ReadingID string `json:"reading_id"`
		Compliant bool   `json:"compliant"`
	}
	getJSON(t, server, "/api/readings/"+compliant+"/check", &check)
	if !check.Compliant || check.ReadingID != compliant {
		t.Fatalf("check = %+v", check)
	}

	rec := do(t, server, http.MethodGet, "/api/readings/"+exceeding+"/check", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("the check of an exceeding hour answered %d: %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != string(errs.CodeLimitExceeded) {
		t.Errorf("code = %q, want %q", got, errs.CodeLimitExceeded)
	}
	if rec := do(t, server, http.MethodGet, "/api/readings/RD-999999/check", ""); rec.Code != http.StatusNotFound {
		t.Errorf("the check of an unknown reading answered %d", rec.Code)
	}
}

func TestExceedancesEndpoint(t *testing.T) {
	server, _ := newServer(t)
	var body listBody
	getJSON(t, server, "/api/exceedances", &body)
	if body.Count != 39 {
		t.Errorf("the ecology day holds %d exceeding hour(s), want 39", body.Count)
	}
	getJSON(t, server, "/api/exceedances?station_id=ST-AIR01", &body)
	if body.Count != 4 {
		t.Errorf("ST-AIR01 holds %d exceeding hour(s), want 4", body.Count)
	}
	getJSON(t, server, "/api/exceedances?date=2026-08-14", &body)
	if body.Count != 0 {
		t.Errorf("the day before holds %d exceeding hour(s), want 0", body.Count)
	}
}

func TestBoardEndpoints(t *testing.T) {
	server, _ := newServer(t)
	var body listBody
	getJSON(t, server, "/api/boards", &body)
	if body.Count != 3 {
		t.Fatalf("boards = %d, want 3", body.Count)
	}

	var one struct {
		Medium            string `json:"medium"`
		MediumLabel       string `json:"medium_label"`
		Indicator         string `json:"indicator"`
		Stations          int    `json:"stations"`
		CompliantStations int    `json:"compliant_stations"`
		OverHours         int    `json:"over_hours"`
		Rows              []struct {
			StationID string `json:"station_id"`
			OverHours []int  `json:"over_hours"`
		} `json:"rows"`
	}
	getJSON(t, server, "/api/boards/air", &one)
	if one.MediumLabel != "天蓝" || one.Indicator != "PM25" {
		t.Fatalf("board = %+v", one)
	}
	if one.Stations != 4 || one.CompliantStations != 2 || one.OverHours != 8 {
		t.Fatalf("board = %+v", one)
	}
	if len(one.Rows) != 4 {
		t.Fatalf("the board holds %d row(s), want 4", len(one.Rows))
	}
	if one.Rows[0].StationID != "ST-AIR01" {
		t.Fatalf("the first row is %s", one.Rows[0].StationID)
	}
	want := []int{8, 9, 20}
	if len(one.Rows[0].OverHours) != len(want) {
		t.Fatalf("ST-AIR01 carries %v, want %v", one.Rows[0].OverHours, want)
	}
	for i := range want {
		if one.Rows[0].OverHours[i] != want[i] {
			t.Fatalf("ST-AIR01 carries %v, want %v", one.Rows[0].OverHours, want)
		}
	}

	if rec := do(t, server, http.MethodGet, "/api/boards/noise", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown medium answered %d", rec.Code)
	}
	if rec := do(t, server, http.MethodGet, "/api/boards?date=nope", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a broken date answered %d", rec.Code)
	}
}

func TestBoardNoticeEndpoint(t *testing.T) {
	server, _ := newServer(t)
	var body struct {
		MediumLabel string `json:"medium_label"`
		Width       int    `json:"width"`
		Count       int    `json:"count"`
		Items       []struct {
			Label     string `json:"label"`
			Width     int    `json:"width"`
			Full      string `json:"full"`
			Shortened bool   `json:"shortened"`
			Value     string `json:"value"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/boards/air/notice", &body)
	if body.MediumLabel != "天蓝" || body.Width != 8 || body.Count != 4 {
		t.Fatalf("body = %+v", body)
	}
	for _, item := range body.Items {
		if item.Width > body.Width {
			t.Errorf("%q is %d character(s) wide, want at most %d", item.Label, item.Width, body.Width)
		}
		if item.Full == "" || item.Value == "" {
			t.Errorf("item = %+v", item)
		}
		if !item.Shortened && item.Label != item.Full {
			t.Errorf("item = %+v", item)
		}
	}

	getJSON(t, server, "/api/boards/water/notice?width=20", &body)
	if body.Width != 20 {
		t.Errorf("Width = %d, want 20", body.Width)
	}
	for _, item := range body.Items {
		if item.Shortened {
			t.Errorf("%q was cut even though the board is 20 characters wide", item.Full)
		}
	}
}

func TestPermitAndTaskEndpoints(t *testing.T) {
	server, _ := newServer(t)
	var body listBody
	getJSON(t, server, "/api/permits", &body)
	if body.Count != 5 {
		t.Errorf("permits = %d, want 5", body.Count)
	}
	getJSON(t, server, "/api/tasks", &body)
	if body.Count != 6 {
		t.Errorf("tasks = %d, want 6", body.Count)
	}
	getJSON(t, server, "/api/tasks?state=open", &body)
	if body.Count != 4 {
		t.Errorf("open tasks = %d, want 4", body.Count)
	}
	getJSON(t, server, "/api/tasks?permit_id=PM-2026-001", &body)
	if body.Count != 2 {
		t.Errorf("PM-2026-001 holds %d task(s), want 2", body.Count)
	}
}

func TestWalkEndpoint(t *testing.T) {
	server, _ := newServer(t)
	rec := do(t, server, http.MethodPost, "/api/tasks/walk", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST answered %d: %s", rec.Code, rec.Body.String())
	}
	var summary struct {
		Total    int  `json:"total"`
		Walked   int  `json:"walked"`
		Skipped  int  `json:"skipped"`
		Findings int  `json:"findings"`
		Stopped  bool `json:"stopped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if summary.Total != 4 || summary.Walked != 4 || summary.Skipped != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	// PM-2026-001 is at 80%, PM-2026-003 at 98%, the other two well under half.
	if summary.Findings != 3 {
		t.Errorf("Findings = %d, want 3", summary.Findings)
	}
	if summary.Stopped {
		t.Error("Stopped = true on a round that went through")
	}
}

func TestWalkEndpointOfOnePermit(t *testing.T) {
	server, _ := newServer(t)
	rec := do(t, server, http.MethodPost, "/api/tasks/walk", `{"permit_id":"PM-2026-003"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST answered %d: %s", rec.Code, rec.Body.String())
	}
	var summary struct {
		Total    int `json:"total"`
		Findings int `json:"findings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if summary.Total != 1 || summary.Findings != 2 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestActivityEndpoints(t *testing.T) {
	server, _ := newServer(t)
	var body listBody
	getJSON(t, server, "/api/activities", &body)
	if body.Count != 5 {
		t.Errorf("activities = %d, want 5", body.Count)
	}

	var view api.ActivityView
	getJSON(t, server, "/api/activities/AC-2026-01", &view)
	if view.Title != "全国生态日主题科普展" {
		t.Fatalf("view = %+v", view)
	}
	if view.SignedUp != 240 || view.CheckedIn != 216 || view.Free != 60 || view.Turnout != 90 {
		t.Fatalf("view = %+v", view)
	}
	if rec := do(t, server, http.MethodGet, "/api/activities/AC-NOPE", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown activity answered %d", rec.Code)
	}
}

func TestSignUpAndCheckInEndpoints(t *testing.T) {
	server, _ := newServer(t)
	rec := do(t, server, http.MethodPost, "/api/activities/AC-2026-01/signup", `{"people":30}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST answered %d: %s", rec.Code, rec.Body.String())
	}
	var view api.ActivityView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if view.SignedUp != 270 {
		t.Fatalf("SignedUp = %d, want 270", view.SignedUp)
	}

	rec = do(t, server, http.MethodPost, "/api/activities/AC-2026-03/checkin", `{"people":12}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST answered %d: %s", rec.Code, rec.Body.String())
	}

	bad := do(t, server, http.MethodPost, "/api/activities/AC-2026-02/signup", `{"people":1}`)
	if bad.Code != http.StatusUnprocessableEntity {
		t.Errorf("signing up for a full activity answered %d", bad.Code)
	}
	if got := decodeError(t, bad).Code; got != string(errs.CodeActivityFull) {
		t.Errorf("code = %q", got)
	}
}

func TestSettleAndCancelEndpoints(t *testing.T) {
	server, _ := newServer(t)
	rec := do(t, server, http.MethodPost, "/api/activities/AC-2026-01/settle", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST answered %d: %s", rec.Code, rec.Body.String())
	}
	var settlement struct {
		CheckedIn  int `json:"checked_in"`
		Volunteers int `json:"volunteers"`
		Trees      int `json:"trees"`
		Turnout    int `json:"turnout"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &settlement); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if settlement.CheckedIn != 216 || settlement.Volunteers != 18 || settlement.Trees != 54 {
		t.Fatalf("settlement = %+v", settlement)
	}
	if settlement.Turnout != 90 {
		t.Errorf("Turnout = %d, want 90", settlement.Turnout)
	}

	again := do(t, server, http.MethodPost, "/api/activities/AC-2026-01/settle", "")
	if again.Code != http.StatusUnprocessableEntity {
		t.Errorf("settling twice answered %d", again.Code)
	}

	cancelled := do(t, server, http.MethodPost, "/api/activities/AC-2026-03/cancel", "")
	if cancelled.Code != http.StatusOK {
		t.Fatalf("cancelling answered %d: %s", cancelled.Code, cancelled.Body.String())
	}
}

func TestLedgerEndpoint(t *testing.T) {
	server, _ := newServer(t)
	var body struct {
		Count int `json:"count"`
		Items []struct {
			ActivityID string `json:"activity_id"`
			CheckedIn  int    `json:"checked_in"`
			Volunteers int    `json:"volunteers"`
			Trees      int    `json:"trees"`
			Outcome    string `json:"outcome"`
			Title      string `json:"title"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/ledger", &body)
	if body.Count != 1 {
		t.Fatalf("the ledger starts with %d line(s), want 1", body.Count)
	}

	if rec := do(t, server, http.MethodPost,
		"/api/activities/AC-2026-02/settle", ""); rec.Code != http.StatusOK {
		t.Fatalf("settling answered %d: %s", rec.Code, rec.Body.String())
	}

	getJSON(t, server, "/api/ledger?activity_id=AC-2026-02", &body)
	if body.Count != 1 {
		t.Fatalf("AC-2026-02 holds %d ledger line(s), want 1", body.Count)
	}
	line := body.Items[0]
	if line.CheckedIn != 96 || line.Volunteers != 8 || line.Trees != 24 {
		t.Fatalf("the ledger line = %+v", line)
	}
	if line.Outcome != "settled" || line.Title == "" {
		t.Fatalf("the ledger line = %+v", line)
	}
}

func TestReportEndpoints(t *testing.T) {
	server, _ := newServer(t)
	var overview api.OverviewView
	getJSON(t, server, "/api/report/overview", &overview)
	if overview.Date != seed.EcoDay || overview.Stations != 10 {
		t.Fatalf("overview = %+v", overview)
	}
	if overview.Readings != 223 || overview.CompliantStations != 5 || overview.OverHours != 37 {
		t.Fatalf("overview = %+v", overview)
	}
	if overview.Rate != 55 {
		t.Errorf("Rate = %d, want 55", overview.Rate)
	}

	for path, want := range map[string]int{
		"/api/report/media":     3,
		"/api/report/districts": 3,
		"/api/report/permits":   5,
	} {
		var body listBody
		getJSON(t, server, path, &body)
		if body.Count != want {
			t.Errorf("GET %s reported %d row(s), want %d", path, body.Count, want)
		}
	}

	var totals struct {
		Activities int `json:"activities"`
		CheckedIn  int `json:"checked_in"`
		Trees      int `json:"trees"`
	}
	getJSON(t, server, "/api/report/campaign", &totals)
	if totals.Activities != 4 || totals.CheckedIn != 492 || totals.Trees != 33 {
		t.Fatalf("campaign totals = %+v", totals)
	}
}

func TestStatusFor(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{nil, http.StatusOK},
		{errs.New(errs.CodeStationNotFound, "x"), http.StatusNotFound},
		{errs.New(errs.CodeReadingNotFound, "x"), http.StatusNotFound},
		{errs.New(errs.CodePermitNotFound, "x"), http.StatusNotFound},
		{errs.New(errs.CodeTaskNotFound, "x"), http.StatusNotFound},
		{errs.New(errs.CodeActivityNotFound, "x"), http.StatusNotFound},
		{errs.New(errs.CodeIndicatorUnknown, "x"), http.StatusNotFound},
		{errs.New(errs.CodeLimitMissing, "x"), http.StatusNotFound},
		{errs.New(errs.CodeReadingDuplicate, "x"), http.StatusConflict},
		{errs.New(errs.CodeLimitExceeded, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodeStationOffline, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodePermitExpired, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodePermitOverload, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodeTaskClosed, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodeActivityFull, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodeActivityClosed, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodeNameTooLong, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodeReadingInvalid, "x"), http.StatusUnprocessableEntity},
		{errs.New(errs.CodeDeadline, "x"), http.StatusGatewayTimeout},
		{context.DeadlineExceeded, http.StatusGatewayTimeout},
		{errs.New(errs.CodeBadRequest, "x"), http.StatusBadRequest},
		{errs.New(errs.CodeBusy, "x"), http.StatusServiceUnavailable},
		{errs.New(errs.Code("MYSTERY"), "x"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		if got := api.StatusFor(tc.err); got != tc.want {
			t.Errorf("StatusFor(%v) = %d, want %d", tc.err, got, tc.want)
		}
	}
}

func TestStatusForKeepsWorkingThroughAWrap(t *testing.T) {
	wrapped := errs.Wrap(errs.CodeBadRequest,
		errs.New(errs.CodeReadingDuplicate, "08:00 is taken"), "batch refused")
	if got := api.StatusFor(wrapped); got != http.StatusConflict {
		t.Fatalf("StatusFor = %d, want %d", got, http.StatusConflict)
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	server, _ := newServer(t)
	if rec := do(t, server, http.MethodGet, "/api/nope", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown route answered %d", rec.Code)
	}
	if rec := do(t, server, http.MethodPut, "/api/stations", ""); rec.Code == http.StatusOK {
		t.Errorf("PUT on a read only route answered %d", rec.Code)
	}
}

func TestEveryResponseIsAJSONObject(t *testing.T) {
	server, _ := newServer(t)
	for _, path := range []string{
		"/healthz",
		"/api/stations",
		"/api/stations/ST-AIR01",
		"/api/indicators",
		"/api/limits",
		"/api/readings",
		"/api/exceedances",
		"/api/boards",
		"/api/boards/air",
		"/api/boards/air/notice",
		"/api/permits",
		"/api/tasks",
		"/api/activities",
		"/api/activities/AC-2026-01",
		"/api/ledger",
		"/api/report/overview",
		"/api/report/media",
		"/api/report/districts",
		"/api/report/permits",
		"/api/report/campaign",
	} {
		rec := getJSON(t, server, path, nil)
		if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("GET %s answered with %q", path, got)
		}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &object); err != nil {
			t.Errorf("GET %s did not answer with an object but %s: %v", path, rec.Body.String(), err)
			continue
		}
		if len(object) == 0 {
			t.Errorf("GET %s answered with an empty object", path)
		}
	}
}
