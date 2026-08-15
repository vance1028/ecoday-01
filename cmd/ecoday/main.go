// Command ecoday runs the working ledger of a city environment bureau.
//
// 8 月 15 日是全国生态日，也是生态环境法典施行的日子。这个服务把生态文明建设的
// 日常台账串起来：天蓝、水清、地绿三条线的监测点位与评价，排污许可与现场核查，
// 以及生态日群众活动的报名、签到与结算留痕。
//
// It ships an HTTP API and a set of subcommands on top of an in-memory store
// that is preloaded with a demo data set.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ecoday/internal/api"
	"ecoday/internal/board"
	"ecoday/internal/campaign"
	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/monitor"
	"ecoday/internal/notice"
	"ecoday/internal/patrol"
	"ecoday/internal/report"
	"ecoday/internal/seed"
	"ecoday/internal/standard"
	"ecoday/internal/store"
)

// version is the build identity reported by the version subcommand.
const version = "ecoday 0.4.0"

const usage = `ecoday - 生态环境监测与生态文明建设台账

usage: ecoday <command> [flags]

commands:
  serve       run the HTTP API
  overview    print the day of the bureau
  stations    print the monitoring points
  indicators  print the indicators and their limits
  board       print one of the three boards: air, water, soil
  notice      print a board as a public notice
  exceed      print the hours that went above the limit
  permits     print the discharge permits and their checks
  tasks       print the on-site checks
  activities  print the activities of the ecology day
  ledger      print the activity ledger
  version     print the build identity
`

// app bundles everything a subcommand needs.
type app struct {
	store    *store.Store
	table    *standard.Table
	monitor  *monitor.Service
	board    *board.Service
	campaign *campaign.Service
	report   *report.Service
	patrol   *patrol.Runner
	today    string
	out      io.Writer
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ecoday:", err)
		os.Exit(exitCode(err))
	}
}

// exitCode maps a failure onto a process exit code.
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errs.Busy):
		return 4
	case errors.Is(err, errs.Deadline),
		errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return 3
	case errors.Is(err, errs.BadRequest):
		return 2
	default:
		return 1
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}

	command, rest := args[0], args[1:]
	switch command {
	case "version":
		fmt.Fprintln(out, version)
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	}

	application, err := newApp(out)
	if err != nil {
		return err
	}

	switch command {
	case "serve":
		return application.serve(rest)
	case "overview":
		return application.overviewCmd(rest)
	case "stations":
		return application.stationsCmd(rest)
	case "indicators":
		return application.indicatorsCmd(rest)
	case "board":
		return application.boardCmd(rest)
	case "notice":
		return application.noticeCmd(rest)
	case "exceed":
		return application.exceedCmd(rest)
	case "permits":
		return application.permitsCmd(rest)
	case "tasks":
		return application.tasksCmd(rest)
	case "activities":
		return application.activitiesCmd(rest)
	case "ledger":
		return application.ledgerCmd(rest)
	default:
		fmt.Fprint(out, usage)
		return errs.New(errs.CodeBadRequest, "unknown command %q", command)
	}
}

// walker is the on-site check the demo runner walks.
//
// 演示环境里没有真的现场，所以这一步只按许可的配额使用率写问题条数：用得越满，
// 问题越多。它照常尊重传进来的 context。
func walker(st *store.Store) patrol.Walker {
	return func(ctx context.Context, task *model.Task) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		permit, err := st.Permit(task.PermitID)
		if err != nil {
			return 0, err
		}
		switch {
		case permit.QuotaTons <= 0:
			return 0, nil
		case permit.UsedTons >= permit.QuotaTons:
			return 3, nil
		case permit.UsedTons*100/permit.QuotaTons >= 90:
			return 2, nil
		case permit.UsedTons*100/permit.QuotaTons >= 50:
			return 1, nil
		default:
			return 0, nil
		}
	}
}

// newApp builds the service graph and loads the demo data set.
func newApp(out io.Writer) (*app, error) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		return nil, err
	}
	table := seed.Table()
	mon := monitor.New(st, table)
	boards := board.New(st, mon, table)
	camp := campaign.New(st)
	return &app{
		store:    st,
		table:    table,
		monitor:  mon,
		board:    boards,
		campaign: camp,
		report:   report.New(st, boards, camp),
		patrol:   patrol.NewRunner(st, walker(st), patrol.Config{}),
		today:    seed.EcoDay,
		out:      out,
	}, nil
}

func (a *app) serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(a.out)
	addr := fs.String("addr", "127.0.0.1:8750", "listen address")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "serve: %v", err)
	}

	logger := log.New(os.Stderr, "ecoday ", log.LstdFlags)
	handler := api.NewServer(api.Deps{
		Store:    a.store,
		Table:    a.table,
		Monitor:  a.monitor,
		Board:    a.board,
		Campaign: a.campaign,
		Report:   a.report,
		Patrol:   a.patrol,
		Today:    a.today,
		Logger:   logger,
	})
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Printf("listening on %s", *addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

// dateFlag adds the shared -date flag to a flag set.
func (a *app) dateFlag(fs *flag.FlagSet) *string {
	return fs.String("date", a.today, "day to report on, YYYY-MM-DD")
}

func (a *app) overviewCmd(args []string) error {
	fs := flag.NewFlagSet("overview", flag.ContinueOnError)
	fs.SetOutput(a.out)
	date := a.dateFlag(fs)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "overview: %v", err)
	}
	overview, err := a.report.Overview(*date)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s 第 %d 个全国生态日，生态环境法典施行\n", overview.Date, seed.EcoDayOrdinal)
	fmt.Fprintf(a.out, "监测点位 %d 个（在线 %d，上榜 %d），指标 %d 项，读数 %d 条\n",
		overview.Stations, overview.OnlineStations, overview.BoardStations,
		overview.Indicators, overview.Readings)
	fmt.Fprintf(a.out, "达标点位 %d 个，达标率 %d%%，超标小时 %d 个\n",
		overview.CompliantStations, overview.Rate(), overview.OverHours)
	fmt.Fprintf(a.out, "排污许可 %d 家（有效 %d），现场核查 %d 项（待查 %d），问题 %d 条\n",
		overview.Permits, overview.ActivePermits, overview.Tasks, overview.OpenTasks, overview.Findings)
	fmt.Fprintf(a.out, "生态日活动 %d 场，签到 %d 人，植树 %d 棵\n",
		overview.Activities, overview.CheckedIn, overview.Trees)
	return nil
}

func (a *app) stationsCmd(args []string) error {
	fs := flag.NewFlagSet("stations", flag.ContinueOnError)
	fs.SetOutput(a.out)
	medium := fs.String("medium", "", "narrow to one medium: air, water, soil")
	district := fs.String("district", "", "narrow to one district")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "stations: %v", err)
	}
	stations := a.store.ListStations(store.StationFilter{
		Medium:   model.Medium(*medium),
		District: *district,
	})
	for _, station := range stations {
		fmt.Fprintf(a.out, "%s\t%-6s\t%-10s\t%-12s\t%d 字\t%s\n",
			station.ID, model.MediumLabel(station.Medium), station.State,
			station.District, notice.Width(station.Name), station.Name)
	}
	fmt.Fprintf(a.out, "共 %d 个点位\n", len(stations))
	return nil
}

func (a *app) indicatorsCmd(args []string) error {
	fs := flag.NewFlagSet("indicators", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "indicators: %v", err)
	}
	for _, indicator := range a.store.ListIndicators() {
		limit, err := a.table.Limit(indicator.Code)
		if err != nil {
			continue
		}
		fmt.Fprintf(a.out, "%-7s\t%-6s\t%-16s\t限值 %s %s\n",
			indicator.Code, model.MediumLabel(indicator.Medium), indicator.Name,
			model.Round(limit.Threshold(), indicator.Decimals), indicator.Unit)
	}
	return nil
}

func (a *app) boardCmd(args []string) error {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	fs.SetOutput(a.out)
	date := a.dateFlag(fs)
	medium := fs.String("medium", "", "one medium: air, water, soil; empty prints all three")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "board: %v", err)
	}

	var boards []board.Board
	if *medium == "" {
		all, err := a.board.All(*date)
		if err != nil {
			return err
		}
		boards = all
	} else {
		one, err := a.board.Build(model.Medium(*medium), *date)
		if err != nil {
			return err
		}
		boards = []board.Board{one}
	}

	for _, one := range boards {
		fmt.Fprintf(a.out, "# %s %s %s 达标 %d/%d（%d%%）超标小时 %d\n",
			one.Date, one.MediumLabel, one.Indicator,
			one.CompliantStations, one.Stations, one.Rate(), one.OverHours)
		for _, row := range one.Rows {
			value := row.AverageLabel
			if value == "" {
				value = "无数据"
			}
			grade := row.GradeLabel
			if grade == "" {
				grade = "未评价"
			}
			fmt.Fprintf(a.out, "  %s\t%-12s\t%-14s\t%-8s\t%d 小时\t超标 %d 小时\t%v\n",
				row.StationID, row.District, value, grade, row.Hours, row.Over(), row.OverHours)
		}
	}
	return nil
}

func (a *app) noticeCmd(args []string) error {
	fs := flag.NewFlagSet("notice", flag.ContinueOnError)
	fs.SetOutput(a.out)
	date := a.dateFlag(fs)
	medium := fs.String("medium", "air", "one medium: air, water, soil")
	width := fs.Int("width", seed.NoticeWidth, "board width in characters")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "notice: %v", err)
	}
	one, err := a.board.Build(model.Medium(*medium), *date)
	if err != nil {
		return err
	}
	lines := make([]notice.Line, 0, len(one.Rows))
	for _, row := range one.Rows {
		value := row.AverageLabel
		if value == "" {
			value = "无数据"
		}
		lines = append(lines, notice.Compose(row.Name, value, *width))
	}
	fmt.Fprint(a.out, notice.Render(one.MediumLabel+"公示", lines, *width+10))
	return nil
}

func (a *app) exceedCmd(args []string) error {
	fs := flag.NewFlagSet("exceed", flag.ContinueOnError)
	fs.SetOutput(a.out)
	date := a.dateFlag(fs)
	stationID := fs.String("station", "", "narrow to one point")
	indicator := fs.String("indicator", "", "narrow to one indicator")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "exceed: %v", err)
	}
	items := a.monitor.Exceedances(store.ReadingFilter{
		StationID: *stationID, Indicator: *indicator, Date: *date,
	})
	for _, item := range items {
		fmt.Fprintf(a.out, "%s %02d:00\t%s\t%-7s\t%s\t%s\n",
			item.Date, item.Hour, item.StationID, item.Indicator,
			model.Round(item.Value, 2), item.GradeLabel)
	}
	fmt.Fprintf(a.out, "共 %d 个超标小时\n", len(items))
	return nil
}

func (a *app) permitsCmd(args []string) error {
	fs := flag.NewFlagSet("permits", flag.ContinueOnError)
	fs.SetOutput(a.out)
	district := fs.String("district", "", "narrow to one district")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "permits: %v", err)
	}
	rows := a.report.Permits(*district)
	for _, row := range rows {
		fmt.Fprintf(a.out, "%s\t%-10s\t%-12s\t配额 %s 吨\t已用 %s 吨（%d%%）\t核查 %d 项（待查 %d）\t问题 %d 条\n",
			row.PermitID, row.State, row.District,
			model.Round(row.QuotaTons, 1), model.Round(row.UsedTons, 1), row.UsedPercent,
			row.Tasks, row.OpenTasks, row.Findings)
	}
	fmt.Fprintf(a.out, "共 %d 家排污单位\n", len(rows))
	return nil
}

func (a *app) tasksCmd(args []string) error {
	fs := flag.NewFlagSet("tasks", flag.ContinueOnError)
	fs.SetOutput(a.out)
	state := fs.String("state", "", "narrow to one state")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "tasks: %v", err)
	}
	tasks := a.store.ListTasks(store.TaskFilter{State: model.TaskState(*state)})
	for _, task := range tasks {
		note := task.Note
		if note == "" {
			note = "-"
		}
		fmt.Fprintf(a.out, "%s\t%s\t%-8s\t%s\t问题 %d 条\t%s\n",
			task.ID, task.PermitID, task.State, task.Date, task.Findings, note)
	}
	fmt.Fprintf(a.out, "共 %d 项现场核查\n", len(tasks))
	return nil
}

func (a *app) activitiesCmd(args []string) error {
	fs := flag.NewFlagSet("activities", flag.ContinueOnError)
	fs.SetOutput(a.out)
	date := a.dateFlag(fs)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "activities: %v", err)
	}
	boards := a.campaign.Boards(*date)
	for _, row := range boards {
		fmt.Fprintf(a.out, "%s\t%-9s\t%-12s\t容量 %-4d\t报名 %-4d\t签到 %-4d\t余位 %-4d\t到场率 %d%%\t%s\n",
			row.ActivityID, row.State, row.District, row.Capacity,
			row.SignedUp, row.CheckedIn, row.Free, row.Turnout, row.Title)
	}
	totals := a.campaign.Sum(*date)
	fmt.Fprintf(a.out, "共 %d 场活动（已结算 %d），报名 %d 人，签到 %d 人，志愿者 %d 人，植树 %d 棵，到场率 %d%%\n",
		totals.Activities, totals.Settled, totals.SignedUp, totals.CheckedIn,
		totals.Volunteers, totals.Trees, totals.Turnout)
	return nil
}

func (a *app) ledgerCmd(args []string) error {
	fs := flag.NewFlagSet("ledger", flag.ContinueOnError)
	fs.SetOutput(a.out)
	date := a.dateFlag(fs)
	activityID := fs.String("activity", "", "narrow to one activity")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "ledger: %v", err)
	}
	entries := a.campaign.Ledger(*activityID)
	for _, entry := range entries {
		fmt.Fprintf(a.out, "%s\t%s\t%-8s\t签到 %-4d\t志愿者 %-3d\t植树 %-4d\t%s\n",
			entry.ActivityID, entry.Date, entry.Outcome,
			entry.CheckedIn, entry.Volunteers, entry.Trees, entry.Title)
	}
	totals := a.campaign.LedgerTotals(*date)
	fmt.Fprintf(a.out, "台账 %d 行；已结算 %d 场，签到 %d 人，志愿者 %d 人，植树 %d 棵\n",
		len(entries), totals.Settled, totals.CheckedIn, totals.Volunteers, totals.Trees)
	return nil
}
