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
	// DetailFull is the default: the counts, and the ids and packages of the
	// findings.
	DetailFull CIDetail = "full"
	// DetailSummary keeps the counts without the findings.
	DetailSummary CIDetail = "summary"
)

// CICard is what the card of the CI runs draws, which the stats.ci.card key of
// .golem.yaml sets.
type CICard string

// The values of stats.ci.card.
const (
	// CardSummary is the default: the short card.
	CardSummary CICard = "summary"
	// CardFull asks for every section of the stats.
	CardFull CICard = "full"
)

// The keys of .golem.yaml, as the errors name them.
const (
	keyCIDetail = "stats.ci.detail"
	keyCICard   = "stats.ci.card"
)

// CIOptions is what stats.ci of .golem.yaml sets. The two are independent.
type CIOptions struct {
	Detail CIDetail
	Card   CICard
}

// DefaultCIOptions is what a repository that sets nothing has.
func DefaultCIOptions() CIOptions {
	return CIOptions{Detail: DetailFull, Card: CardSummary}
}

// ParseCIDetail reads a detail level. Anything but the two levels, as they are
// written, is an error, and comes with the default, DetailFull.
func ParseCIDetail(value string) (CIDetail, error) {
	return parseChoice("detail level", value, DetailFull, DetailSummary)
}

// ParseCICard reads what the card draws. Anything but the two values, as they
// are written, is an error, and comes with the default, CardSummary.
func ParseCICard(value string) (CICard, error) {
	return parseChoice("card", value, CardSummary, CardFull)
}

// parseChoice reads a value that is def or other. Anything else is an error
// that calls it a what, and comes with def.
func parseChoice[T ~string](what, value string, def, other T) (T, error) {
	if v := T(value); v == def || v == other {
		return v, nil
	}
	return def, fmt.Errorf("%q is not a %s; use %q or %q", value, what, def, other)
}

// ciKeys holds the values of stats.ci as they are written, so that one that
// cannot be used does not hide the other.
type ciKeys struct {
	Detail yaml.Node `yaml:"detail"`
	Card   yaml.Node `yaml:"card"`
}

// ReadCIOptions returns stats.ci of the .golem.yaml at path. A key has its
// default when the file does not exist or does not set it.
//
// detailErr and cardErr say why the file could not be used for a key, which
// then has its default too. A value that is not allowed concerns its key only.
// A file that cannot be read or parsed concerns both.
func ReadCIOptions(path string) (opts CIOptions, detailErr, cardErr error) {
	keys, err := readCIKeys(path)
	if err != nil {
		return DefaultCIOptions(), err, err
	}
	def := DefaultCIOptions()
	opts.Detail, detailErr = readCIKey(path, keyCIDetail, keys.Detail, def.Detail, ParseCIDetail)
	opts.Card, cardErr = readCIKey(path, keyCICard, keys.Card, def.Card, ParseCICard)
	return opts, detailErr, cardErr
}

// readCIKeys reads stats.ci of the file at path. A file that does not exist has
// no keys.
//
// gol checks the whole file. Only these keys are read here, so that the keys of
// a newer gol are no reason to stop.
func readCIKeys(path string) (ciKeys, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ciKeys{}, nil
	}
	if err != nil {
		return ciKeys{}, fmt.Errorf("failed to read the layout file: %w", err)
	}
	var file struct {
		Stats struct {
			CI ciKeys `yaml:"ci"`
		} `yaml:"stats"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return ciKeys{}, fmt.Errorf("failed to read %s: %w", path, err)
	}
	return file.Stats.CI, nil
}

// readCIKey reads the value of one key with parse. A key that is not there, or
// has no value, is def.
func readCIKey[T ~string](path, key string, node yaml.Node, def T, parse func(string) (T, error)) (T, error) {
	var value string
	if !node.IsZero() {
		if err := node.Decode(&value); err != nil {
			return def, fmt.Errorf("%s: %s: %w", path, key, err)
		}
	}
	if value == "" {
		return def, nil
	}
	v, err := parse(value)
	if err != nil {
		return v, fmt.Errorf("%s: %s: %w", path, key, err)
	}
	return v, nil
}
