package semver

import (
	"errors"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    Version
		wantErr bool
	}{
		{name: "plain", in: "1.2.3", want: Version{Major: 1, Minor: 2, Patch: 3}},
		{name: "leading v", in: "v2.0.1", want: Version{Major: 2, Patch: 1}},
		{name: "whitespace", in: "  1.0.0  ", want: Version{Major: 1}},
		{name: "prerelease", in: "1.2.3-rc.1", want: Version{Major: 1, Minor: 2, Patch: 3, Pre: "rc.1"}},
		{name: "build single", in: "1.2.3+build.5", want: Version{Major: 1, Minor: 2, Patch: 3, Build: "build.5"}},
		{name: "build dotted", in: "1.0.0+build.1.2.3", want: Version{Major: 1, Build: "build.1.2.3"}},
		{name: "build digits only", in: "1.0.0+001", want: Version{Major: 1, Build: "001"}},
		{name: "build with hyphens", in: "1.0.0+exp.sha-1", want: Version{Major: 1, Build: "exp.sha-1"}},
		{name: "prerelease and build", in: "1.2.3-alpha+sha", want: Version{Major: 1, Minor: 2, Patch: 3, Pre: "alpha", Build: "sha"}},
		{name: "leading v with build", in: "v1.0.0+meta", want: Version{Major: 1, Build: "meta"}},
		{name: "empty", in: "", wantErr: true},
		{name: "too few parts", in: "1.2", wantErr: true},
		{name: "too many parts", in: "1.2.3.4", wantErr: true},
		{name: "non numeric", in: "1.x.0", wantErr: true},
		{name: "negative", in: "1.-2.0", wantErr: true},
		{name: "empty prerelease", in: "1.2.3-", wantErr: true},
		{name: "empty build", in: "1.0.0+", wantErr: true},
		{name: "empty build segment", in: "1.0.0+a..b", wantErr: true},
		{name: "build illegal char", in: "1.0.0+bad@char", wantErr: true},
		{name: "build illegal space", in: "1.0.0+bad char", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) = %v, want error", tt.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseFile(t *testing.T) {
	unmarshal := func(b []byte, v any) error { return yaml.Unmarshal(b, v) }
	tests := []struct {
		name    string
		content string
		want    Version
		wantErr bool
	}{
		{name: "scalar", content: "version: 1.4.0\n", want: Version{Major: 1, Minor: 4}},
		{name: "scalar with pre", content: "version: 2.0.0-rc.1\n", want: Version{Major: 2, Pre: "rc.1"}},
		{name: "scalar with build", content: "version: 1.0.0+sha.1234\n", want: Version{Major: 1, Build: "sha.1234"}},
		{name: "scalar with pre and build", content: "version: 1.0.0-beta+exp\n", want: Version{Major: 1, Pre: "beta", Build: "exp"}},
		{name: "split fields", content: "major: 1\nminor: 2\npatch: 5\n", want: Version{Major: 1, Minor: 2, Patch: 5}},
		{name: "split fields with build", content: "major: 1\nminor: 2\npatch: 0\nbuild: sha-abc\n", want: Version{Major: 1, Minor: 2, Build: "sha-abc"}},
		{name: "partial split fields", content: "minor: 3\n", want: Version{Minor: 3}},
		{name: "scalar wins over split", content: "version: 9.9.9\nmajor: 1\n", want: Version{Major: 9, Minor: 9, Patch: 9}},
		{name: "invalid yaml", content: "version: [oops\n", wantErr: true},
		{name: "invalid scalar", content: "version: not-a-version\n", wantErr: true},
		{name: "no version", content: "name: foo\n", wantErr: true},
		{name: "split fields invalid build", content: "major: 1\nbuild: bad@char\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseFile([]byte(tt.content), unmarshal)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseFile(%q) = %v, want error", tt.content, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseFile(%q) unexpected error: %v", tt.content, err)
			}
			if got != tt.want {
				t.Fatalf("ParseFile(%q) = %+v, want %+v", tt.content, got, tt.want)
			}
		})
	}
}

func TestParseFileUnmarshalError(t *testing.T) {
	sentinel := errors.New("boom")
	_, err := ParseFile([]byte("x"), func([]byte, any) error { return sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatalf("ParseFile error = %v, want wrapped %v", err, sentinel)
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want int
	}{
		{name: "equal", a: "1.2.3", b: "1.2.3", want: 0},
		{name: "major less", a: "1.0.0", b: "2.0.0", want: -1},
		{name: "major greater", a: "3.0.0", b: "2.9.9", want: 1},
		{name: "minor less", a: "1.1.0", b: "1.2.0", want: -1},
		{name: "minor greater", a: "1.3.0", b: "1.2.9", want: 1},
		{name: "patch less", a: "1.2.3", b: "1.2.4", want: -1},
		{name: "patch greater", a: "1.2.5", b: "1.2.4", want: 1},
		{name: "release outranks prerelease", a: "1.2.3", b: "1.2.3-rc.1", want: 1},
		{name: "prerelease below release", a: "1.2.3-rc.1", b: "1.2.3", want: -1},
		{name: "numeric prerelease order", a: "1.0.0-1", b: "1.0.0-2", want: -1},
		{name: "numeric below alphanumeric", a: "1.0.0-1", b: "1.0.0-alpha", want: -1},
		{name: "alphanumeric above numeric", a: "1.0.0-alpha", b: "1.0.0-1", want: 1},
		{name: "alphanumeric order", a: "1.0.0-alpha", b: "1.0.0-beta", want: -1},
		{name: "fewer identifiers less", a: "1.0.0-alpha", b: "1.0.0-alpha.1", want: -1},
		{name: "more identifiers greater", a: "1.0.0-alpha.1", b: "1.0.0-alpha", want: 1},
		{name: "equal prerelease", a: "1.0.0-rc.1", b: "1.0.0-rc.1", want: 0},
		{name: "build ignored equal", a: "1.0.0+build.1", b: "1.0.0+build.2", want: 0},
		{name: "build ignored with pre equal", a: "1.0.0-rc.1+sha.abc", b: "1.0.0-rc.1+sha.def", want: 0},
		{name: "build does not affect pre ordering", a: "1.0.0-alpha+build", b: "1.0.0", want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := mustParse(t, tt.a)
			b := mustParse(t, tt.b)
			if got := Compare(a, b); got != tt.want {
				t.Fatalf("Compare(%q,%q) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestString(t *testing.T) {
	tests := []struct {
		name string
		v    Version
		want string
	}{
		{name: "plain", v: Version{Major: 1, Minor: 2, Patch: 3}, want: "1.2.3"},
		{name: "with pre", v: Version{Major: 1, Pre: "rc.1"}, want: "1.0.0-rc.1"},
		{name: "with build", v: Version{Major: 1, Minor: 2, Patch: 3, Build: "sha.abc"}, want: "1.2.3+sha.abc"},
		{name: "with pre and build", v: Version{Major: 2, Pre: "beta", Build: "exp.1"}, want: "2.0.0-beta+exp.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.v.String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseRoundTrip(t *testing.T) {
	cases := []string{
		"1.2.3",
		"1.0.0-rc.1",
		"1.2.3+sha.abc",
		"1.0.0-beta+exp.1",
		"0.0.0+001",
	}
	for _, s := range cases {
		t.Run(s, func(t *testing.T) {
			v, err := Parse(s)
			if err != nil {
				t.Fatalf("Parse(%q): %v", s, err)
			}
			if got := v.String(); got != s {
				t.Fatalf("round-trip: Parse(%q).String() = %q", s, got)
			}
		})
	}
}

func mustParse(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}
