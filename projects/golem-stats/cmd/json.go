package cmd

// What gol stats --json prints. Other programs read it, so the README describes
// every field: keep the two, and testdata/stats-v1.json, together. Lists are
// never null.

import (
	"encoding/json"
	"io"
	"math"
	"strings"
	"time"

	"udit.ca/golem-stats/internal/stats"
)

// jsonSchema is the version of the format. A new field does not raise it.
const jsonSchema = 1

type jsonReport struct {
	Schema       int               `json:"schema"`
	Repo         string            `json:"repo"`
	Days         int               `json:"days"`
	Runs         jsonRuns          `json:"runs"`
	Reliability  jsonReliability   `json:"reliability"`
	Timing       jsonTiming        `json:"timing"`
	Security     jsonSecurity      `json:"security"`
	Achievements []jsonAchievement `json:"achievements"`
}

type jsonRuns struct {
	Runs         int              `json:"runs"`
	Passed       int              `json:"passed"`
	Failed       int              `json:"failed"`
	Stopped      int              `json:"stopped"`
	Seconds      float64          `json:"seconds"`
	Main         string           `json:"main"`
	Typical      float64          `json:"typical"`
	Latest       []jsonRun        `json:"latest"`
	Slowest      []jsonSlowWork   `json:"slowest"`
	FailsMost    []jsonFailedWork `json:"failsMost"`
	Repositories []jsonRepository `json:"repositories"`
}

type jsonRun struct {
	At      time.Time `json:"at"`
	Seconds float64   `json:"seconds"`
	Result  string    `json:"result"`
}

type jsonSlowWork struct {
	Kind    string  `json:"kind"`
	Name    string  `json:"name"`
	Typical float64 `json:"typical"`
}

type jsonFailedWork struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Failed int    `json:"failed"`
}

type jsonRepository struct {
	Repo    string    `json:"repo"`
	Runs    int       `json:"runs"`
	Passed  int       `json:"passed"`
	Failed  int       `json:"failed"`
	Stopped int       `json:"stopped"`
	Seconds float64   `json:"seconds"`
	LastRun time.Time `json:"lastRun"`
	Main    string    `json:"main"`
	Typical float64   `json:"typical"`
	// Open is null for a repository that was never scanned.
	Open *stats.Counts `json:"open"`
}

type jsonReliability struct {
	Flaky           []jsonFlakyWork `json:"flaky"`
	FlakyReruns     int             `json:"flakyReruns"`
	LostSeconds     float64         `json:"lostSeconds"`
	RecoverySeconds float64         `json:"recoverySeconds"`
	Recoveries      int             `json:"recoveries"`
	Stopped         int             `json:"stopped"`
	StoppedSeconds  float64         `json:"stoppedSeconds"`
	StoppedShare    float64         `json:"stoppedShare"`
}

type jsonFlakyWork struct {
	Repo  string `json:"repo"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Times int    `json:"times"`
}

type jsonTiming struct {
	Trend       jsonTrend         `json:"trend"`
	StepShare   []jsonStepShare   `json:"stepShare"`
	Parallelism []jsonParallelism `json:"parallelism"`
	Busiest     jsonBusiest       `json:"busiest"`
	ByGol       []jsonVersion     `json:"byGol"`
	Deploys     jsonDeploys       `json:"deploys"`
}

type jsonTrend struct {
	Available bool   `json:"available"`
	Command   string `json:"command"`
	// Typical and PassRate are the changes, null when they are not known.
	Typical  *float64   `json:"typical"`
	PassRate *float64   `json:"passRate"`
	Now      jsonPeriod `json:"now"`
	Before   jsonPeriod `json:"before"`
}

type jsonPeriod struct {
	Runs     int     `json:"runs"`
	Passed   int     `json:"passed"`
	Failed   int     `json:"failed"`
	Typical  float64 `json:"typical"`
	PassRate float64 `json:"passRate"`
}

type jsonStepShare struct {
	Step    string  `json:"step"`
	Seconds float64 `json:"seconds"`
	Share   float64 `json:"share"`
}

type jsonParallelism struct {
	Step   string  `json:"step"`
	AtOnce float64 `json:"atOnce"`
}

type jsonBusiest struct {
	Hours []int `json:"hours"`
	// Weekdays begins with Monday.
	Weekdays []int `json:"weekdays"`
}

type jsonVersion struct {
	Version string  `json:"version"`
	Runs    int     `json:"runs"`
	Typical float64 `json:"typical"`
}

type jsonDeploys struct {
	Count      int     `json:"count"`
	PerWeek    float64 `json:"perWeek"`
	GapSeconds float64 `json:"gapSeconds"`
	Gaps       int     `json:"gaps"`
}

type jsonSecurity struct {
	Available bool `json:"available"`
	// Detail is empty without scans.
	Detail        stats.CIDetail     `json:"detail"`
	Scans         int                `json:"scans"`
	LastScan      *time.Time         `json:"lastScan"`
	DB            *time.Time         `json:"db"`
	Counts        stats.Counts       `json:"counts"`
	Fixable       int                `json:"fixable"`
	History       []jsonOpenPoint    `json:"history"`
	Oldest        []jsonOpenFinding  `json:"oldest"`
	Targets       []jsonTargetRisk   `json:"targets"`
	Packages      []jsonPackageRisk  `json:"packages"`
	TimeToFix     map[string]jsonFix `json:"timeToFix"`
	New           int                `json:"new"`
	Fixed         int                `json:"fixed"`
	Coverage      jsonCoverage       `json:"coverage"`
	Sizes         []jsonSize         `json:"sizes"`
	WithSymbols   int                `json:"withSymbols"`
	LatestTargets int                `json:"latestTargets"`
}

type jsonOpenPoint struct {
	At     time.Time    `json:"at"`
	Counts stats.Counts `json:"counts"`
}

type jsonOpenFinding struct {
	ID        string    `json:"id"`
	Severity  string    `json:"severity"`
	Package   string    `json:"package"`
	Version   string    `json:"version"`
	Type      string    `json:"type"`
	FixedIn   string    `json:"fixedIn"`
	Repo      string    `json:"repo"`
	Kind      string    `json:"kind"`
	Target    string    `json:"target"`
	FirstSeen time.Time `json:"firstSeen"`
}

type jsonTargetRisk struct {
	Repo   string       `json:"repo"`
	Kind   string       `json:"kind"`
	Name   string       `json:"name"`
	Counts stats.Counts `json:"counts"`
}

type jsonPackageRisk struct {
	Package string       `json:"package"`
	Counts  stats.Counts `json:"counts"`
}

type jsonFix struct {
	Seconds float64 `json:"seconds"`
	Fixed   int     `json:"fixed"`
}

type jsonCoverage struct {
	Scanned int         `json:"scanned"`
	Built   int         `json:"built"`
	Missing []jsonImage `json:"missing"`
}

type jsonImage struct {
	Repo string `json:"repo"`
	Name string `json:"name"`
}

type jsonSize struct {
	Repo   string `json:"repo"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	First  int    `json:"first"`
	Latest int    `json:"latest"`
}

type jsonAchievement struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	About  string `json:"about"`
	Group  string `json:"group"`
	Earned bool   `json:"earned"`
	// EarnedAt is left out for one that is not earned or cannot be dated.
	EarnedAt *time.Time `json:"earned_at,omitempty"`
	Tier     string     `json:"tier,omitempty"`
	Tiers    []string   `json:"tiers,omitempty"`
	Progress float64    `json:"progress"`
	Now      string     `json:"now"`
	Icon     string     `json:"icon,omitempty"`
}

// jsonSource is what the JSON is made from.
type jsonSource struct {
	report
	// repo is empty when the report is over every repository.
	repo       string
	now        time.Time
	loc        *time.Location
	all, icons bool
}

func (a *app) showJSON(out io.Writer, from source, opts showOptions) error {
	r, err := a.gather(from, opts)
	if err != nil {
		return err
	}
	src := jsonSource{report: r, repo: from.repo, now: a.now(), loc: a.loc, all: opts.all, icons: !opts.noIcons}
	if opts.all {
		src.repo = ""
	}
	enc := json.NewEncoder(out)
	// The icons are SVG, which is unreadable with its brackets escaped.
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(src.document())
}

func (s jsonSource) document() jsonReport {
	return jsonReport{
		Schema:       jsonSchema,
		Repo:         s.repo,
		Days:         s.days,
		Runs:         s.runsSection(),
		Reliability:  s.reliability(),
		Timing:       s.timing(),
		Security:     s.security(),
		Achievements: mapped(stats.CollectAchievements(s.history, s.scans, s.loc, s.all), s.achievement),
	}
}

// mapped converts every element. It returns an empty list, not nil, for none.
func mapped[T, U any](in []T, convert func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = convert(v)
	}
	return out
}

// runsSection has the totals and, for one repository, the runs and work that
// gol stats lists. Over all repositories it has one entry for each instead.
func (s jsonSource) runsSection() jsonRuns {
	sum := stats.Summarize(s.runs)
	out := jsonRuns{
		Runs: sum.Runs, Passed: sum.Passed, Failed: sum.Failed, Stopped: sum.Stopped, Seconds: sum.Seconds,
		Latest: []jsonRun{}, Slowest: []jsonSlowWork{}, FailsMost: []jsonFailedWork{}, Repositories: []jsonRepository{},
	}
	if s.all {
		out.Repositories = mapped(stats.ByRepo(s.runs), s.repository)
		return out
	}
	out.Main, out.Typical = sum.Main, sum.Typical
	out.Latest = mapped(latestRuns(s.runs, sum.Main), func(r stats.Run) jsonRun {
		return jsonRun{At: utc(r.At), Seconds: r.Seconds, Result: r.Result}
	})
	out.Slowest = mapped(sum.Slowest, func(w stats.Work) jsonSlowWork {
		return jsonSlowWork{Kind: w.Kind, Name: w.Name, Typical: w.Typical}
	})
	out.FailsMost = mapped(sum.FailsMost, func(w stats.Work) jsonFailedWork {
		return jsonFailedWork{Kind: w.Kind, Name: w.Name, Failed: w.Failed}
	})
	return out
}

func (s jsonSource) repository(runs []stats.Run) jsonRepository {
	sum := stats.Summarize(runs)
	out := jsonRepository{
		Repo: runs[0].Repo, Runs: sum.Runs, Passed: sum.Passed, Failed: sum.Failed, Stopped: sum.Stopped,
		Seconds: sum.Seconds, LastRun: utc(sum.Last), Main: sum.Main, Typical: sum.Typical,
	}
	if open, scanned := openOf(s.scans, out.Repo, s.now); scanned {
		out.Open = &open
	}
	return out
}

func (s jsonSource) reliability() jsonReliability {
	rel := stats.SummarizeReliability(s.runs)
	return jsonReliability{
		Flaky: mapped(rel.Flaky, func(f stats.FlakyWork) jsonFlakyWork {
			return jsonFlakyWork{Repo: f.Repo, Kind: f.Kind, Name: f.Name, Times: f.Times}
		}),
		FlakyReruns:     rel.FlakyReruns,
		LostSeconds:     rel.TimeLost,
		RecoverySeconds: rel.Recovery,
		Recoveries:      rel.Recoveries,
		Stopped:         rel.Stopped,
		StoppedSeconds:  rel.StoppedTypical,
		StoppedShare:    rel.StoppedShare(),
	}
}

func (s jsonSource) timing() jsonTiming {
	busy := stats.BusiestTimes(s.runs, s.loc)
	deploys := stats.SummarizeDeploys(s.history, s.now, s.days)
	out := jsonTiming{
		Trend:     s.trend(),
		StepShare: []jsonStepShare{}, Parallelism: []jsonParallelism{}, ByGol: []jsonVersion{},
		Busiest: jsonBusiest{Hours: busy.Hours[:], Weekdays: mondayFirst(busy)},
		Deploys: jsonDeploys{Count: deploys.Count, PerWeek: deploys.PerWeek, GapSeconds: deploys.Gap, Gaps: deploys.Gaps},
	}
	// The steps and versions of different repositories cannot be compared.
	if !s.all {
		s.addSteps(&out)
		out.ByGol = mapped(stats.TypicalByVersion(s.runs), func(t stats.VersionTiming) jsonVersion {
			return jsonVersion{Version: t.Version, Runs: t.Runs, Typical: t.Typical}
		})
	}
	return out
}

func (s jsonSource) addSteps(out *jsonTiming) {
	for _, step := range stats.StepTimings(s.runs) {
		out.StepShare = append(out.StepShare, jsonStepShare{Step: step.Name, Seconds: step.Seconds, Share: step.Share})
		if step.Parallelism > 0 {
			out.Parallelism = append(out.Parallelism, jsonParallelism{Step: step.Name, AtOnce: step.Parallelism})
		}
	}
}

func (s jsonSource) trend() jsonTrend {
	t, ok := stats.TrendOf(s.history, s.now, s.days)
	if !ok {
		return jsonTrend{}
	}
	period := func(p stats.TrendPeriod) jsonPeriod {
		return jsonPeriod{Runs: p.Runs, Passed: p.Passed, Failed: p.Failed, Typical: p.Typical, PassRate: p.PassRate()}
	}
	return jsonTrend{
		Available: true, Command: t.Command,
		Typical: known(t.TimeChange()), PassRate: known(t.PassChange()),
		Now: period(t.Now), Before: period(t.Before),
	}
}

// known is null for a number that there is none of.
func known(v float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	return &v
}

// utc is how every time is printed: runs are saved in local time and scans in
// UTC.
func utc(t time.Time) time.Time { return t.UTC() }

// timeOf is null for the zero time.
func timeOf(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	t = utc(t)
	return &t
}

func emptySecurity() jsonSecurity {
	return jsonSecurity{
		History: []jsonOpenPoint{}, Oldest: []jsonOpenFinding{}, Targets: []jsonTargetRisk{},
		Packages: []jsonPackageRisk{}, TimeToFix: map[string]jsonFix{}, Sizes: []jsonSize{},
		Coverage: jsonCoverage{Missing: []jsonImage{}},
	}
}

// security is empty without scans, as gol stats then draws none of it.
func (s jsonSource) security() jsonSecurity {
	out := emptySecurity()
	if len(s.scans) == 0 {
		return out
	}
	sum := stats.SummarizeSecurity(s.scans, s.history, since(s.now, s.days), s.now)
	out.Available, out.Detail = true, stats.DetailSummary
	out.Scans, out.Counts, out.Fixable = sum.Scans, sum.Open, sum.Fixable
	out.History = mapped(sum.History, func(p stats.OpenPoint) jsonOpenPoint {
		return jsonOpenPoint{At: utc(p.At), Counts: p.Open}
	})
	out.addTargets(sum)
	out.addFreshness(sum.Freshness)
	if sum.HasFindings {
		out.addFindings(sum)
	}
	return out
}

func (j *jsonSecurity) addTargets(sum stats.SecuritySummary) {
	j.Targets = mapped(sum.MostVulnerable, func(t stats.TargetRisk) jsonTargetRisk {
		return jsonTargetRisk{Repo: t.Repo, Kind: t.Kind, Name: t.Name, Counts: t.Counts}
	})
	j.Sizes = mapped(sum.Sizes, func(t stats.TargetSize) jsonSize {
		return jsonSize{Repo: t.Repo, Kind: t.Kind, Name: t.Name, First: t.First, Latest: t.Latest}
	})
	j.Coverage = jsonCoverage{
		Scanned: sum.Coverage.Scanned(),
		Built:   sum.Coverage.Images,
		Missing: mapped(sum.Coverage.Missing, func(i stats.Image) jsonImage {
			return jsonImage{Repo: i.Repo, Name: i.Name}
		}),
	}
	j.WithSymbols, j.LatestTargets = sum.WithSymbols, sum.Targets
}

func (j *jsonSecurity) addFreshness(f stats.Freshness) {
	j.LastScan = timeOf(f.Last)
	if f.DBKnown {
		j.DB = timeOf(f.Last.Add(-f.DBAge))
	}
}

// addFindings adds what needs the single findings.
func (j *jsonSecurity) addFindings(sum stats.SecuritySummary) {
	j.Detail = stats.DetailFull
	j.New, j.Fixed = sum.New, sum.Fixed
	if o := sum.Oldest; o != nil {
		j.Oldest = append(j.Oldest, jsonOpenFinding{
			ID: o.Finding.ID, Severity: o.Finding.Severity, Package: o.Finding.Package,
			Version: o.Finding.Version, Type: o.Finding.Type, FixedIn: o.Finding.Fixed,
			Repo: o.Repo, Kind: o.Kind, Target: o.Target, FirstSeen: utc(o.First),
		})
	}
	j.Packages = mapped(sum.WorstPackages, func(p stats.PackageRisk) jsonPackageRisk {
		return jsonPackageRisk{Package: p.Package, Counts: p.Counts}
	})
	for _, f := range sum.TimeToFix {
		j.TimeToFix[f.Severity] = jsonFix{Seconds: math.Round(f.Days * (24 * time.Hour).Seconds()), Fixed: f.Fixed}
	}
}

func (s jsonSource) achievement(a stats.Achievement) jsonAchievement {
	out := jsonAchievement{
		ID: a.ID, Name: a.Name, About: a.About, Group: a.Group, Earned: a.Earned(),
		EarnedAt: timeOf(a.EarnedAt), Tier: a.Tier, Tiers: a.Tiers, Progress: a.Progress, Now: a.Now,
	}
	if s.icons {
		out.Icon = strings.TrimSpace(stats.Badge(a))
	}
	return out
}
