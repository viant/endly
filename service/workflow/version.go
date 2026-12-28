package workflow

import (
	"fmt"
	"strings"

	"github.com/viant/endly"
	"golang.org/x/mod/semver"
)

// CheckMinEndlyVersion validates an entry workflow's optional minimum against
// the same embedded version shown by endly -v.
func CheckMinEndlyVersion(minimum string) error {
	return checkMinEndlyVersion(minimum, endly.GetVersion())
}

func checkMinEndlyVersion(minimum, current string) error {
	if minimum == "" {
		return nil
	}
	normalize := func(value string) string {
		return "v" + strings.TrimPrefix(strings.TrimSpace(value), "v")
	}
	required, running := normalize(minimum), normalize(current)
	if !semver.IsValid(required) {
		return fmt.Errorf("invalid minEndlyVersion %q, expected a semantic version such as 0.96.2", minimum)
	}
	if !semver.IsValid(running) {
		return fmt.Errorf("cannot verify minEndlyVersion %q against Endly version %q", minimum, current)
	}
	if semver.Compare(running, required) < 0 {
		return fmt.Errorf("requires Endly >= %s (minEndlyVersion), running %s", required, running)
	}
	return nil
}
