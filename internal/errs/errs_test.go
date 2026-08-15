package errs_test

import (
	"errors"
	"fmt"
	"testing"

	"ecoday/internal/errs"
)

func TestNewCarriesCodeAndDetail(t *testing.T) {
	err := errs.New(errs.CodeStationOffline, "station %s is %s", "ST-AIR04", "maintenance")
	if err.Code != errs.CodeStationOffline {
		t.Fatalf("Code = %q", err.Code)
	}
	if err.Detail != "station ST-AIR04 is maintenance" {
		t.Fatalf("Detail = %q", err.Detail)
	}
	if got := err.Error(); got != "STATION_OFFLINE: station ST-AIR04 is maintenance" {
		t.Fatalf("Error = %q", got)
	}
	if err.Unwrap() != nil {
		t.Fatalf("Unwrap = %v, want nil", err.Unwrap())
	}
}

func TestWrapKeepsTheCause(t *testing.T) {
	cause := errs.New(errs.CodeStationNotFound, "station ST-NOPE")
	err := errs.Wrap(errs.CodeBadRequest, cause, "seed station %s", "ST-NOPE")
	if err.Unwrap() != cause {
		t.Fatalf("Unwrap = %v", err.Unwrap())
	}
	want := "BAD_REQUEST: seed station ST-NOPE: STATION_NOT_FOUND: station ST-NOPE"
	if got := err.Error(); got != want {
		t.Fatalf("Error = %q, want %q", got, want)
	}
	if !errors.Is(err, errs.BadRequest) {
		t.Error("the wrapper does not carry its own code")
	}
	if !errors.Is(err, errs.StationNotFound) {
		t.Error("the wrapper does not carry the cause")
	}
}

func TestErrorOfANilFailure(t *testing.T) {
	var err *errs.Coded
	if got := err.Error(); got != "<nil>" {
		t.Fatalf("Error = %q", got)
	}
	if err.Unwrap() != nil {
		t.Error("Unwrap of a nil failure is not nil")
	}
	if err.Is(errs.BadRequest) {
		t.Error("a nil failure matches BadRequest")
	}
}

func TestErrorWithoutADetail(t *testing.T) {
	err := &errs.Coded{Code: errs.CodeBusy}
	if got := err.Error(); got != "SERVICE_BUSY" {
		t.Fatalf("Error = %q", got)
	}
}

func TestEveryFailureMatchesItsOwnCode(t *testing.T) {
	for _, code := range errs.Codes() {
		raised := errs.New(code, "something went wrong")
		if !errors.Is(raised, &errs.Coded{Code: code}) {
			t.Errorf("%s does not match itself", code)
		}
		if got := errs.CodeOf(raised); got != code {
			t.Errorf("CodeOf = %q, want %q", got, code)
		}
	}
}

func TestNoFailureMatchesAnother(t *testing.T) {
	codes := errs.Codes()
	for _, mine := range codes {
		raised := errs.New(mine, "x")
		for _, other := range codes {
			if other == mine {
				continue
			}
			if errors.Is(raised, &errs.Coded{Code: other}) {
				t.Errorf("%s matches %s", mine, other)
			}
		}
	}
}

func TestIsLeavesAPlainErrorToTheChain(t *testing.T) {
	plain := errors.New("the dome controller did not answer")
	wrapped := errs.Wrap(errs.CodeBusy, plain, "read config")
	if !errors.Is(wrapped, plain) {
		t.Fatal("errors.Is did not walk into the plain cause")
	}
	if errs.New(errs.CodeBusy, "x").Is(plain) {
		t.Error("a coded failure matched a plain error directly")
	}
}

func TestCodesAndKnown(t *testing.T) {
	codes := errs.Codes()
	if len(codes) != 20 {
		t.Fatalf("the service reports %d code(s), want 20", len(codes))
	}
	seen := map[errs.Code]struct{}{}
	for _, code := range codes {
		if _, ok := seen[code]; ok {
			t.Errorf("code %q is listed twice", code)
		}
		seen[code] = struct{}{}
		if !errs.Known(code) {
			t.Errorf("Known(%q) = false", code)
		}
	}
	if errs.Known(errs.Code("MYSTERY")) {
		t.Error("Known accepted a code the service does not report")
	}
	if errs.Known(errs.Code("")) {
		t.Error("Known accepted the empty code")
	}
}

func TestCodeOfAndDetailOf(t *testing.T) {
	inner := errs.New(errs.CodeLimitExceeded, "PM25 above the limit")
	outer := errs.Wrap(errs.CodeBadRequest, inner, "batch refused")
	if got := errs.CodeOf(outer); got != errs.CodeBadRequest {
		t.Errorf("CodeOf = %q, want the outermost code", got)
	}
	if got := errs.DetailOf(outer); got != "batch refused" {
		t.Errorf("DetailOf = %q", got)
	}
	if got := errs.CodeOf(nil); got != "" {
		t.Errorf("CodeOf(nil) = %q", got)
	}
	if got := errs.DetailOf(errors.New("plain")); got != "" {
		t.Errorf("DetailOf of a plain error = %q", got)
	}
}

func TestCodeOfSurvivesANilCodedInAnInterface(t *testing.T) {
	// A nil *Coded that somebody put into an error interface carries no code, and
	// asking for its code must not bring the service down.
	var typed *errs.Coded
	var asError error = typed
	if asError == nil {
		t.Fatal("a nil *Coded in an error interface should not compare equal to nil")
	}
	if got := errs.CodeOf(asError); got != "" {
		t.Errorf("CodeOf = %q, want the empty code", got)
	}
	if got := errs.DetailOf(asError); got != "" {
		t.Errorf("DetailOf = %q, want the empty detail", got)
	}
	if errs.Retryable(asError) {
		t.Error("a nil *Coded is not worth retrying")
	}
	if errs.NotFound(asError) {
		t.Error("a nil *Coded does not say that something is missing")
	}
}

func TestRetryable(t *testing.T) {
	if !errs.Retryable(errs.New(errs.CodeBusy, "x")) {
		t.Error("a busy service is worth retrying")
	}
	if errs.Retryable(errs.New(errs.CodeDeadline, "x")) {
		t.Error("a reached deadline is not for this helper to retry")
	}
	for _, code := range []errs.Code{
		errs.CodeStationNotFound, errs.CodeLimitExceeded, errs.CodeBadRequest,
		errs.CodeActivityFull, errs.CodeTaskClosed,
	} {
		if errs.Retryable(errs.New(code, "x")) {
			t.Errorf("%s is not worth retrying", code)
		}
	}
	if errs.Retryable(nil) {
		t.Error("Retryable(nil) = true")
	}
	if !errs.Retryable(errs.Wrap(errs.CodeBadRequest, errs.New(errs.CodeBusy, "x"), "batch")) {
		t.Error("a busy service inside a wrap is still worth retrying")
	}
}

func TestNotFound(t *testing.T) {
	missing := []errs.Code{
		errs.CodeStationNotFound, errs.CodeReadingNotFound, errs.CodePermitNotFound,
		errs.CodeTaskNotFound, errs.CodeActivityNotFound,
	}
	for _, code := range missing {
		if !errs.NotFound(errs.New(code, "x")) {
			t.Errorf("NotFound(%s) = false", code)
		}
	}
	present := []errs.Code{
		errs.CodeStationOffline, errs.CodeLimitExceeded, errs.CodeReadingDuplicate,
		errs.CodePermitExpired, errs.CodeTaskClosed, errs.CodeActivityClosed,
		errs.CodeBadRequest, errs.CodeBusy, errs.CodeDeadline,
	}
	for _, code := range present {
		if errs.NotFound(errs.New(code, "x")) {
			t.Errorf("NotFound(%s) = true", code)
		}
	}
	if errs.NotFound(nil) {
		t.Error("NotFound(nil) = true")
	}
}

func TestJoinedFailuresKeepTheirCodes(t *testing.T) {
	joined := errors.Join(
		errs.New(errs.CodeStationOffline, "ST-AIR04"),
		errs.New(errs.CodeReadingDuplicate, "08:00"),
	)
	if !errors.Is(joined, errs.StationOffline) {
		t.Error("the joined failure lost the offline station")
	}
	if !errors.Is(joined, errs.ReadingDuplicate) {
		t.Error("the joined failure lost the duplicate reading")
	}
	if errors.Is(joined, errs.LimitExceeded) {
		t.Error("the joined failure gained a code nobody raised")
	}
}

func TestErrorTextIsStable(t *testing.T) {
	// The message is for people; callers classify by code. It still has to be
	// stable enough to put in a log.
	cases := []struct {
		err  error
		want string
	}{
		{errs.New(errs.CodeBadRequest, "hour %d is outside the day", 24),
			"BAD_REQUEST: hour 24 is outside the day"},
		{errs.New(errs.CodeNameTooLong, "name %q is %d character(s) long", "长渠汇合口断面", 7),
			`NAME_TOO_LONG: name "长渠汇合口断面" is 7 character(s) long`},
	}
	for _, tc := range cases {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("Error = %q, want %q", got, tc.want)
		}
	}
}

func TestFailuresAreUsableInFmt(t *testing.T) {
	err := errs.New(errs.CodeLimitExceeded, "PM25 at 132")
	if got := fmt.Sprintf("%v", err); got != "LIMIT_EXCEEDED: PM25 at 132" {
		t.Fatalf("%%v = %q", got)
	}
	wrapped := fmt.Errorf("hour 09: %w", err)
	if !errors.Is(wrapped, errs.LimitExceeded) {
		t.Error("fmt.Errorf with %w lost the code")
	}
}
