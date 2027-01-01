package sailconf

import "testing"

func TestCheckDetail(t *testing.T) {
	section := DetailField{Property: "due", Place: "section", Section: "Dates"}
	for _, fields := range [][]DetailField{
		{{Place: "summary"}},
		{section, section},
		{section, {Property: "start", Place: "section", Section: "Dates", Collapsed: true}},
		{{Property: "start", Place: "section", Section: "  "}},
		{{Property: "start", Place: "quick", Collapsed: true}},
		{{Property: "start", Place: "edit", Edit: true}},
		{{Property: "start", Place: "other"}},
	} {
		if CheckDetail(fields) == nil {
			t.Errorf("accepted invalid layout %+v", fields)
		}
	}
}
