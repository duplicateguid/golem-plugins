package cmd

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"udit.ca/golem-stats/internal/stats"
)

func TestExportIcons(t *testing.T) {
	fx := newFixture(t)
	// The badges need nothing that was saved, not even the config directory.
	fx.app.getenv = func(string) string { return "" }
	dir := filepath.Join(t.TempDir(), "badges")
	out := fx.mustRun(t, cmdAchievements, "--icons", dir)

	want := map[string]string{}
	for _, a := range stats.Catalogue() {
		states := a.States()
		want[a.ID+".svg"] = stats.Badge(states[0])
		if len(a.Tiers) == 0 {
			want[a.ID+"-earned.svg"] = stats.Badge(states[1])
		}
		for i, tier := range a.Tiers {
			want[a.ID+"-"+tier+".svg"] = stats.Badge(states[i+1])
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got[e.Name()] = string(raw)
	}
	if !maps.Equal(got, want) {
		t.Errorf("files = %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
	assertOutput(t, out, []string{"Wrote " + strconv.Itoa(len(want)) + " badges to " + dir}, nil)
	for _, name := range []string{"ten-in-a-row.svg", "ten-in-a-row-gold.svg", "quick-fix-earned.svg", "polyglot.svg"} {
		if _, ok := got[name]; !ok {
			t.Errorf("no %s", name)
		}
	}
}

func TestExportIconsErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	taken := t.TempDir()
	if err := os.Mkdir(filepath.Join(taken, "ten-in-a-row.svg"), 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		args  []string
		usage bool
		want  string
	}{
		{name: "no directory", args: []string{"--icons="}, usage: true, want: "needs a directory"},
		{name: "negative days", args: []string{"--icons", "x", flagDays, "-1"}, usage: true, want: "negative"},
		{name: "directory is a file", args: []string{"--icons", file}, want: "badge directory"},
		{name: "badge cannot be written", args: []string{"--icons", taken}, want: "write a badge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			_, err := fx.run(append([]string{cmdAchievements}, tt.args...)...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
			if errors.Is(err, errUsage) != tt.usage {
				t.Errorf("usage error = %v, want %v", !tt.usage, tt.usage)
			}
		})
	}
}
