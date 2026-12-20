package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"
)

const manifestPath = "../plugin.yaml"

func readManifest(t *testing.T) ([]byte, struct{ Name, Version string }) {
	t.Helper()
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Name, Version string }
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return raw, m
}

func describeOut(args []string, manifest []byte) (string, string, int, bool) {
	var stdout, stderr bytes.Buffer
	code, handled := Describe(args, manifest, &stdout, &stderr)
	return stdout.String(), stderr.String(), code, handled
}

func checkPrintable(t *testing.T, what, s string, allowEmpty bool) {
	t.Helper()
	if s == "" && !allowEmpty {
		t.Errorf("%s is empty", what)
	}
	if len([]rune(s)) > describeMaxText || sanitizeLine(s, describeMaxText) != s {
		t.Errorf("%s is not one short printable line: %q", what, s)
	}
}

func checkCommands(t *testing.T, cmds []describeCommand, level int) {
	t.Helper()
	if level > describeMaxDepth && len(cmds) > 0 {
		t.Errorf("commands nested deeper than %d", describeMaxDepth)
	}
	names := map[string]bool{}
	for _, c := range cmds {
		if !validName(c.Name) || names[c.Name] || c.Name == describeHelp || c.Name == describeCompletion {
			t.Errorf("bad or duplicate command name %q", c.Name)
		}
		names[c.Name] = true
		checkPrintable(t, c.Name+" description", c.Description, false)
		if c.Args != nil && (c.Args.Min < 0 || (c.Args.Max != describeUnlimited && c.Args.Max < c.Args.Min)) {
			t.Errorf("%s has bad args %+v", c.Name, *c.Args)
		}
		checkFlags(t, c)
		checkCommands(t, c.Commands, level+1)
	}
}

func checkFlags(t *testing.T, c describeCommand) {
	t.Helper()
	names, shorts := map[string]bool{}, map[string]bool{}
	types := []string{typeBool, typeString, typeInt, typeFloat, typeDuration, typeStringSlice}
	for _, f := range c.Flags {
		if !validName(f.Name) || f.Name == describeHelp || names[f.Name] {
			t.Errorf("%s: bad or duplicate flag %q", c.Name, f.Name)
		}
		names[f.Name] = true
		if f.Shorthand != "" && (!describeShortRe.MatchString(f.Shorthand) || f.Shorthand == "h" || shorts[f.Shorthand]) {
			t.Errorf("%s: bad shorthand %q", c.Name, f.Shorthand)
		}
		shorts[f.Shorthand] = true
		if !slices.Contains(types, f.Type) {
			t.Errorf("%s: bad flag type %q", c.Name, f.Type)
		}
		checkPrintable(t, f.Name+" description", f.Description, true)
		checkPrintable(t, f.Name+" default", f.Default, true)
	}
}

func TestDescribeDocument(t *testing.T) {
	manifest, want := readManifest(t)
	stdout, stderr, code, handled := describeOut([]string{DescribeArg}, manifest)
	if !handled || code != ExitOK || stderr != "" {
		t.Fatalf("handled=%v code=%d stderr=%q", handled, code, stderr)
	}
	var doc describeDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, stdout)
	}
	if doc.Protocol != describeProtocol || doc.Name != want.Name || doc.Version != want.Version {
		t.Errorf("header = %q %q %q, want %q %q %q", doc.Protocol, doc.Name, doc.Version, describeProtocol, want.Name, want.Version)
	}
	checkCommands(t, doc.Commands, 1)
	var got []string
	for _, c := range doc.Commands {
		got = append(got, c.Name)
	}
	slices.Sort(got)
	wantNames := []string{"bump", "deconflict", "repo-version", "resolve", "update", "version"}
	if !slices.Equal(got, wantNames) {
		t.Errorf("commands = %v, want %v", got, wantNames)
	}
}

func TestDescribeNotHandled(t *testing.T) {
	cases := map[string][]string{
		"no args":            nil,
		"other command":      {"version"},
		"extra args after":   {DescribeArg, "extra"},
		"describe not first": {"version", DescribeArg},
		"flag":               {"--help"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, code, handled := describeOut(args, []byte("name: x\nversion: 1\n"))
			if handled || code != 0 || stdout != "" || stderr != "" {
				t.Fatalf("handled=%v code=%d stdout=%q stderr=%q", handled, code, stdout, stderr)
			}
		})
	}
}

func TestDescribeManifestErrors(t *testing.T) {
	cases := map[string]string{
		"empty":       "",
		"no name":     "version: 1.0.0\n",
		"no version":  "name: x\n",
		"blank value": "name:\nversion: 1.0.0\n",
		"nested only": "a:\n  name: x\n  version: 1\n",
	}
	for name, manifest := range cases {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, code, handled := describeOut([]string{DescribeArg}, []byte(manifest))
			if !handled || code != describeFailed || stdout != "" || !strings.Contains(stderr, "plugin.yaml has no top-level") {
				t.Fatalf("handled=%v code=%d stdout=%q stderr=%q", handled, code, stdout, stderr)
			}
		})
	}
}

func TestDescribeDoesNotRunActions(t *testing.T) {
	// Describing builds the tree but must never execute a command.
	_, _, code, handled := describeOut([]string{DescribeArg}, []byte("name: x\nversion: 1\n"))
	if !handled || code != ExitOK {
		t.Fatalf("handled=%v code=%d", handled, code)
	}
}

func TestScalar(t *testing.T) {
	cases := map[string]string{
		" 1.0.0":           "1.0.0",
		` "1.0.0"`:         "1.0.0",
		` '1.0.0'`:         "1.0.0",
		" 1.0.0 # comment": "1.0.0",
		` "a"b"`:           `a"b`,
		` "`:               `"`,
		"":                 "",
		` "mismatch'`:      `"mismatch'`,
	}
	for in, want := range cases {
		if got := scalar(in); got != want {
			t.Errorf("scalar(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestArgsFromUse(t *testing.T) {
	cases := []struct {
		use      string
		min, max int
	}{
		{"x", 0, 0},
		{"", 0, 0},
		{"x <a>", 1, 1},
		{"x <a> [b]", 1, 2},
		{"x [a]...", 0, describeUnlimited},
		{"x <a>... [b]", 1, describeUnlimited},
		{"x --flag [a]", 0, 1},
	}
	for _, tc := range cases {
		got := argsFromUse(tc.use)
		if got.Min != tc.min || got.Max != tc.max {
			t.Errorf("argsFromUse(%q) = %+v, want %d..%d", tc.use, *got, tc.min, tc.max)
		}
	}
}

func TestFlagType(t *testing.T) {
	cases := map[string]string{
		"bool": typeBool, "string": typeString, "duration": typeDuration,
		"stringSlice": typeStringSlice, "stringArray": typeStringSlice,
		"float32": typeFloat, "float64": typeFloat,
		"int": typeInt, "int64": typeInt, "uint": typeInt, "uint8": typeInt,
		"ip": typeString, "stringToString": typeString,
	}
	for in, want := range cases {
		if got := flagType(in); got != want {
			t.Errorf("flagType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitizeLine(t *testing.T) {
	long := strings.Repeat("a", describeMaxText+10)
	cases := []struct{ name, in, want string }{
		{"plain", "hello", "hello"},
		{"control", "a\x1b[31mb\nc", "a [31mb c"},
		{"trim", "  x  ", "x"},
		{"invalid utf8", "a\xffb", "a b"},
		{"truncate", long, long[:describeMaxText]},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		if got := sanitizeLine(tc.in, describeMaxText); got != tc.want {
			t.Errorf("%s: sanitizeLine = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDescribeChildrenFiltering(t *testing.T) {
	root := &cobra.Command{Use: "root"}
	deep := &cobra.Command{Use: "l3", Short: "three", Run: func(*cobra.Command, []string) {}}
	deeper := &cobra.Command{Use: "l4", Short: "four", Run: func(*cobra.Command, []string) {}}
	l2 := &cobra.Command{Use: "l2", Short: "two", Run: func(*cobra.Command, []string) {}}
	l1 := &cobra.Command{Use: "l1", Run: func(*cobra.Command, []string) {}}
	deep.AddCommand(deeper)
	l2.AddCommand(deep)
	l1.AddCommand(l2)
	root.AddCommand(
		l1,
		&cobra.Command{Use: "Bad", Short: "uppercase", Run: func(*cobra.Command, []string) {}},
		&cobra.Command{Use: "hidden", Hidden: true, Run: func(*cobra.Command, []string) {}},
		&cobra.Command{Use: "help", Short: "h", Run: func(*cobra.Command, []string) {}},
		&cobra.Command{Use: "completion", Short: "c", Run: func(*cobra.Command, []string) {}},
		&cobra.Command{Use: "norun", Short: "no action"},
	)
	got := describeChildren(root, 1)
	if len(got) != 1 || got[0].Name != "l1" {
		t.Fatalf("top level = %+v", got)
	}
	if got[0].Description != "l1" {
		t.Errorf("empty Short should fall back to the name, got %q", got[0].Description)
	}
	if len(got[0].Commands) != 1 || len(got[0].Commands[0].Commands) != 1 {
		t.Fatalf("nesting = %+v", got[0])
	}
	if l3 := got[0].Commands[0].Commands[0]; l3.Name != "l3" || len(l3.Commands) != 0 {
		t.Errorf("depth limit not applied: %+v", l3)
	}
	if out := describeChildren(root, describeMaxDepth+1); len(out) != 0 || out == nil {
		t.Errorf("past the depth limit want empty non-nil, got %#v", out)
	}
}

func TestDescribeFlagsMapping(t *testing.T) {
	set := pflag.NewFlagSet("t", pflag.ContinueOnError)
	set.BoolP("dry-run", "n", false, "dry run")
	set.String("name", "x\x07y", "the name")
	set.Duration("wait", time.Second, "wait")
	set.Float64("ratio", 1.5, "ratio")
	set.StringArray("tags", nil, "tags")
	set.Bool("Bad", false, "uppercase name")
	set.Bool("secret", false, "hidden")
	_ = set.MarkHidden("secret")
	set.BoolP("help", "h", false, "help")
	set.BoolP("verbose", "!", false, "bad shorthand")

	byName := map[string]describeFlag{}
	for _, f := range describeFlags(set) {
		byName[f.Name] = f
	}
	want := map[string]describeFlag{
		"dry-run": {Name: "dry-run", Shorthand: "n", Type: typeBool, Description: "dry run", Default: "false"},
		"name":    {Name: "name", Type: typeString, Description: "the name", Default: "x y"},
		"wait":    {Name: "wait", Type: typeDuration, Description: "wait", Default: "1s"},
		"ratio":   {Name: "ratio", Type: typeFloat, Description: "ratio", Default: "1.5"},
		"tags":    {Name: "tags", Type: typeStringSlice, Description: "tags", Default: "[]"},
		"verbose": {Name: "verbose", Type: typeBool, Description: "bad shorthand", Default: "false"},
	}
	if len(byName) != len(want) {
		t.Fatalf("flags = %+v", byName)
	}
	for name, w := range want {
		if byName[name] != w {
			t.Errorf("%s = %+v, want %+v", name, byName[name], w)
		}
	}
}

func TestShorthandOfDuplicate(t *testing.T) {
	used := map[string]bool{}
	a := &pflag.Flag{Shorthand: "n"}
	b := &pflag.Flag{Shorthand: "n"}
	if shorthandOf(a, used) != "n" || shorthandOf(b, used) != "" {
		t.Fatal("a duplicate shorthand must be dropped")
	}
}
