package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ecoday/internal/api"
	"ecoday/internal/board"
	"ecoday/internal/campaign"
	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/patrol"
	"ecoday/internal/report"
	"ecoday/internal/seed"
	"ecoday/internal/store"
)

// newServer builds a server on the demo data set.
func newServer(t *testing.T) (*api.Server, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	table := seed.Table()
	mon := monitor.New(st, table)
	boards := board.New(st, mon, table)
	camp := campaign.New(st)
	runner := patrol.NewRunner(st, func(ctx context.Context, task *model.Task) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		permit, err := st.Permit(task.PermitID)
		if err != nil {
			return 0, err
		}
		if permit.QuotaTons <= 0 {
			return 0, nil
		}
		switch used := permit.UsedTons * 100 / permit.QuotaTons; {
		case used >= 90:
			return 2, nil
		case used >= 50:
			return 1, nil
		default:
			return 0, nil
		}
	}, patrol.Config{})

	return api.NewServer(api.Deps{
		Store:    st,
		Table:    table,
		Monitor:  mon,
		Board:    boards,
		Campaign: camp,
		Report:   report.New(st, boards, camp),
		Patrol:   runner,
		Today:    seed.EcoDay,
	}), st
}

// do runs one request against the server.
func do(t *testing.T, server *api.Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	return rec
}

// getJSON runs a GET and decodes the response into target.
func getJSON(t *testing.T, server *api.Server, path string, target any) *httptest.ResponseRecorder {
	t.Helper()
	rec := do(t, server, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s answered %d: %s", path, rec.Code, rec.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
			t.Fatalf("GET %s: decode %s: %v", path, rec.Body.String(), err)
		}
	}
	return rec
}

// errorBody is the shape the server writes for a failure.
type errorBody struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// decodeError decodes a failure response.
func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode the failure %s: %v", rec.Body.String(), err)
	}
	return body
}

// listBody is the shape the server writes for a listing.
type listBody struct {
	Count int             `json:"count"`
	Items json.RawMessage `json:"items"`
}

// storeFilterOf narrows a reading listing to one point and indicator on the
// ecology day.
func storeFilterOf(stationID, indicator string) store.ReadingFilter {
	return store.ReadingFilter{StationID: stationID, Indicator: indicator, Date: seed.EcoDay}
}
