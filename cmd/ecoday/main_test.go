package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"ecoday/internal/errs"
	"ecoday/internal/seed"
)

// runCLI runs one subcommand and returns what it printed.
func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

// mustRun runs one subcommand and fails when it refuses.
func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	text, err := runCLI(t, args...)
	if err != nil {
		t.Fatalf("ecoday %s returned %v\n%s", strings.Join(args, " "), err, text)
	}
	return text
}

// nonEmptyLines splits text into the lines that hold something.
func nonEmptyLines(text string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func TestNoArgumentsPrintsTheUsage(t *testing.T) {
	text := mustRun(t)
	if !strings.Contains(text, "usage: ecoday <command> [flags]") {
		t.Fatalf("the usage is missing:\n%s", text)
	}
	for _, command := range []string{
		"serve", "overview", "stations", "indicators", "board", "notice",
		"exceed", "permits", "tasks", "activities", "ledger", "version",
	} {
		if !strings.Contains(text, command) {
			t.Errorf("the usage never mentions %q", command)
		}
	}
}

func TestHelpAndVersion(t *testing.T) {
	for _, flag := range []string{"help", "-h", "--help"} {
		if text := mustRun(t, flag); !strings.Contains(text, "usage: ecoday") {
			t.Errorf("ecoday %s printed no usage:\n%s", flag, text)
		}
	}
	if text := mustRun(t, "version"); strings.TrimSpace(text) != version {
		t.Fatalf("version printed %q, want %q", strings.TrimSpace(text), version)
	}
}

func TestUnknownCommand(t *testing.T) {
	text, err := runCLI(t, "nope")
	if !errors.Is(err, errs.BadRequest) {
		t.Fatalf("an unknown command returned %v, want BadRequest", err)
	}
	if !strings.Contains(text, "usage: ecoday") {
		t.Errorf("an unknown command printed no usage:\n%s", text)
	}
}

func TestOverviewCommand(t *testing.T) {
	text := mustRun(t, "overview")
	for _, want := range []string{
		"2026-08-15", "第 4 个全国生态日", "生态环境法典施行",
		"监测点位 10 个", "在线 8", "上榜 9", "指标 8 项", "读数 223 条",
		"达标点位 5 个", "达标率 55%", "超标小时 37 个",
		"排污许可 5 家", "有效 3", "现场核查 6 项", "待查 4", "问题 2 条",
		"生态日活动 4 场", "签到 492 人", "植树 33 棵",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the overview never says %q:\n%s", want, text)
		}
	}
}

func TestOverviewCommandOfThePreviousDay(t *testing.T) {
	text := mustRun(t, "overview", "-date", seed.PreviousDay)
	for _, want := range []string{
		seed.PreviousDay, "达标点位 1 个", "达标率 11%", "超标小时 0 个",
		"生态日活动 0 场", "签到 0 人", "植树 0 棵",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the day before never says %q:\n%s", want, text)
		}
	}
}

func TestOverviewCommandRefusals(t *testing.T) {
	if _, err := runCLI(t, "overview", "-date", "nope"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("a broken date returned %v", err)
	}
	if _, err := runCLI(t, "overview", "-nope"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("a broken flag returned %v", err)
	}
}

func TestStationsCommand(t *testing.T) {
	text := mustRun(t, "stations")
	lines := nonEmptyLines(text)
	if len(lines) != 11 {
		t.Fatalf("the list holds %d line(s), want 10 points and a tail:\n%s", len(lines), text)
	}
	if !strings.Contains(text, "共 10 个点位") {
		t.Errorf("the tail is missing:\n%s", text)
	}
	for _, want := range []string{
		"ST-AIR01", "ST-WAT03", "ST-SOL03",
		"天蓝", "水清", "地绿",
		"online", "maintenance", "retired",
		"城东区", "江南区", "湖西区",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the list never says %q:\n%s", want, text)
		}
	}
}

func TestStationsCommandPrintsTheNameLengthInCharacters(t *testing.T) {
	text := mustRun(t, "stations")
	// 名称长度是汉字个数，不是字节数：城东空气自动监测站是 9 个字、27 个字节。
	want := map[string]string{
		"ST-AIR01": "9 字",
		"ST-AIR02": "11 字",
		"ST-AIR03": "11 字",
		"ST-AIR04": "10 字",
		"ST-WAT01": "7 字",
		"ST-WAT02": "7 字",
		"ST-WAT03": "7 字",
		"ST-SOL01": "9 字",
		"ST-SOL02": "8 字",
		"ST-SOL03": "7 字",
	}
	for _, line := range nonEmptyLines(text) {
		id := strings.SplitN(line, "\t", 2)[0]
		expected, ok := want[id]
		if !ok {
			continue
		}
		if !strings.Contains(line, expected) {
			t.Errorf("%s should report %q:\n%s", id, expected, line)
		}
		delete(want, id)
	}
	for id := range want {
		t.Errorf("the list never mentioned %s", id)
	}
}

func TestStationsCommandNarrows(t *testing.T) {
	if text := mustRun(t, "stations", "-medium", "water"); !strings.Contains(text, "共 3 个点位") {
		t.Errorf("the water points are wrong:\n%s", text)
	}
	if text := mustRun(t, "stations", "-district", "城东区"); !strings.Contains(text, "共 3 个点位") {
		t.Errorf("城东区 is wrong:\n%s", text)
	}
	if text := mustRun(t, "stations", "-district", "海北区"); !strings.Contains(text, "共 0 个点位") {
		t.Errorf("an unknown district is not empty:\n%s", text)
	}
}

func TestIndicatorsCommand(t *testing.T) {
	text := mustRun(t, "indicators")
	lines := nonEmptyLines(text)
	if len(lines) != 8 {
		t.Fatalf("the list holds %d line(s), want 8:\n%s", len(lines), text)
	}
	for _, want := range []string{
		"PM25", "限值 75.0 µg/m³",
		"O3", "限值 160 µg/m³",
		"CODMN", "限值 6.00 mg/L",
		"TP", "限值 0.200 mg/L",
		"PBSOIL", "限值 120.0 mg/kg",
		"CDSOIL", "限值 0.60 mg/kg",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the list never says %q:\n%s", want, text)
		}
	}
}

func TestBoardCommandPrintsAllThreeBoards(t *testing.T) {
	text := mustRun(t, "board")
	for _, want := range []string{
		"# 2026-08-15 天蓝 PM25 达标 2/4（50%）超标小时 8",
		"# 2026-08-15 水清 CODMN 达标 2/3（66%）超标小时 26",
		"# 2026-08-15 地绿 PBSOIL 达标 1/2（50%）超标小时 3",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the boards never say %q:\n%s", want, text)
		}
	}
	if got := strings.Count(text, "# 2026-08-15"); got != 3 {
		t.Errorf("the output holds %d board(s), want 3", got)
	}
	// 九个上榜点位，加三个表头。
	if got := len(nonEmptyLines(text)); got != 12 {
		t.Fatalf("the output holds %d line(s), want 12:\n%s", got, text)
	}
}

func TestBoardCommandPrintsTheExceedingHours(t *testing.T) {
	text := mustRun(t, "board")
	for _, want := range []string{
		"ST-AIR01", "67.0 µg/m³", "超标 3 小时", "[8 9 20]",
		"ST-AIR03", "85.0 µg/m³", "超标 5 小时", "[10 11 12 13 14]",
		"ST-WAT01", "3.20 mg/L", "超标 1 小时", "[6]",
		"ST-WAT02", "5.30 mg/L", "[14]",
		"ST-SOL02", "130.0 mg/kg", "[9 11 15]",
		"ST-AIR04", "无数据", "未评价",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the boards never say %q:\n%s", want, text)
		}
	}
}

func TestBoardCommandOfOneMedium(t *testing.T) {
	text := mustRun(t, "board", "-medium", "air")
	if got := strings.Count(text, "# 2026-08-15"); got != 1 {
		t.Fatalf("the output holds %d board(s), want 1:\n%s", got, text)
	}
	if strings.Contains(text, "水清") || strings.Contains(text, "ST-WAT01") {
		t.Errorf("the air board leaked another medium:\n%s", text)
	}
}

func TestBoardCommandRefusals(t *testing.T) {
	if _, err := runCLI(t, "board", "-medium", "noise"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("an unknown medium returned %v", err)
	}
	if _, err := runCLI(t, "board", "-date", "nope"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("a broken date returned %v", err)
	}
}

func TestNoticeCommand(t *testing.T) {
	text := mustRun(t, "notice", "-medium", "water")
	if !utf8.ValidString(text) {
		t.Fatal("the notice board is not valid text")
	}
	if strings.ContainsRune(text, utf8.RuneError) {
		t.Fatalf("the notice board holds a broken character:\n%s", text)
	}
	for _, want := range []string{
		"水清公示", "清水河出境断面", "碧波湖入湖断面", "长渠汇合口断面",
		"3.20 mg/L", "5.30 mg/L", "7.00 mg/L",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the notice board never says %q:\n%s", want, text)
		}
	}
	lines := nonEmptyLines(text)
	if len(lines) != 4 {
		t.Fatalf("the notice board holds %d line(s), want a banner and 3 point(s):\n%s",
			len(lines), text)
	}
}

func TestNoticeCommandCutsTheAirNamesOnACharacterBoundary(t *testing.T) {
	text := mustRun(t, "notice", "-medium", "air")
	if strings.ContainsRune(text, utf8.RuneError) {
		t.Fatalf("the notice board holds a broken character:\n%s", text)
	}
	// 八个字符的牌子放不下九到十一个字的名称，所以这几行都会被截断，并且必须落在
	// 字符边界上。
	for _, want := range []string{
		"城东空气自动监…", "湿地公园空气自…", "化工园区空气自…", "老城厢空气自动…",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the notice board never says %q:\n%s", want, text)
		}
	}
}

func TestNoticeCommandAtAWiderBoard(t *testing.T) {
	text := mustRun(t, "notice", "-medium", "air", "-width", "20")
	for _, want := range []string{
		"城东空气自动监测站", "湿地公园空气自动监测站", "化工园区空气自动监测站",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("a twenty character board should print %q in full:\n%s", want, text)
		}
	}
	if strings.Contains(text, "…") {
		t.Errorf("nothing had to be cut on a twenty character board:\n%s", text)
	}
}

func TestNoticeCommandRefusals(t *testing.T) {
	if _, err := runCLI(t, "notice", "-medium", "noise"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("an unknown medium returned %v", err)
	}
}

func TestExceedCommand(t *testing.T) {
	text := mustRun(t, "exceed")
	if !strings.Contains(text, "共 39 个超标小时") {
		t.Fatalf("the tail is wrong:\n%s", text)
	}
	for _, want := range []string{
		"2026-08-15 08:00", "ST-AIR01", "PM25", "120.00", "中度超标",
		"2026-08-15 14:00", "ST-AIR03", "170.00", "重度超标",
		"2026-08-15 15:00", "O3", "174.00", "轻度超标",
		"ST-WAT03", "CODMN", "7.00",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the list never says %q:\n%s", want, text)
		}
	}
}

func TestExceedCommandNarrows(t *testing.T) {
	text := mustRun(t, "exceed", "-station", "ST-AIR01")
	if !strings.Contains(text, "共 4 个超标小时") {
		t.Fatalf("ST-AIR01 is wrong:\n%s", text)
	}
	if strings.Contains(text, "ST-WAT03") {
		t.Errorf("the filter leaked another point:\n%s", text)
	}

	text = mustRun(t, "exceed", "-indicator", "CODMN")
	if !strings.Contains(text, "共 26 个超标小时") {
		t.Fatalf("CODMN is wrong:\n%s", text)
	}

	text = mustRun(t, "exceed", "-date", seed.PreviousDay)
	if !strings.Contains(text, "共 0 个超标小时") {
		t.Fatalf("the day before is not clean:\n%s", text)
	}
}

func TestPermitsCommand(t *testing.T) {
	text := mustRun(t, "permits")
	if !strings.Contains(text, "共 5 家排污单位") {
		t.Fatalf("the tail is wrong:\n%s", text)
	}
	lines := nonEmptyLines(text)
	want := []string{"PM-2026-004", "PM-2026-003", "PM-2026-001", "PM-2026-002", "PM-2026-005"}
	for i, id := range want {
		if !strings.HasPrefix(lines[i], id) {
			t.Errorf("line %d starts with %q, want %q", i, lines[i], id)
		}
	}
	for _, expected := range []string{
		"配额 120.0 吨", "已用 96.0 吨（80%）", "核查 2 项（待查 1）", "问题 2 条",
		"revoked", "suspended", "active",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("the list never says %q:\n%s", expected, text)
		}
	}
}

func TestPermitsCommandNarrows(t *testing.T) {
	if text := mustRun(t, "permits", "-district", "城东区"); !strings.Contains(text, "共 2 家排污单位") {
		t.Errorf("城东区 is wrong:\n%s", text)
	}
}

func TestTasksCommand(t *testing.T) {
	text := mustRun(t, "tasks")
	if !strings.Contains(text, "共 6 项现场核查") {
		t.Fatalf("the tail is wrong:\n%s", text)
	}
	for _, want := range []string{
		"TK-0001", "TK-0006", "open", "done", "dropped",
		"废水在线监控设施数据缺失", "许可已吊销，核查撤销", "问题 2 条",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the list never says %q:\n%s", want, text)
		}
	}
	if text := mustRun(t, "tasks", "-state", "open"); !strings.Contains(text, "共 4 项现场核查") {
		t.Errorf("the open checks are wrong:\n%s", text)
	}
}

func TestActivitiesCommand(t *testing.T) {
	text := mustRun(t, "activities")
	for _, want := range []string{
		"AC-2026-01", "全国生态日主题科普展", "报名 240", "签到 216", "到场率 90%",
		"AC-2026-04", "settled", "AC-2026-05", "canceled",
		"共 4 场活动（已结算 1），报名 570 人，签到 492 人，志愿者 11 人，植树 33 棵，到场率 86%",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the list never says %q:\n%s", want, text)
		}
	}
	lines := nonEmptyLines(text)
	if len(lines) != 6 {
		t.Fatalf("the list holds %d line(s), want 5 activities and a tail:\n%s", len(lines), text)
	}
}

func TestActivitiesCommandOfADayWithoutActivities(t *testing.T) {
	text := mustRun(t, "activities", "-date", seed.PreviousDay)
	if !strings.Contains(text, "共 0 场活动") {
		t.Fatalf("the day before is not empty:\n%s", text)
	}
}

func TestLedgerCommand(t *testing.T) {
	text := mustRun(t, "ledger")
	for _, want := range []string{
		"AC-2026-04", "2026-08-15", "settled",
		"签到 132", "志愿者 11", "植树 33", "绿色低碳骑行",
		"台账 1 行；已结算 1 场，签到 132 人，志愿者 11 人，植树 33 棵",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the ledger never says %q:\n%s", want, text)
		}
	}
}

func TestLedgerCommandOfOneActivity(t *testing.T) {
	text := mustRun(t, "ledger", "-activity", "AC-2026-01")
	if !strings.Contains(text, "台账 0 行") {
		t.Fatalf("an activity that has not been settled holds ledger lines:\n%s", text)
	}
}

func TestServeRejectsABrokenFlag(t *testing.T) {
	if _, err := runCLI(t, "serve", "-nope"); !errors.Is(err, errs.BadRequest) {
		t.Fatalf("a broken flag returned %v, want BadRequest", err)
	}
}

func TestExitCode(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"nothing wrong", nil, 0},
		{"busy", errs.New(errs.CodeBusy, "x"), 4},
		{"deadline", errs.New(errs.CodeDeadline, "x"), 3},
		{"cancelled", context.Canceled, 3},
		{"deadline exceeded", context.DeadlineExceeded, 3},
		{"bad request", errs.New(errs.CodeBadRequest, "x"), 2},
		{"anything else", errs.New(errs.CodeLimitExceeded, "x"), 1},
		{"plain", errors.New("boom"), 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := exitCode(tc.err); got != tc.want {
				t.Fatalf("exitCode(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

func TestExitCodeReadsThroughAWrap(t *testing.T) {
	wrapped := errs.Wrap(errs.CodeLimitExceeded, errs.New(errs.CodeBusy, "the network is loading"), "board")
	if got := exitCode(wrapped); got != 4 {
		t.Fatalf("exitCode = %d, want 4", got)
	}
}

func TestNewAppLoadsTheDemoDataSet(t *testing.T) {
	var out bytes.Buffer
	application, err := newApp(&out)
	if err != nil {
		t.Fatalf("newApp returned %v", err)
	}
	if application.today != seed.EcoDay {
		t.Fatalf("the app reports on %q, want the ecology day", application.today)
	}
	overview, err := application.report.Overview(application.today)
	if err != nil {
		t.Fatalf("Overview returned %v", err)
	}
	if overview.Stations != 10 {
		t.Fatalf("the app sees %d point(s), want 10", overview.Stations)
	}
	if application.patrol == nil || application.table == nil {
		t.Fatal("the app is not fully wired")
	}
}

func TestWalkerAnswersByHowFullTheQuotaIs(t *testing.T) {
	var out bytes.Buffer
	application, err := newApp(&out)
	if err != nil {
		t.Fatalf("newApp returned %v", err)
	}
	walk := walker(application.store)
	cases := map[string]int{
		"TK-0001": 1, // PM-2026-001 at 80%
		"TK-0002": 0, // PM-2026-002 at 25%
		"TK-0003": 2, // PM-2026-003 at 98%
		"TK-0006": 0, // PM-2026-005 at 10%
	}
	for id, want := range cases {
		task, err := application.store.Task(id)
		if err != nil {
			t.Fatalf("Task returned %v", err)
		}
		got, err := walk(context.Background(), task)
		if err != nil {
			t.Fatalf("the walker returned %v", err)
		}
		if got != want {
			t.Errorf("%s wrote down %d finding(s), want %d", id, got, want)
		}
	}
}

func TestWalkerHonoursItsContext(t *testing.T) {
	var out bytes.Buffer
	application, err := newApp(&out)
	if err != nil {
		t.Fatalf("newApp returned %v", err)
	}
	task, err := application.store.Task("TK-0001")
	if err != nil {
		t.Fatalf("Task returned %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := walker(application.store)(ctx, task); !errors.Is(err, context.Canceled) {
		t.Fatalf("the walker returned %v, want the cancellation", err)
	}
}
