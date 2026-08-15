// Package standard holds the limit values the readings are judged against.
//
// 天蓝看空气质量的六级评价，水清看地表水的 I 到 V 类，地绿看土壤的风险筛选值。
// 三条线的口径不同，但都归结成同一句话：这条读数有没有越过它那一档的限值。
package standard

import (
	"sort"

	"ecoday/internal/errs"
	"ecoday/internal/model"
)

// Grade is the band a value falls into.
type Grade string

// The bands the bureau reports.
const (
	// GradeExcellent is 优, the best band.
	GradeExcellent Grade = "excellent"
	// GradeGood is 良.
	GradeGood Grade = "good"
	// GradeFair is 轻度, the first band that counts as exceeding.
	GradeFair Grade = "fair"
	// GradePoor is 中度.
	GradePoor Grade = "poor"
	// GradeSevere is 重度.
	GradeSevere Grade = "severe"
)

// Grades returns every band, from best to worst.
func Grades() []Grade {
	return []Grade{GradeExcellent, GradeGood, GradeFair, GradePoor, GradeSevere}
}

// GradeLabel renders the band the way the board prints it.
func GradeLabel(grade Grade) string {
	switch grade {
	case GradeExcellent:
		return "优"
	case GradeGood:
		return "良"
	case GradeFair:
		return "轻度超标"
	case GradePoor:
		return "中度超标"
	case GradeSevere:
		return "重度超标"
	default:
		return string(grade)
	}
}

// Compliant reports whether a band still counts as meeting the standard.
func Compliant(grade Grade) bool {
	return grade == GradeExcellent || grade == GradeGood
}

// Band is one step of the scale of an indicator.
type Band struct {
	// Grade is the band this step reports.
	Grade Grade `json:"grade"`
	// Upper is the highest value that still falls into this band.
	Upper float64 `json:"upper"`
}

// Limit is the whole scale of one indicator.
type Limit struct {
	Indicator string       `json:"indicator"`
	Medium    model.Medium `json:"medium"`
	// Bands are the steps of the scale, from best to worst.
	Bands []Band `json:"bands"`
}

// Threshold returns the value the indicator must stay at or below to meet the
// standard, which is the top of the last compliant band.
func (l Limit) Threshold() float64 {
	threshold := 0.0
	for _, band := range l.Bands {
		if Compliant(band.Grade) {
			threshold = band.Upper
		}
	}
	return threshold
}

// Grade returns the band a value falls into.
//
// The bands are read from best to worst, so the first one the value fits under
// wins; a value above every band is the worst band.
func (l Limit) Grade(value float64) Grade {
	for _, band := range l.Bands {
		if value <= band.Upper {
			return band.Grade
		}
	}
	if len(l.Bands) == 0 {
		return GradeExcellent
	}
	return l.Bands[len(l.Bands)-1].Grade
}

// Table is the scale of every indicator the network reports.
type Table struct {
	limits map[string]Limit
}

// NewTable builds a table out of a list of limits.
func NewTable(limits []Limit) *Table {
	byIndicator := make(map[string]Limit, len(limits))
	for _, limit := range limits {
		bands := make([]Band, len(limit.Bands))
		copy(bands, limit.Bands)
		sort.SliceStable(bands, func(i, j int) bool { return bands[i].Upper < bands[j].Upper })
		limit.Bands = bands
		byIndicator[limit.Indicator] = limit
	}
	return &Table{limits: byIndicator}
}

// Limit returns the scale of one indicator.
func (t *Table) Limit(indicator string) (Limit, error) {
	limit, ok := t.limits[indicator]
	if !ok {
		return Limit{}, errs.New(errs.CodeLimitMissing, "indicator %s has no limit on the books", indicator)
	}
	return limit, nil
}

// Indicators returns the indicators the table covers, sorted by code.
func (t *Table) Indicators() []string {
	out := make([]string, 0, len(t.limits))
	for indicator := range t.limits {
		out = append(out, indicator)
	}
	sort.Strings(out)
	return out
}

// GradeOf returns the band a value of one indicator falls into.
func (t *Table) GradeOf(indicator string, value float64) (Grade, error) {
	limit, err := t.Limit(indicator)
	if err != nil {
		return "", err
	}
	return limit.Grade(value), nil
}

// Violation returns the rule a reading breaks, or nil when it breaks none.
//
// The answer is a *Coded rather than an error on purpose: the caller usually
// wants to read the code off it, count it, or put it on a board. A caller that
// wants an error has to turn a nil *Coded into a nil error itself, because a nil
// *Coded stored in an error interface is not a nil error.
func Violation(reading model.Reading, limit Limit) *errs.Coded {
	grade := limit.Grade(reading.Value)
	if Compliant(grade) {
		return nil
	}
	return errs.New(errs.CodeLimitExceeded,
		"station %s reported %s at %s %s, which is %s against the limit of %s",
		reading.StationID, reading.Indicator,
		model.Round(reading.Value, 2), limit.Indicator,
		GradeLabel(grade), model.Round(limit.Threshold(), 2))
}

// Verdict is what the evaluation says about one reading.
type Verdict struct {
	Indicator string  `json:"indicator"`
	Value     float64 `json:"value"`
	Grade     Grade   `json:"grade"`
	// GradeLabel is the band the board prints.
	GradeLabel string `json:"grade_label"`
	// Threshold is the value the reading had to stay at or below.
	Threshold float64 `json:"threshold"`
	// Compliant reports whether the reading meets the standard.
	Compliant bool `json:"compliant"`
}

// Judge evaluates one reading against the table.
func (t *Table) Judge(reading model.Reading) (Verdict, error) {
	limit, err := t.Limit(reading.Indicator)
	if err != nil {
		return Verdict{}, err
	}
	grade := limit.Grade(reading.Value)
	return Verdict{
		Indicator:  reading.Indicator,
		Value:      reading.Value,
		Grade:      grade,
		GradeLabel: GradeLabel(grade),
		Threshold:  limit.Threshold(),
		Compliant:  Compliant(grade),
	}, nil
}
