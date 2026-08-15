// Package seed loads the demo data set so the HTTP API and the CLI are usable
// without an external database.
//
// 数据集对齐 2026 年 8 月 15 日——第四个全国生态日，也是生态环境法典施行的日子。
// 一张覆盖天蓝、水清、地绿三条线的监测网，一批排污许可与现场核查任务，以及当天
// 的五场生态日群众活动。
package seed

import (
	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// Facts the whole service reports.
const (
	// EcoDay is the national ecology day the data set is written for.
	EcoDay = "2026-08-15"
	// PreviousDay is the day before, kept so a date filter has something to do.
	PreviousDay = "2026-08-14"
	// EcoDayOrdinal is which national ecology day EcoDay is.
	EcoDayOrdinal = 4
	// CodeEffectiveFrom is the day the environment code takes effect.
	CodeEffectiveFrom = "2026-08-15"
	// NoticeWidth is how wide the public notice boards are, in characters.
	NoticeWidth = 8
)

// Districts returns the districts the bureau covers.
func Districts() []string {
	return []string{"城东区", "江南区", "湖西区"}
}

// Indicators returns the indicators the network measures.
func Indicators() []model.Indicator {
	return []model.Indicator{
		{Code: "PM25", Name: "细颗粒物", Medium: model.MediumAir, Unit: "µg/m³", Decimals: 1},
		{Code: "O3", Name: "臭氧日最大八小时", Medium: model.MediumAir, Unit: "µg/m³", Decimals: 0},
		{Code: "NO2", Name: "二氧化氮", Medium: model.MediumAir, Unit: "µg/m³", Decimals: 0},
		{Code: "CODMN", Name: "高锰酸盐指数", Medium: model.MediumWater, Unit: "mg/L", Decimals: 2},
		{Code: "NH3N", Name: "氨氮", Medium: model.MediumWater, Unit: "mg/L", Decimals: 2},
		{Code: "TP", Name: "总磷", Medium: model.MediumWater, Unit: "mg/L", Decimals: 3},
		{Code: "PBSOIL", Name: "土壤铅", Medium: model.MediumSoil, Unit: "mg/kg", Decimals: 1},
		{Code: "CDSOIL", Name: "土壤镉", Medium: model.MediumSoil, Unit: "mg/kg", Decimals: 2},
	}
}

// Limits returns the scale of every indicator.
func Limits() []standard.Limit {
	band := func(grade standard.Grade, upper float64) standard.Band {
		return standard.Band{Grade: grade, Upper: upper}
	}
	scale := func(indicator string, medium model.Medium, a, b, c, d, e float64) standard.Limit {
		return standard.Limit{
			Indicator: indicator,
			Medium:    medium,
			Bands: []standard.Band{
				band(standard.GradeExcellent, a),
				band(standard.GradeGood, b),
				band(standard.GradeFair, c),
				band(standard.GradePoor, d),
				band(standard.GradeSevere, e),
			},
		}
	}
	return []standard.Limit{
		scale("PM25", model.MediumAir, 35, 75, 115, 150, 10_000),
		scale("O3", model.MediumAir, 100, 160, 215, 265, 10_000),
		scale("NO2", model.MediumAir, 40, 80, 180, 280, 10_000),
		scale("CODMN", model.MediumWater, 4, 6, 10, 15, 1_000),
		scale("NH3N", model.MediumWater, 0.5, 1.0, 1.5, 2.0, 100),
		scale("TP", model.MediumWater, 0.1, 0.2, 0.3, 0.4, 100),
		scale("PBSOIL", model.MediumSoil, 70, 120, 170, 400, 10_000),
		scale("CDSOIL", model.MediumSoil, 0.3, 0.6, 1.0, 2.0, 100),
	}
}

// Table returns the standard table of the demo data set.
func Table() *standard.Table {
	return standard.NewTable(Limits())
}

// Stations returns the monitoring points of the network.
func Stations() []model.Station {
	return []model.Station{
		{
			ID: "ST-AIR01", Name: "城东空气自动监测站", Medium: model.MediumAir,
			State: model.StationOnline, District: "城东区",
			Indicators: []string{"PM25", "O3", "NO2"},
		},
		{
			ID: "ST-AIR02", Name: "湿地公园空气自动监测站", Medium: model.MediumAir,
			State: model.StationOnline, District: "湖西区",
			Indicators: []string{"PM25", "O3"},
		},
		{
			ID: "ST-AIR03", Name: "化工园区空气自动监测站", Medium: model.MediumAir,
			State: model.StationOnline, District: "江南区",
			Indicators: []string{"PM25", "NO2"},
		},
		{
			ID: "ST-AIR04", Name: "老城厢空气自动监测站", Medium: model.MediumAir,
			State: model.StationMaintenance, District: "城东区",
			Indicators: []string{"PM25"},
		},
		{
			ID: "ST-WAT01", Name: "清水河出境断面", Medium: model.MediumWater,
			State: model.StationOnline, District: "湖西区",
			Indicators: []string{"CODMN", "NH3N", "TP"},
		},
		{
			ID: "ST-WAT02", Name: "碧波湖入湖断面", Medium: model.MediumWater,
			State: model.StationOnline, District: "湖西区",
			Indicators: []string{"CODMN", "NH3N"},
		},
		{
			ID: "ST-WAT03", Name: "长渠汇合口断面", Medium: model.MediumWater,
			State: model.StationOnline, District: "江南区",
			Indicators: []string{"CODMN", "TP"},
		},
		{
			ID: "ST-SOL01", Name: "高标准农田土壤点位", Medium: model.MediumSoil,
			State: model.StationOnline, District: "城东区",
			Indicators: []string{"PBSOIL", "CDSOIL"},
		},
		{
			ID: "ST-SOL02", Name: "退化林地修复点位", Medium: model.MediumSoil,
			State: model.StationOnline, District: "江南区",
			Indicators: []string{"PBSOIL"},
		},
		{
			ID: "ST-SOL03", Name: "老矿区土壤点位", Medium: model.MediumSoil,
			State: model.StationRetired, District: "江南区",
			Indicators: []string{"PBSOIL"},
		},
	}
}

// series is one station's day of one indicator.
type series struct {
	stationID string
	indicator string
	date      string
	// base is the value every hour of the day carries unless it is bumped.
	base float64
	// hours are the hours of the day the station reported; nil means all of them.
	hours []int
	// bumps replace the base value at the listed hours.
	bumps map[int]float64
}

// readingSeries returns the readings the demo data set carries.
//
// 每条 series 的日均值都刻意取成整齐的数，方便台账逐条核对。
func readingSeries() []series {
	return []series{
		// 城东：全天良，早高峰与晚高峰三个小时越标，日均 67.0。
		{stationID: "ST-AIR01", indicator: "PM25", date: EcoDay, base: 60,
			bumps: map[int]float64{8: 120, 9: 132, 20: 96}},
		// 城东臭氧：日均 151，只有下午一个小时越标。
		{stationID: "ST-AIR01", indicator: "O3", date: EcoDay, base: 150,
			bumps: map[int]float64{15: 174}},
		// 湿地公园：全天优，日均 30.0。
		{stationID: "ST-AIR02", indicator: "PM25", date: EcoDay, base: 30},
		// 化工园区：日均 85.0，午间五个小时连续越标。
		{stationID: "ST-AIR03", indicator: "PM25", date: EcoDay, base: 70,
			bumps: map[int]float64{10: 120, 11: 130, 12: 140, 13: 150, 14: 170}},
		// 清水河：日均 3.20，凌晨一个小时越标。
		{stationID: "ST-WAT01", indicator: "CODMN", date: EcoDay, base: 3.0,
			bumps: map[int]float64{6: 7.8}},
		{stationID: "ST-WAT01", indicator: "NH3N", date: EcoDay, base: 0.4,
			bumps: map[int]float64{7: 1.2}},
		// 碧波湖：日均 5.30，下午一个小时越标。
		{stationID: "ST-WAT02", indicator: "CODMN", date: EcoDay, base: 5.0,
			bumps: map[int]float64{14: 12.2}},
		// 长渠汇合口：全天轻度超标，日均 7.00。
		{stationID: "ST-WAT03", indicator: "CODMN", date: EcoDay, base: 7.0},
		// 土壤点位一天只采几个班次，所以日均是不完整的。
		{stationID: "ST-SOL01", indicator: "PBSOIL", date: EcoDay, base: 0,
			hours: []int{8, 10, 14, 16},
			bumps: map[int]float64{8: 50, 10: 54, 14: 58, 16: 60}},
		{stationID: "ST-SOL02", indicator: "PBSOIL", date: EcoDay, base: 0,
			hours: []int{9, 11, 15},
			bumps: map[int]float64{9: 126, 11: 130, 15: 134}},
		// 前一天的城东空气，用来验证按日期筛选。
		{stationID: "ST-AIR01", indicator: "PM25", date: PreviousDay, base: 45},
	}
}

// expand turns one series into its readings.
func (s series) expand() []model.Reading {
	hours := s.hours
	if hours == nil {
		hours = make([]int, 0, 24)
		for hour := 0; hour < 24; hour++ {
			hours = append(hours, hour)
		}
	}
	out := make([]model.Reading, 0, len(hours))
	for _, hour := range hours {
		value := s.base
		if bumped, ok := s.bumps[hour]; ok {
			value = bumped
		}
		out = append(out, model.Reading{
			StationID: s.stationID,
			Indicator: s.indicator,
			Date:      s.date,
			Hour:      hour,
			Value:     value,
		})
	}
	return out
}

// Readings returns every seeded reading, without identifiers.
func Readings() []model.Reading {
	out := make([]model.Reading, 0, 256)
	for _, one := range readingSeries() {
		out = append(out, one.expand()...)
	}
	return out
}

// Permits returns the discharge permits on the books.
func Permits() []*model.Permit {
	return []*model.Permit{
		{ID: "PM-2026-001", Holder: "江南化工股份有限公司", District: "江南区",
			State: model.PermitActive, ValidUntil: "2026-12-31", QuotaTons: 120, UsedTons: 96},
		{ID: "PM-2026-002", Holder: "城东热力有限公司", District: "城东区",
			State: model.PermitActive, ValidUntil: "2026-12-31", QuotaTons: 200, UsedTons: 50},
		{ID: "PM-2026-003", Holder: "湖西造纸厂", District: "湖西区",
			State: model.PermitSuspended, ValidUntil: "2026-09-30", QuotaTons: 80, UsedTons: 78.4},
		{ID: "PM-2026-004", Holder: "江南镀锌厂", District: "江南区",
			State: model.PermitRevoked, ValidUntil: "2026-06-30", QuotaTons: 60, UsedTons: 60},
		{ID: "PM-2026-005", Holder: "城东食品加工厂", District: "城东区",
			State: model.PermitActive, ValidUntil: "2027-03-31", QuotaTons: 40, UsedTons: 4},
	}
}

// Tasks returns the on-site checks on the books.
func Tasks() []*model.Task {
	return []*model.Task{
		{ID: "TK-0001", PermitID: "PM-2026-001", State: model.TaskOpen, Date: EcoDay},
		{ID: "TK-0002", PermitID: "PM-2026-002", State: model.TaskOpen, Date: EcoDay},
		{ID: "TK-0003", PermitID: "PM-2026-003", State: model.TaskOpen, Date: EcoDay},
		{ID: "TK-0004", PermitID: "PM-2026-001", State: model.TaskDone, Date: PreviousDay,
			Findings: 2, Note: "废水在线监控设施数据缺失"},
		{ID: "TK-0005", PermitID: "PM-2026-004", State: model.TaskDrop, Date: PreviousDay,
			Note: "许可已吊销，核查撤销"},
		{ID: "TK-0006", PermitID: "PM-2026-005", State: model.TaskOpen, Date: EcoDay},
	}
}

// Activities returns the activities of the ecology day.
func Activities() []*model.Activity {
	return []*model.Activity{
		{ID: "AC-2026-01", Title: "全国生态日主题科普展", Date: EcoDay, District: "城东区",
			State: model.ActivityPlanned, Capacity: 300, SignedUp: 240, CheckedIn: 216},
		{ID: "AC-2026-02", Title: "河湖净滩志愿行动", Date: EcoDay, District: "湖西区",
			State: model.ActivityPlanned, Capacity: 120, SignedUp: 120, CheckedIn: 96},
		{ID: "AC-2026-03", Title: "社区义务植树", Date: EcoDay, District: "江南区",
			State: model.ActivityPlanned, Capacity: 80, SignedUp: 60, CheckedIn: 48},
		{ID: "AC-2026-04", Title: "绿色低碳骑行", Date: EcoDay, District: "城东区",
			State: model.ActivitySettled, Capacity: 150, SignedUp: 150, CheckedIn: 132,
			Volunteers: 11, Trees: 33},
		{ID: "AC-2026-05", Title: "湿地观鸟", Date: EcoDay, District: "湖西区",
			State: model.ActivityCanceled, Capacity: 60},
	}
}

// SettledActivityID is the activity the data set already settled.
const SettledActivityID = "AC-2026-04"

// Load writes the demo data set into the store.
func Load(st *store.Store) error {
	for _, indicator := range Indicators() {
		if err := st.PutIndicator(indicator); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed indicator %s", indicator.Code)
		}
	}
	for _, station := range Stations() {
		if err := st.PutStation(station); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed station %s", station.ID)
		}
	}
	for _, reading := range Readings() {
		// The identifier comes off the store so the sequence moves along with the
		// data set and a reading recorded later never reuses one of these.
		reading.ID = st.NextReadingID()
		if err := st.PutReading(reading); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed reading %s", reading.Slot())
		}
	}
	for _, permit := range Permits() {
		if err := st.PutPermit(permit); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed permit %s", permit.ID)
		}
	}
	for _, task := range Tasks() {
		if err := st.PutTask(task); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed task %s", task.ID)
		}
	}
	for _, activity := range Activities() {
		if err := st.PutActivity(activity); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed activity %s", activity.ID)
		}
	}

	// The activity that already ran has its ledger line on the books.
	settled, err := st.Activity(SettledActivityID)
	if err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "seed ledger")
	}
	st.AppendLedger(model.LedgerEntry{
		ActivityID: settled.ID,
		Title:      settled.Title,
		Date:       settled.Date,
		CheckedIn:  settled.CheckedIn,
		Volunteers: settled.Volunteers,
		Trees:      settled.Trees,
		Outcome:    "settled",
	})
	return nil
}
