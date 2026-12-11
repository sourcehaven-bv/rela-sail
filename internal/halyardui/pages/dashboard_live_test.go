package pages

import (
	"testing"

	"github.com/Sourcehaven-BV/rela/pkg/uihost"
)

// A dashboard keeps at most maxHeavyLive diagram subscriptions, so rela does
// not refuse its watch; light ones all stay.
func TestCapHeavyLive(t *testing.T) {
	subs := []uihost.LiveSub{
		{Key: "dashboard", Path: "/api/v1/_dashboard?name=x"},
		{Key: "card:0", Path: "/api/v1/_dashboard/card?card=0"},
		{Key: "search:1", Path: "/api/v1/_search?q=a&group_by=status"},
		{Key: "search:2", Path: "/api/v1/_search?q=a&limit=5"},
		{Key: "records:3", Path: "/api/v1/_records/hours/_aggregate"},
		{Key: "records:4", Path: "/api/v1/_records/hours/_aggregate?owner=x"},
	}
	got := capHeavyLive(subs)
	var keys []string
	for _, s := range got {
		keys = append(keys, s.Key)
	}
	want := []string{"dashboard", "card:0", "search:2", "records:4"}
	if len(keys) != len(want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
	}
}
