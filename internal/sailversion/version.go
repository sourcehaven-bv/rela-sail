// Package sailversion separates the runtime version from the ui.sail schema version.
package sailversion

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
	"gopkg.in/yaml.v3"
)

// Development builds declare the compatibility level they implement.
// Release builds replace Version. PR builds also stamp PR and Commit.
var Version = "0.1.0"
var PR, Commit string

const Releases = "https://github.com/sourcehaven-bv/rela-sail/releases/latest"
const Pulls = "https://github.com/sourcehaven-bv/rela-sail/pull/"

type Incompatible struct{ Message, URL string }

func (e *Incompatible) Error() string { return e.Message + " " + e.URL }

var numeric = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func Check(requirement string) error {
	if requirement == "" {
		return nil
	}
	want := strings.TrimPrefix(requirement, ">=")
	if want == requirement || !numeric.MatchString(want) {
		return errors.New("ui.sail.requires must look like >=1.4.0")
	}
	if numeric.MatchString(Version) {
		have := strings.Split(Version, ".")
		for i, part := range strings.Split(want, ".") {
			if have[i] == part {
				continue
			}
			if len(have[i]) > len(part) || len(have[i]) == len(part) && have[i] > part {
				return nil
			}
			return update(want)
		}
		return nil
	}
	return update(want)
}

func update(want string) error {
	return &Incompatible{fmt.Sprintf("This project requires Sail %s or newer. You have %s.", want, Version), Releases}
}

func Requirement(app []byte) (string, error) {
	var cfg struct {
		UI struct {
			Sail struct {
				Requires string `yaml:"requires"`
			} `yaml:"sail"`
		} `yaml:"ui"`
	}
	if err := yaml.Unmarshal(app, &cfg); err != nil {
		return "", err
	}
	return cfg.UI.Sail.Requires, nil
}

func Inspect(ctx context.Context, path string) (relaapp.ProjectInfo, error) {
	info, err := relaapp.InspectProject(ctx, path)
	if err != nil {
		return info, err
	}
	if p := info.Preview; p != nil && (p.RuntimePR != 0 || p.RuntimeCommit != "") {
		if p.RuntimePR < 1 {
			return info, errors.New("invalid Sail PR number")
		}
		id := strconv.Itoa(p.RuntimePR)
		if PR != id || p.RuntimeCommit != "" && Commit != p.RuntimeCommit {
			return info, &Incompatible{"This preview requires the desktop build from Sail PR #" + id + ".", Pulls + id + "/checks"}
		}
	}
	req, err := Requirement(info.App)
	if err != nil {
		return info, err
	}
	return info, Check(req)
}

func Server(ctx context.Context, path string) error {
	info, err := Inspect(ctx, path)
	if err == nil && info.Preview != nil {
		return errors.New("open previews with Sail Desktop or the local terminal client")
	}
	return err
}
