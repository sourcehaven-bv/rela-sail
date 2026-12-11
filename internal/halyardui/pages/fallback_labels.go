package pages

import (
	"context"

	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
)

// FallbackLabels are the words the components' code fallbacks write into
// an entry@1, in the language set on ctx (English when none is).
func FallbackLabels(ctx context.Context) vocab.Labels {
	l := langOf(ctx)
	return vocab.Labels{
		Key:       T(l, "Key"),
		Value:     T(l, "Value"),
		Current:   T(l, "Current"),
		Author:    T(l, "Author"),
		At:        T(l, "At"),
		Reactions: T(l, "Reactions"),
		Status:    T(l, "Status"),
		Running:   T(l, "running"),
		Succeeded: T(l, "succeeded"),
		Failed:    T(l, "failed"),
		Agent:     T(l, "agent"),
		Edited:    T(l, "edited"),
		To:        T(l, "to"),
		EarlierLines: func(n int64) string {
			return Tf(l, "(%d earlier lines)", n)
		},
	}
}
