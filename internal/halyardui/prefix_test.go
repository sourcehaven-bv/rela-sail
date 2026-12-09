package halyardui

import (
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// The security middleware names the binding's path itself (it cannot import
// this package); the two must agree, or native clients lose their dev
// exemption or another path gains it.
func TestPrefixMatchesSecurityPath(t *testing.T) {
	if Prefix != uihost.HalyardPath {
		t.Fatalf("Prefix %q != uihost.HalyardPath %q", Prefix, uihost.HalyardPath)
	}
}
