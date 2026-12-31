//go:build sqlite

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDesignerSession(t *testing.T) {
	const host = "127.0.0.1:8081"
	const origin = "http://" + host
	h := protect(host, "secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credential reached provider")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		method, host, origin, password string
		want                           int
	}{
		{"GET", host, "", "", 401},
		{"GET", host, "", "wrong", 401},
		{"GET", host, "", "secret", 204},
		{"GET", "other.test", "", "secret", 403},
		{"POST", host, "", "secret", 403},
		{"POST", host, "https://other.test", "secret", 403},
		{"POST", host, origin, "wrong", 401},
		{"POST", host, origin, "secret", 204},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+"/api/halyard/", nil)
		if tc.password != "" {
			r.SetBasicAuth("sail", tc.password)
		}
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%+v got %d", tc, w.Code)
		}
	}
}
