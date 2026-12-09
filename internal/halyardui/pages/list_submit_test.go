package pages

import (
	"context"
	"fmt"
	"net/url"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

// Assign sends at most assignChunk ids per request and turns rela's refused
// results into warnings.
func TestListSubmit_AssignChunksAndWarns(t *testing.T) {
	f := newFakeAPI()
	var sizes []int
	f.handlers["POST /api/v1/_assign"] = func(_ url.Values, body map[string]any) (any, error) {
		ids, _ := body["entities"].([]any)
		sizes = append(sizes, len(ids))
		var res []map[string]any
		for _, id := range ids {
			ok := id != "T-7"
			res = append(res, map[string]any{"id": id, "ok": ok, "code": map[bool]string{false: "forbidden"}[ok]})
		}
		return map[string]any{"results": res}, nil
	}
	ids := make([]string, 0, 250)
	for i := range 250 {
		ids = append(ids, fmt.Sprintf("T-%d", i))
	}
	ls := &listSubmit{api: f, l: &listDef{id: "l"}}
	out, err := ls.assign(context.Background(), ids, "list")
	if err != nil || out.Outcome != halyard.Stored {
		t.Fatalf("assign = %+v %v", out, err)
	}
	if fmt.Sprint(sizes) != "[100 100 50]" {
		t.Fatalf("chunks = %v, want [100 100 50]", sizes)
	}
	if len(out.Warnings) != 1 || out.Warnings[0].Subject != "T-7" {
		t.Fatalf("warnings = %+v, want one for T-7", out.Warnings)
	}
}
