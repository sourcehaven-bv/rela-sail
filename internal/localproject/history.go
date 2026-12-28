//go:build sailapple

package localproject

import "github.com/Sourcehaven-BV/rela/pkg/relaapp"

// History provides version tags for the embedded personal workspace.
func (p *Project) History() relaapp.LocalHistory { return p.project }
