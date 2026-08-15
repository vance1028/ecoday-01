// Package campaign runs the public activities around the national ecology day.
//
// 报名、签到、结算三步。结算这一步无论成败都要往台账上写一行，写的是这场活动
// 最后落定的数字：实际签到多少人、志愿者多少人、种下多少棵树。台账是留痕用的，
// 所以那一行必须反映结算完成之后的状态，不能是结算开始之前的状态。
package campaign

import (
	"sort"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/store"
)

// TreesPerVolunteer is how many trees one volunteer is counted for when a
// planting activity is settled.
const TreesPerVolunteer = 3

// VolunteerRatio is how many people one volunteer looks after.
const VolunteerRatio = 12

// Service runs the activities.
type Service struct {
	store *store.Store
}

// New builds a campaign service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Activities returns the activities of a date, or of every date when date is
// empty.
func (s *Service) Activities(date string) []*model.Activity {
	return s.store.ListActivities(date)
}

// SignUp puts people on the list of an activity.
func (s *Service) SignUp(activityID string, people int) (*model.Activity, error) {
	if people <= 0 {
		return nil, errs.New(errs.CodeBadRequest, "sign up: people must be positive")
	}
	activity, err := s.store.Activity(activityID)
	if err != nil {
		return nil, err
	}
	switch activity.State {
	case model.ActivityCanceled:
		return nil, errs.New(errs.CodeActivityClosed, "activity %s was canceled", activity.ID)
	case model.ActivitySettled:
		return nil, errs.New(errs.CodeActivityClosed, "activity %s is already settled", activity.ID)
	}
	if people > activity.Free() {
		return nil, errs.New(errs.CodeActivityFull,
			"activity %s has %d place(s) left but %d asked", activity.ID, activity.Free(), people)
	}

	activity.SignedUp += people
	if err := s.store.PutActivity(activity); err != nil {
		return nil, err
	}
	return activity.Clone(), nil
}

// CheckIn writes down how many of the people on the list turned up.
func (s *Service) CheckIn(activityID string, people int) (*model.Activity, error) {
	if people <= 0 {
		return nil, errs.New(errs.CodeBadRequest, "check in: people must be positive")
	}
	activity, err := s.store.Activity(activityID)
	if err != nil {
		return nil, err
	}
	switch activity.State {
	case model.ActivityCanceled:
		return nil, errs.New(errs.CodeActivityClosed, "activity %s was canceled", activity.ID)
	case model.ActivitySettled:
		return nil, errs.New(errs.CodeActivityClosed, "activity %s is already settled", activity.ID)
	}
	if activity.CheckedIn+people > activity.SignedUp {
		return nil, errs.New(errs.CodeBadRequest,
			"activity %s has %d on the list but %d would have turned up",
			activity.ID, activity.SignedUp, activity.CheckedIn+people)
	}

	activity.CheckedIn += people
	if err := s.store.PutActivity(activity); err != nil {
		return nil, err
	}
	return activity.Clone(), nil
}

// Cancel calls an activity off.
func (s *Service) Cancel(activityID string) (*model.Activity, error) {
	activity, err := s.store.Activity(activityID)
	if err != nil {
		return nil, err
	}
	if activity.State == model.ActivitySettled {
		return nil, errs.New(errs.CodeActivityClosed,
			"activity %s is already settled and cannot be called off", activity.ID)
	}
	activity.State = model.ActivityCanceled
	if err := s.store.PutActivity(activity); err != nil {
		return nil, err
	}
	return activity.Clone(), nil
}

// Settlement is what the settlement of one activity produced.
type Settlement struct {
	ActivityID string `json:"activity_id"`
	Title      string `json:"title"`
	Date       string `json:"date"`
	// CheckedIn is how many people turned up.
	CheckedIn int `json:"checked_in"`
	// Volunteers is how many volunteers ran the activity.
	Volunteers int `json:"volunteers"`
	// Trees is how many trees the activity planted.
	Trees int `json:"trees"`
	// Turnout is the share of the list that turned up, in whole percent.
	Turnout int `json:"turnout"`
}

// Settle closes an activity and writes its line into the ledger.
//
// The ledger line is written whatever happens, so the bureau can always show
// what became of an activity. The numbers on that line are read when the line is
// written, which is after the settlement has worked them out: the ledger has to
// carry the numbers the activity finished with.
func (s *Service) Settle(activityID string) (settlement Settlement, err error) {
	settlement.ActivityID = activityID

	// 这一行台账在函数真正返回的时候才组装：它要写的是结算完成之后的数字，
	// 以及这次结算到底成没成。
	defer func() {
		outcome := "settled"
		if err != nil {
			outcome = "refused"
		}
		s.store.AppendLedger(model.LedgerEntry{
			ActivityID: activityID,
			Title:      settlement.Title,
			Date:       settlement.Date,
			CheckedIn:  settlement.CheckedIn,
			Volunteers: settlement.Volunteers,
			Trees:      settlement.Trees,
			Outcome:    outcome,
		})
	}()

	activity, err := s.store.Activity(activityID)
	if err != nil {
		return settlement, err
	}
	settlement.Title = activity.Title
	settlement.Date = activity.Date

	switch activity.State {
	case model.ActivityCanceled:
		return settlement, errs.New(errs.CodeActivityClosed, "activity %s was canceled", activity.ID)
	case model.ActivitySettled:
		return settlement, errs.New(errs.CodeActivityClosed, "activity %s is already settled", activity.ID)
	}
	if activity.CheckedIn <= 0 {
		return settlement, errs.New(errs.CodeBadRequest,
			"activity %s has nobody checked in", activity.ID)
	}

	volunteers := activity.CheckedIn / VolunteerRatio
	if volunteers < 1 {
		volunteers = 1
	}
	trees := volunteers * TreesPerVolunteer

	activity.State = model.ActivitySettled
	activity.Volunteers = volunteers
	activity.Trees = trees
	if err := s.store.PutActivity(activity); err != nil {
		return settlement, err
	}

	settlement.CheckedIn = activity.CheckedIn
	settlement.Volunteers = volunteers
	settlement.Trees = trees
	settlement.Turnout = turnout(activity.CheckedIn, activity.SignedUp)
	return settlement, nil
}

// SettleDay settles every planned activity of one day, keeping the order of the
// identifiers.
func (s *Service) SettleDay(date string) ([]Settlement, error) {
	activities := s.store.ListActivities(date)
	out := make([]Settlement, 0, len(activities))
	var failures error
	for _, activity := range activities {
		if activity.State != model.ActivityPlanned {
			continue
		}
		settlement, err := s.Settle(activity.ID)
		out = append(out, settlement)
		if err != nil && failures == nil {
			failures = err
		}
	}
	if failures != nil {
		return out, errs.Wrap(errs.CodeBadRequest, failures, "settle day %s", date)
	}
	return out, nil
}

// Ledger returns the ledger lines of one activity, or of every activity when
// activityID is empty.
func (s *Service) Ledger(activityID string) []model.LedgerEntry {
	return s.store.Ledger(activityID)
}

// Totals is what the whole ecology day added up to.
type Totals struct {
	Date string `json:"date"`
	// Activities is how many activities ran.
	Activities int `json:"activities"`
	// Settled is how many of them were settled.
	Settled int `json:"settled"`
	// SignedUp is how many people were on the lists.
	SignedUp int `json:"signed_up"`
	// CheckedIn is how many turned up.
	CheckedIn int `json:"checked_in"`
	// Volunteers is how many volunteers ran them.
	Volunteers int `json:"volunteers"`
	// Trees is how many trees were planted.
	Trees int `json:"trees"`
	// Turnout is the share of the lists that turned up, in whole percent.
	Turnout int `json:"turnout"`
}

// Sum adds one day of activities up.
func (s *Service) Sum(date string) Totals {
	totals := Totals{Date: date}
	for _, activity := range s.store.ListActivities(date) {
		if activity.State == model.ActivityCanceled {
			continue
		}
		totals.Activities++
		if activity.State == model.ActivitySettled {
			totals.Settled++
		}
		totals.SignedUp += activity.SignedUp
		totals.CheckedIn += activity.CheckedIn
		totals.Volunteers += activity.Volunteers
		totals.Trees += activity.Trees
	}
	totals.Turnout = turnout(totals.CheckedIn, totals.SignedUp)
	return totals
}

// LedgerTotals adds the ledger up, counting only the lines that settled.
func (s *Service) LedgerTotals(date string) Totals {
	totals := Totals{Date: date}
	seen := map[string]struct{}{}
	for _, entry := range s.store.Ledger("") {
		if date != "" && entry.Date != date {
			continue
		}
		if entry.Outcome != "settled" {
			continue
		}
		if _, ok := seen[entry.ActivityID]; ok {
			continue
		}
		seen[entry.ActivityID] = struct{}{}
		totals.Activities++
		totals.Settled++
		totals.CheckedIn += entry.CheckedIn
		totals.Volunteers += entry.Volunteers
		totals.Trees += entry.Trees
	}
	return totals
}

// Board is one line of the activity board.
type Board struct {
	ActivityID string              `json:"activity_id"`
	Title      string              `json:"title"`
	District   string              `json:"district"`
	State      model.ActivityState `json:"state"`
	Capacity   int                 `json:"capacity"`
	SignedUp   int                 `json:"signed_up"`
	CheckedIn  int                 `json:"checked_in"`
	Free       int                 `json:"free"`
	Turnout    int                 `json:"turnout"`
}

// Boards returns the activity board of one day, sorted by identifier.
func (s *Service) Boards(date string) []Board {
	activities := s.store.ListActivities(date)
	out := make([]Board, 0, len(activities))
	for _, activity := range activities {
		out = append(out, Board{
			ActivityID: activity.ID,
			Title:      activity.Title,
			District:   activity.District,
			State:      activity.State,
			Capacity:   activity.Capacity,
			SignedUp:   activity.SignedUp,
			CheckedIn:  activity.CheckedIn,
			Free:       activity.Free(),
			Turnout:    turnout(activity.CheckedIn, activity.SignedUp),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ActivityID < out[j].ActivityID })
	return out
}

func turnout(checkedIn, signedUp int) int {
	if signedUp <= 0 {
		return 0
	}
	return checkedIn * 100 / signedUp
}
