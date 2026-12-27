package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"udit.ca/golem-stats/internal/stats"
)

const (
	flagDays    = "--days"
	argJSON     = "--json"
	argNoIcons  = "--no-icons"
	sampleFile  = "testdata/stats-v1.json"
	sampleRepo  = "github.com/acme/shop"
	sampleImage = "web"
)

// update rewrites the sample: go test ./cmd -run TestJSONSample -update
var update = flag.Bool("update", false, "rewrite "+sampleFile)

func (fx *fixture) json(t *testing.T, args ...string) map[string]any {
	t.Helper()
	out := fx.mustRun(t, append([]string{cmdShow, argJSON}, args...)...)
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("not one JSON object: %v\n%s", err, out)
	}
	return doc
}

// at follows the keys of objects and the indexes of lists.
func at(t *testing.T, doc any, path string) any {
	t.Helper()
	for _, key := range strings.Split(path, ".") {
		switch v := doc.(type) {
		case map[string]any:
			next, ok := v[key]
			if !ok {
				t.Fatalf("%s: no %q", path, key)
			}
			doc = next
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i >= len(v) {
				t.Fatalf("%s: no element %q of %d", path, key, len(v))
			}
			doc = v[i]
		default:
			t.Fatalf("%s: %q of %v", path, key, v)
		}
	}
	return doc
}

func assertValues(t *testing.T, doc map[string]any, want map[string]string) {
	t.Helper()
	for path, w := range want {
		got, err := json.Marshal(at(t, doc, path))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != w {
			t.Errorf("%s = %s, want %s", path, got, w)
		}
	}
}

// nulls are the paths of the values that are null.
func nulls(v any, path string) []string {
	var out []string
	switch v := v.(type) {
	case nil:
		return []string{path}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			out = append(out, nulls(v[key], strings.TrimPrefix(path+"."+key, "."))...)
		}
	case []any:
		for i, e := range v {
			out = append(out, nulls(e, path+"."+strconv.Itoa(i))...)
		}
	}
	return out
}

// sampleFixture has something for every part of the format.
func sampleFixture(t *testing.T) *fixture {
	t.Helper()
	fx := newFixture(t)
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://" + sampleRepo + ".git"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	fx.repo = sampleRepo
	sampleRuns(t, fx)
	sampleScans(t, fx)
	return fx
}

func image(name string, start, seconds float64, result string) stats.Item {
	return stats.Item{Kind: stats.KindImage, Name: name, Start: start, Seconds: seconds, Result: result}
}

func sampleRun(ago time.Duration, command, commit, gol, result string, seconds float64) stats.Run {
	return stats.Run{
		Schema: stats.Schema, Repo: sampleRepo, Source: "local", At: testNow.Add(-ago),
		Command: command, Commit: commit, Gol: gol, Result: result, Seconds: seconds,
	}
}

func sampleBuild(ago time.Duration, commit, gol, result string, web, api float64) stats.Run {
	r := sampleRun(ago, "build", commit, gol, result, web+api+10)
	r.Steps = []stats.Step{
		{Name: "Build Go binaries", Seconds: 8, Result: stats.Passed},
		{Name: "Build container images", Start: 8, Seconds: max(web, api) + 2, Result: result, Items: []stats.Item{
			image(sampleImage, 8, web, result), image("api", 9, api, stats.Passed),
		}},
	}
	return r
}

func sampleRuns(t *testing.T, fx *fixture) {
	t.Helper()
	const oldGol, newGol = "1.16.0", "1.17.0"
	const passes = 5
	runs := make([]stats.Run, 0, 9+passes)
	runs = append(runs,
		sampleBuild(45*day, "a000001", oldGol, stats.Passed, 60, 40),
		sampleBuild(35*day, "a000002", oldGol, stats.Passed, 58, 38),
		sampleBuild(20*day, "a000003", oldGol, stats.Failed, 12, 30),
		sampleBuild(20*day-time.Hour, "a000003", oldGol, stats.Passed, 52, 36),
		sampleBuild(10*day, "a000004", newGol, stats.Passed, 44, 34),
		sampleRun(9*day, "test", "a000004", newGol, stats.Passed, 30),
		sampleRun(8*day, "deploy", "a000004", newGol, stats.Passed, 25),
		sampleRun(5*day, "build", "a000005", newGol, stats.Stopped, 12),
		sampleBuild(2*day+9*time.Hour, "a000006", newGol, stats.Passed, 40, 30),
	)
	// Enough passes in a row for the first tier of an achievement.
	for i := range passes {
		runs = append(runs, sampleRun(4*day-time.Duration(i)*time.Minute, "test go", "a000005", newGol, stats.Passed, 6))
	}
	for _, r := range runs {
		appendLine(t, filepath.Join(fx.configDir, stats.DirName), r.Repo, r)
	}
}

func finding(id, severity, pkg, version, kind, fixed string) stats.Finding {
	return stats.Finding{ID: id, Severity: severity, Package: pkg, Version: version, Type: kind, Fixed: fixed}
}

func sampleTarget(name, kind string, packages int, findings ...stats.Finding) stats.Target {
	target := stats.Target{
		Name: name, Kind: kind, Mode: stats.ModeSBOM, Symbols: kind == stats.KindImage, Packages: packages,
		Findings: append([]stats.Finding{}, findings...),
	}
	for _, f := range findings {
		switch f.Severity {
		case stats.SeverityCritical:
			target.Counts.Critical++
		case stats.SeverityHigh:
			target.Counts.High++
		case stats.SeverityMedium:
			target.Counts.Medium++
		default:
			target.Counts.Low++
		}
		if f.Fixed != "" {
			target.Fixable++
		}
	}
	return target
}

func sampleScans(t *testing.T, fx *fixture) {
	t.Helper()
	var (
		crypto = finding("GO-2026-1", stats.SeverityCritical, "golang.org/x/crypto", "0.30.0", "go-module", "0.31.0")
		text   = finding("GO-2026-2", stats.SeverityHigh, "golang.org/x/text", "0.38.0", "go-module", "0.39.0")
		ssl    = finding("CVE-2026-3", stats.SeverityMedium, "openssl", "3.0.1", "deb", "")
		zlib   = finding("CVE-2026-4", stats.SeverityLow, "zlib", "1.3", "deb", "")
	)
	scan := func(ago time.Duration, commit string, targets ...stats.Target) {
		at := testNow.Add(-ago)
		appendLine(t, filepath.Join(fx.configDir, stats.ScanDirName), sampleRepo, stats.Scan{
			Schema: stats.ScanSchema, Repo: sampleRepo, Source: "local", At: at, DB: at.Add(-day),
			Commit: commit, Gol: "1.17.0", Grype: "0.122.1", Targets: targets,
		})
	}
	scan(20*day-2*time.Hour, "a000003", sampleTarget(sampleImage, stats.KindImage, 420, crypto, text, ssl))
	scan(10*day-time.Hour, "a000004",
		sampleTarget(sampleImage, stats.KindImage, 410, text, ssl),
		sampleTarget("shop", stats.KindRepo, 96))
	scan(2*day, "a000006",
		sampleTarget(sampleImage, stats.KindImage, 300, text, ssl, zlib),
		sampleTarget("shop", stats.KindRepo, 96, text))
}

// The sample is what other programs copy to test against, so the command has to
// print exactly it.
func TestJSONSample(t *testing.T) {
	path, err := filepath.Abs(sampleFile)
	if err != nil {
		t.Fatal(err)
	}
	got := sampleFixture(t).mustRun(t, cmdShow, argJSON)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("the output is not %s; rewrite it with -update and check the difference:\n%s", sampleFile, got)
	}
}

func TestJSONValues(t *testing.T) {
	doc := sampleFixture(t).json(t)
	assertValues(t, doc, map[string]string{
		"schema": `1`, "repo": `"` + sampleRepo + `"`, "days": `30`,
		"runs.runs": `12`, "runs.passed": `10`, "runs.failed": `1`, "runs.stopped": `1`,
		"runs.main": `"build"`, "runs.repositories": `[]`,
		"reliability.flaky":                  `[{"kind":"image","name":"web","repo":"` + sampleRepo + `","times":1}]`,
		"reliability.stoppedSeconds":         `12`,
		"reliability.recoveries":             `1`,
		"timing.trend.available":             `true`,
		"timing.trend.before.runs":           `2`,
		"timing.busiest.hours.12":            `10`,
		"timing.deploys.count":               `1`,
		"timing.byGol.1.version":             `"1.17.0"`,
		"timing.parallelism.0.step":          `"Build container images"`,
		"security.available":                 `true`,
		"security.detail":                    `"full"`,
		"security.scans":                     `3`,
		"security.lastScan":                  `"2026-02-27T12:00:00Z"`,
		"security.db":                        `"2026-02-26T12:00:00Z"`,
		"security.fixable":                   `2`,
		"security.new":                       `2`,
		"security.fixed":                     `1`,
		"security.oldest.0.id":               `"CVE-2026-3"`,
		"security.oldest.0.fixedIn":          `""`,
		"security.packages.0.package":        `"golang.org/x/text"`,
		"security.coverage.scanned":          `1`,
		"security.coverage.built":            `2`,
		"security.coverage.missing":          `[{"name":"api","repo":"` + sampleRepo + `"}]`,
		"security.withSymbols":               `1`,
		"security.latestTargets":             `2`,
		"achievements.0.id":                  `"ten-in-a-row"`,
		"achievements.0.group":               `"runs"`,
		"achievements.0.tiers":               `["bronze","silver","gold"]`,
		"achievements.0.tier":                `"bronze"`,
		"security.timeToFix.critical":        `{"fixed":1,"seconds":860400}`,
		"runs.slowest.0.name":                `"web"`,
		"runs.failsMost.0.failed":            `1`,
		"security.targets.0.name":            `"web"`,
		"security.sizes.1.latest":            `300`,
		"security.history.0.counts.critical": `1`,
	})
	if got := nulls(doc, ""); len(got) != 0 {
		t.Errorf("null: %v", got)
	}
}

// Every section is there without data, with empty lists.
func TestJSONWithoutData(t *testing.T) {
	doc := newFixture(t).json(t)
	assertValues(t, doc, map[string]string{
		"runs.runs": `0`, "runs.latest": `[]`, "runs.slowest": `[]`, "runs.failsMost": `[]`, "runs.repositories": `[]`,
		"reliability.flaky": `[]`,
		"timing.stepShare":  `[]`, "timing.parallelism": `[]`, "timing.byGol": `[]`,
		"timing.trend.available": `false`,
		"security.available":     `false`, "security.detail": `""`,
		"security.history": `[]`, "security.oldest": `[]`, "security.targets": `[]`, "security.packages": `[]`,
		"security.sizes": `[]`, "security.timeToFix": `{}`, "security.coverage": `{"built":0,"missing":[],"scanned":0}`,
		"achievements.0.earned": `false`, "achievements.0.now": `"best 0"`,
	})
	want := []string{"security.db", "security.lastScan", "timing.trend.passRate", "timing.trend.typical"}
	if got := nulls(doc, ""); !slices.Equal(got, want) {
		t.Errorf("null: %v, want %v", got, want)
	}
}

func TestJSONOfAll(t *testing.T) {
	fx := sampleFixture(t)
	fx.save(t, otherRepo, stats.Passed, time.Hour, 5)
	doc := fx.json(t, flagAll)
	assertValues(t, doc, map[string]string{
		"repo": `""`, "runs.runs": `13`, "runs.main": `""`, "runs.typical": `0`,
		"runs.latest": `[]`, "runs.slowest": `[]`, "runs.failsMost": `[]`,
		"runs.repositories.0.repo":      `"` + sampleRepo + `"`,
		"runs.repositories.0.open.high": `2`,
		"runs.repositories.1.repo":      `"` + otherRepo + `"`,
		"runs.repositories.1.open":      `null`,
		"runs.repositories.1.main":      `"build"`,
		"timing.stepShare":              `[]`, "timing.parallelism": `[]`, "timing.byGol": `[]`,
		"timing.trend.available": `true`,
	})
	all, _ := at(t, doc, "achievements").([]any)
	if len(all) != len(stats.CollectAchievements(nil, []stats.Scan{{Targets: []stats.Target{{Findings: []stats.Finding{}}}}}, time.UTC, true)) {
		t.Errorf("%d achievements", len(all))
	}
}

func TestJSONOfEverything(t *testing.T) {
	doc := sampleFixture(t).json(t, flagDays, "0")
	assertValues(t, doc, map[string]string{
		"days": `0`, "runs.runs": `14`, "timing.trend.available": `false`, "security.scans": `3`,
	})
}

// Runs are saved in local time and scans can be too; both are printed in UTC.
func TestJSONTimesAreUTC(t *testing.T) {
	const (
		printed    = `"2026-03-01T11:00:00Z"`
		offsetSecs = 5*3600 + 30*60
	)
	at := testNow.Add(-time.Hour).In(time.FixedZone("", offsetSecs))
	for _, tt := range []struct {
		name  string
		args  []string
		paths []string
	}{
		{"one repository", nil, []string{
			"runs.latest.0.at", "security.lastScan", "security.db", "security.history.0.at", "security.oldest.0.firstSeen",
		}},
		{"all repositories", []string{flagAll}, []string{"runs.repositories.0.lastRun"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			appendLine(t, filepath.Join(fx.configDir, stats.DirName), fx.repo, stats.Run{
				Schema: stats.Schema, Repo: fx.repo, At: at, Command: "build", Result: stats.Passed, Seconds: 5,
			})
			appendLine(t, filepath.Join(fx.configDir, stats.ScanDirName), fx.repo, stats.Scan{
				Schema: stats.ScanSchema, Repo: fx.repo, At: at, DB: at,
				Targets: []stats.Target{sampleTarget(sampleImage, stats.KindImage, 1,
					finding("GO-2026-1", stats.SeverityHigh, "p", "1", "go-module", ""))},
			})
			doc := fx.json(t, tt.args...)
			for _, path := range tt.paths {
				assertValues(t, doc, map[string]string{path: printed})
			}
		})
	}
}

// The same work of two repositories is two entries, in the JSON and in the line
// gol stats draws with --all.
func TestFlakyOfAllNamesTheRepository(t *testing.T) {
	fx := newFixture(t)
	for _, repo := range []string{sampleRepo, otherRepo} {
		for i, result := range []string{stats.Failed, stats.Passed} {
			appendLine(t, filepath.Join(fx.configDir, stats.DirName), repo, stats.Run{
				Schema: stats.Schema, Repo: repo, At: testNow.Add(time.Duration(i-5) * time.Minute),
				Command: "build", Commit: "c1", Result: result, Seconds: 5,
				Steps: []stats.Step{{Name: "Build", Result: result, Items: []stats.Item{image(sampleImage, 0, 5, result)}}},
			})
		}
	}
	assertValues(t, fx.json(t, flagAll), map[string]string{
		"reliability.flaky": `[{"kind":"image","name":"web","repo":"` + otherRepo + `","times":1},` +
			`{"kind":"image","name":"web","repo":"` + sampleRepo + `","times":1}]`,
	})
	assertOutput(t, fx.mustRun(t, cmdShow, flagAll), []string{"(acme/other web image once, acme/shop web image once)"}, nil)
}

// latest is the last 40 runs, but slowest and failsMost list all work, not only
// the five that gol stats draws.
func TestJSONListLengths(t *testing.T) {
	const runs, work = 46, 6
	fx := newFixture(t)
	start := testNow.Add(-runs * time.Hour)
	for i := range runs {
		items := make([]stats.Item, work)
		for n := range items {
			result := stats.Passed
			// Each piece of work fails in one run.
			if i == n {
				result = stats.Failed
			}
			items[n] = image("image"+strconv.Itoa(n), 0, float64(n+1), result)
		}
		appendLine(t, filepath.Join(fx.configDir, stats.DirName), fx.repo, stats.Run{
			Schema: stats.Schema, Repo: fx.repo, At: start.Add(time.Duration(i) * time.Hour),
			Command: "build", Result: stats.Passed, Seconds: 10,
			Steps: []stats.Step{{Name: "Build", Result: stats.Passed, Items: items}},
		})
	}
	doc := fx.json(t)
	for path, want := range map[string]int{"runs.latest": recentRuns, "runs.slowest": work, "runs.failsMost": work} {
		if got, _ := at(t, doc, path).([]any); len(got) != want {
			t.Errorf("%s has %d, want %d", path, len(got), want)
		}
	}
	first := `"` + start.Add((runs-recentRuns)*time.Hour).Format(time.RFC3339) + `"`
	assertValues(t, doc, map[string]string{"runs.latest.0.at": first})
}

// An achievement says when it was earned, in UTC, whatever period the report
// covers, and says nothing before it is earned.
func TestJSONEarnedAt(t *testing.T) {
	fx := newFixture(t)
	// Ten passes, the first of them at 2am where the machine is.
	fx.app.loc = time.FixedZone("", 2*3600)
	start := testNow.Add(-40*day - 12*time.Hour)
	for i := range 12 {
		appendLine(t, filepath.Join(fx.configDir, stats.DirName), fx.repo, stats.Run{
			Schema: stats.Schema, Repo: fx.repo, At: start.Add(time.Duration(i) * time.Minute).In(fx.app.loc),
			Command: "build", Result: stats.Passed, Seconds: 5,
		})
	}
	want := map[string]string{
		stats.IDTenInARow: start.Add(9 * time.Minute).Format(time.RFC3339),
		stats.IDNightOwl:  start.Format(time.RFC3339),
	}
	for _, args := range [][]string{nil, {flagDays, "1"}, {flagDays, "0"}, {flagAll}} {
		all, _ := at(t, fx.json(t, args...), "achievements").([]any)
		for _, a := range all {
			achievement := a.(map[string]any)
			id := achievement["id"].(string)
			got, has := achievement["earned_at"]
			if has != achievement["earned"].(bool) {
				t.Errorf("%v: %s has earned_at %v", args, id, has)
			}
			if w, ok := want[id]; ok && got != w {
				t.Errorf("%v: %s earned at %v, want %v", args, id, got, w)
			}
		}
	}
	assertOutput(t, fx.mustRun(t, cmdAchievements), []string{"next: silver, earned 20 Jan", "earned 20 Jan"}, nil)
	assertOutput(t, fx.mustRun(t, cmdShow, flagDays, "0"), []string{"next: silver, earned 20 Jan"}, nil)
}

// Scans that keep no findings cannot tell about single ones.
func TestJSONAtDetailSummary(t *testing.T) {
	fx := newFixture(t)
	fx.scan(t, fx.repo, day, stats.Counts{High: 2}, 1)
	doc := fx.json(t)
	assertValues(t, doc, map[string]string{
		"security.detail": `"summary"`, "security.counts.high": `2`, "security.oldest": `[]`,
		"security.packages": `[]`, "security.timeToFix": `{}`, "security.new": `0`, "security.fixed": `0`,
		"security.db": `null`,
	})
	out := fx.mustRun(t, cmdShow, argJSON)
	assertOutput(t, out, []string{stats.IDCleanSweep}, []string{stats.IDExterminator})
}

// A change that cannot be worked out is null, not 0, and so is a time that a
// record does not tell.
func TestJSONUnknowns(t *testing.T) {
	fx := newFixture(t)
	fx.save(t, fx.repo, stats.Failed, 40*day, 5)
	fx.save(t, fx.repo, stats.Failed, time.Hour, 5)
	appendLine(t, filepath.Join(fx.configDir, stats.ScanDirName), fx.repo, stats.Scan{
		Schema: stats.ScanSchema, Repo: fx.repo, Targets: []stats.Target{{Name: sampleImage, Kind: stats.KindImage}},
	})
	assertValues(t, fx.json(t), map[string]string{
		"timing.trend.available": `true`, "timing.trend.typical": `null`, "timing.trend.passRate": `0`,
		"security.available": `true`, "security.lastScan": `null`, "security.db": `null`,
	})
}

func TestJSONIcons(t *testing.T) {
	fx := sampleFixture(t)
	for _, tt := range []struct {
		name  string
		args  []string
		icons bool
	}{
		{"by default", nil, true},
		{"left out", []string{argNoIcons}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			all, _ := at(t, fx.json(t, tt.args...), "achievements").([]any)
			if len(all) == 0 {
				t.Fatal("no achievements")
			}
			for _, a := range all {
				icon, has := a.(map[string]any)["icon"].(string)
				if has != tt.icons || has && (!strings.HasPrefix(icon, "<svg ") || !strings.HasSuffix(icon, "</svg>")) {
					t.Errorf("icon %q of %v", icon, a)
				}
			}
		})
	}
}

func TestJSONErrors(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		setup func(t *testing.T, fx *fixture)
		usage bool
		want  string
	}{
		{name: "with clear", args: []string{argJSON, flagClear}, usage: true, want: "--clear"},
		{name: "icons without JSON", args: []string{argNoIcons}, usage: true, want: "needs --json"},
		{name: "negative days", args: []string{argJSON, flagDays, "-1"}, usage: true, want: "negative"},
		{name: "stats is a file", args: []string{argJSON}, setup: statsIsAFile, want: "stats files"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			if tt.setup != nil {
				tt.setup(t, fx)
			}
			_, err := fx.run(append([]string{cmdShow}, tt.args...)...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
			if errors.Is(err, errUsage) != tt.usage {
				t.Errorf("usage error = %v, want %v", !tt.usage, tt.usage)
			}
		})
	}
}

// The JSON goes to the command's output as it is, without the colours and the
// terminal queries of the report.
func TestJSONDoesNotAskTheTerminal(t *testing.T) {
	fx := newFixture(t)
	fx.app.terminal = func() (int, bool) {
		t.Error("asked the terminal")
		return 0, true
	}
	root := newRootCmd(fx.app)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{cmdShow, argJSON})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(out.Bytes()) || strings.Contains(out.String(), "\x1b") {
		t.Errorf("not plain JSON:\n%s", out.String())
	}
}
