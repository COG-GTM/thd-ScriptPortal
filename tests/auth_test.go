package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/homedepot/ScriptPortal/endpoints/auth"
)

func TestConfigureRejectsMissingCredentials(t *testing.T) {
	for _, spec := range []string{"", " , ", "alice", "alice:", ":pw"} {
		if err := auth.Configure(spec); err == nil {
			t.Errorf("Configure(%q) succeeded, want error", spec)
		}
	}
}

func TestRequireBlocksUnauthenticatedRequests(t *testing.T) {
	if err := auth.Configure("alice:alice-test-pw"); err != nil {
		t.Fatal(err)
	}
	called := false
	handler := auth.Require(func(w http.ResponseWriter, r *http.Request) { called = true })

	for _, creds := range [][2]string{{"", ""}, {"alice", "wrong"}, {"mallory", "alice-test-pw"}} {
		called = false
		r := httptest.NewRequest("GET", "/", nil)
		if creds[0] != "" {
			r.SetBasicAuth(creds[0], creds[1])
		}
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != http.StatusUnauthorized || called {
			t.Errorf("creds %v: status = %d, handler called = %v; want 401 and not called", creds, w.Code, called)
		}
		if w.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("creds %v: missing WWW-Authenticate header", creds)
		}
	}

	r := httptest.NewRequest("GET", "/", nil)
	r.SetBasicAuth("alice", "alice-test-pw")
	handler(httptest.NewRecorder(), r)
	if !called {
		t.Error("handler not called for valid credentials")
	}
}
