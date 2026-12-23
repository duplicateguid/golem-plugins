package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// golemLayoutFile is the file at a repository's root in which it renames the
// directories Golem looks in.
const golemLayoutFile = ".golem.yaml"

// defaultChartDir holds the charts of a repository that does not rename it.
const defaultChartDir = "helm-charts"

// chartDirRe is the text gol accepts for a directory. It also keeps the value
// safe to write into a gitattributes pattern.
var chartDirRe = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*(/[A-Za-z0-9_.][A-Za-z0-9_.-]*)*$`)

// repoChartDir returns the chart directory of the repository around the current
// directory: dirs.helm-charts of its golemLayoutFile, else defaultChartDir.
func repoChartDir() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		// A bare repository has no working tree to read the file from.
		return defaultChartDir, nil //nolint:nilerr // not being in a repository is reported by gitPath
	}
	data, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), golemLayoutFile))
	if errors.Is(err, fs.ErrNotExist) {
		return defaultChartDir, nil
	}
	if err != nil {
		return "", err
	}
	dir, err := parseChartDir(data)
	if err != nil {
		return "", fmt.Errorf("%s: %w", golemLayoutFile, err)
	}
	return dir, nil
}

// parseChartDir reads the chart directory out of a layout file. Keys it does not
// know are left for gol to judge.
func parseChartDir(data []byte) (string, error) {
	var layout struct {
		Dirs struct {
			HelmCharts string `yaml:"helm-charts"`
		} `yaml:"dirs"`
	}
	if err := yaml.Unmarshal(data, &layout); err != nil {
		return "", err
	}
	dir := strings.TrimSuffix(strings.TrimPrefix(layout.Dirs.HelmCharts, "./"), "/")
	if dir == "" {
		return defaultChartDir, nil
	}
	if !chartDirRe.MatchString(dir) || path.Clean(dir) != dir || dir == "." || !filepath.IsLocal(dir) {
		return "", fmt.Errorf("dirs.helm-charts: %q is not a directory inside the repository", dir)
	}
	return dir, nil
}
