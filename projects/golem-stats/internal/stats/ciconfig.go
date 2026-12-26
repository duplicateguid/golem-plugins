package stats

import (
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// CIDetail is how much of the security scans of CI runs is kept, which the
// stats.ci.detail key of .golem.yaml sets.
type CIDetail string

// The values of stats.ci.detail.
const (
	// DetailSummary is the default: counts, without the findings.
	DetailSummary CIDetail = "summary"
	// DetailFull also keeps the ids and packages of the findings.
	DetailFull CIDetail = "full"
)

// ParseCIDetail reads a detail level. Anything but the two levels, as they are
// written, is an error, and comes with DetailSummary.
func ParseCIDetail(value string) (CIDetail, error) {
	switch d := CIDetail(value); d {
	case DetailSummary, DetailFull:
		return d, nil
	}
	return DetailSummary, fmt.Errorf("%q is not a detail level; use %q or %q", value, DetailSummary, DetailFull)
}

// ReadCIDetail returns stats.ci.detail of the .golem.yaml at path. A file that
// does not exist, or does not set the key, has DetailSummary. So has one that
// cannot be read, together with an error that says why.
//
// gol checks the whole file. Only this key is read here, so that the keys of a
// newer gol are no reason to stop.
func ReadCIDetail(path string) (CIDetail, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DetailSummary, nil
	}
	if err != nil {
		return DetailSummary, fmt.Errorf("failed to read the layout file: %w", err)
	}
	var file struct {
		Stats struct {
			CI struct {
				Detail string `yaml:"detail"`
			} `yaml:"ci"`
		} `yaml:"stats"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return DetailSummary, fmt.Errorf("failed to read %s: %w", path, err)
	}
	if file.Stats.CI.Detail == "" {
		return DetailSummary, nil
	}
	detail, err := ParseCIDetail(file.Stats.CI.Detail)
	if err != nil {
		return detail, fmt.Errorf("%s: stats.ci.detail: %w", path, err)
	}
	return detail, nil
}
