package halyardui_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	halyard "github.com/vloothuis-lieuwes/halyard/go"
)

func TestACL_PrivatePlacement(t *testing.T) {
	base, _ := aclServer(t, factsFiles(""))
	res := as(t, "alice", http.MethodPost, base+"/api/v1/_piles", `{"name":"Private","items":["TSK-1","PRJ-1"]}`)
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var pile struct{ ID string }
	if res.StatusCode != http.StatusCreated || json.Unmarshal(data, &pile) != nil {
		t.Fatal(res.StatusCode, string(data))
	}
	path := "/pile/" + pile.ID
	rows := func() []string {
		t.Helper()
		p, raw := pageAs(t, base, "alice", path)
		var ids []string
		for _, b := range p.Blocks {
			if strings.HasPrefix(b.ID, "task/") || strings.HasPrefix(b.ID, "project/") {
				ids = append(ids, b.ID)
			}
		}
		if len(ids) != 2 {
			t.Fatal(raw)
		}
		return ids
	}
	ids := rows()
	if out := submitAs(t, base, "alice", halyard.Submit{Path: path, Action: "move", Subject: ids[1], Target: "rows", Values: map[string]any{"before": ids[0]}}); out.Outcome != halyard.Stored {
		t.Fatalf("%+v %s", out, data)
	}
	if rows()[0] != ids[1] {
		t.Fatal("order not applied")
	}
	// A drop past the last row sends no before value.
	if out := submitAs(t, base, "alice", halyard.Submit{Path: path, Action: "move", Subject: ids[1], Target: "rows"}); out.Outcome != halyard.Stored {
		t.Fatalf("%+v", out)
	}
	if got := rows(); got[1] != ids[1] {
		t.Fatalf("move to bottom: %v", got)
	}
}
