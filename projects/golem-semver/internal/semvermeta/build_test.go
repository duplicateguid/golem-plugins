package semvermeta

import "testing"

func TestIsValidBuild(t *testing.T) {
	tests := []struct {
		name  string
		build string
		want  bool
	}{
		{name: "single identifier", build: "build", want: true},
		{name: "dotted identifiers", build: "build.1.sha-abc", want: true},
		{name: "digits only", build: "001", want: true},
		{name: "empty", build: "", want: false},
		{name: "empty identifier", build: "build..1", want: false},
		{name: "leading dot", build: ".build", want: false},
		{name: "trailing dot", build: "build.", want: false},
		{name: "space", build: "bad char", want: false},
		{name: "underscore", build: "bad_char", want: false},
		{name: "unicode", build: "build.é", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsValidBuild(tt.build); got != tt.want {
				t.Fatalf("IsValidBuild(%q) = %v, want %v", tt.build, got, tt.want)
			}
		})
	}
}

func TestIsValidPrerelease(t *testing.T) {
	tests := []struct {
		name string
		pre  string
		want bool
	}{
		{name: "single identifier", pre: "alpha", want: true},
		{name: "dotted identifiers", pre: "rc.1", want: true},
		{name: "hyphen in identifier", pre: "0.3.7-alpha", want: true},
		{name: "numeric zero", pre: "0", want: true},
		{name: "alnum with digits", pre: "alpha1", want: true},
		{name: "empty", pre: "", want: false},
		{name: "leading zero numeric", pre: "01", want: false},
		{name: "leading zero in dotted", pre: "rc.01", want: false},
		{name: "empty identifier", pre: "alpha..1", want: false},
		{name: "leading dot", pre: ".alpha", want: false},
		{name: "trailing dot", pre: "alpha.", want: false},
		{name: "space", pre: "bad char", want: false},
		{name: "underscore", pre: "bad_char", want: false},
		{name: "unicode", pre: "alphaé", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsValidPrerelease(tt.pre); got != tt.want {
				t.Fatalf("IsValidPrerelease(%q) = %v, want %v", tt.pre, got, tt.want)
			}
		})
	}
}
