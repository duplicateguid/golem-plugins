package manifest

import "testing"

func TestMatchGlob(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		pattern string
		path    string
		want    bool
	}{
		{"exact match", "a/b/c.go", "a/b/c.go", true},
		{"exact mismatch", "a/b/c.go", "a/b/d.go", false},
		{"star within segment", "a/*.go", "a/main.go", true},
		{"star does not cross slash", "a/*.go", "a/b/main.go", false},
		{"star stops at separator", "a/*", "a/b/c", false},
		{"double star spans segments", "a/**", "a/b/c/d.go", true},
		{"double star trailing empty remainder", "**", "anything/at/all", true},
		{"double star in middle", "a/**/c.go", "a/b/x/c.go", true},
		{"double star middle no match", "a/**/c.go", "a/b/x/d.go", false},
		{"question matches one char", "a/?.go", "a/x.go", true},
		{"question does not match slash", "a/?.go", "a//go", false},
		{"question needs a char", "a/?", "a/", false},
		{"pattern longer than path", "abc", "ab", false},
		{"path longer than literal pattern", "ab", "abc", false},
		{"empty pattern empty path", "", "", true},
		{"empty pattern nonempty path", "", "x", false},
		{"double star then literal not found", "**/z.go", "a/b/c.go", false},
		{"single star exhausts without match", "a*", "b", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := MatchGlob(tc.pattern, tc.path); got != tc.want {
				t.Fatalf("MatchGlob(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
			}
		})
	}
}
