package scriptrunner

import (
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homedepot/ScriptPortal/endpoints/auth"
)

// setupMarkerScript configures a single script that creates a marker file when it runs.
func setupMarkerScript(t *testing.T, allowedUsers []string) (marker string) {
	dir, err := ioutil.TempDir("", "scriptportal-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	marker = filepath.Join(dir, "executed")
	scriptPath := filepath.Join(dir, "marker.sh")
	if err := ioutil.WriteFile(scriptPath, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0755); err != nil {
		t.Fatal(err)
	}
	configuredScripts = []script{{Name: "marker", FilePath: scriptPath, AllowedUsers: allowedUsers}}
	if err := auth.Configure("alice:alice-test-pw,bob:bob-test-pw"); err != nil {
		t.Fatal(err)
	}
	realEUID := currentEUID
	currentEUID = func() int { return 1000 }
	t.Cleanup(func() { currentEUID = realEUID })
	return marker
}

func postScript(name, user, password string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/script/"+name, strings.NewReader("outputFileName=out"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if user != "" {
		r.SetBasicAuth(user, password)
	}
	w := httptest.NewRecorder()
	ScriptMaster(w, r)
	return w
}

func assertScriptRan(t *testing.T, marker string, want bool) {
	t.Helper()
	_, err := os.Stat(marker)
	if ran := err == nil; ran != want {
		t.Fatalf("script executed = %v, want %v", ran, want)
	}
}

func TestScriptExecRejectsUnauthenticatedPost(t *testing.T) {
	marker := setupMarkerScript(t, []string{"*"})
	w := postScript("marker", "", "")
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
	assertScriptRan(t, marker, false)
}

func TestScriptExecRejectsWrongPassword(t *testing.T) {
	marker := setupMarkerScript(t, []string{"*"})
	w := postScript("marker", "alice", "wrong")
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
	assertScriptRan(t, marker, false)
}

func TestScriptExecRejectsUserNotAllowedForScript(t *testing.T) {
	marker := setupMarkerScript(t, []string{"alice"})
	w := postScript("marker", "bob", "bob-test-pw")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
	assertScriptRan(t, marker, false)
}

func TestScriptExecDeniesEveryoneWhenNoUsersAllowed(t *testing.T) {
	marker := setupMarkerScript(t, nil)
	w := postScript("marker", "alice", "alice-test-pw")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
	assertScriptRan(t, marker, false)
}

func TestScriptExecGetFormRequiresAuthorization(t *testing.T) {
	setupMarkerScript(t, []string{"alice"})
	r := httptest.NewRequest("GET", "/script/marker", nil)
	r.SetBasicAuth("bob", "bob-test-pw")
	w := httptest.NewRecorder()
	ScriptMaster(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestScriptExecRefusesToRunAsRoot(t *testing.T) {
	marker := setupMarkerScript(t, []string{"alice"})
	currentEUID = func() int { return 0 }
	w := postScript("marker", "alice", "alice-test-pw")
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	assertScriptRan(t, marker, false)
}

func TestScriptExecUnknownScriptIsNotFound(t *testing.T) {
	setupMarkerScript(t, []string{"*"})
	w := postScript("missing", "alice", "alice-test-pw")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestScriptExecRunsForAllowedUser(t *testing.T) {
	marker := setupMarkerScript(t, []string{"alice"})
	postScript("marker", "alice", "alice-test-pw")
	assertScriptRan(t, marker, true)
}

func postWithHeaders(headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/script/marker", strings.NewReader("outputFileName=out"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	r.SetBasicAuth("alice", "alice-test-pw")
	w := httptest.NewRecorder()
	ScriptMaster(w, r)
	return w
}

func TestScriptExecRejectsCrossOriginPost(t *testing.T) {
	marker := setupMarkerScript(t, []string{"alice"})
	for _, headers := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site", "Origin": "https://attacker.example"},
		{"Sec-Fetch-Site": "same-site", "Origin": "http://example.com"},
		{"Origin": "https://attacker.example"},
		{"Origin": "null"},
	} {
		if w := postWithHeaders(headers); w.Code != http.StatusForbidden {
			t.Errorf("headers %v: status = %d, want %d", headers, w.Code, http.StatusForbidden)
		}
	}
	assertScriptRan(t, marker, false)
}

func TestScriptExecAllowsSameOriginPostBehindProxy(t *testing.T) {
	marker := setupMarkerScript(t, []string{"alice"})
	postWithHeaders(map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://portal.public.example"})
	assertScriptRan(t, marker, true)
}

func TestScriptExecAllowsSameOriginPostWithoutFetchMetadata(t *testing.T) {
	marker := setupMarkerScript(t, []string{"alice"})
	postWithHeaders(map[string]string{"Origin": "http://example.com"})
	assertScriptRan(t, marker, true)
}

func TestStatusSocketRejectsCrossSiteUpgrade(t *testing.T) {
	r := httptest.NewRequest("GET", "/status/some-run", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if sameOriginRequest(r) {
		t.Error("cross-site status socket request treated as same-origin")
	}
}

func TestScriptSearchOnlyListsScriptsTheUserMayRun(t *testing.T) {
	setupMarkerScript(t, nil)
	configuredScripts = []script{
		{Name: "alice-only", AllowedUsers: []string{"alice"}},
		{Name: "everyone", AllowedUsers: []string{"*"}},
	}
	r := httptest.NewRequest("GET", "/search/?searchTerm=", nil)
	r.SetBasicAuth("bob", "bob-test-pw")
	w := httptest.NewRecorder()
	ScriptSearch(w, r)
	body := w.Body.String()
	if strings.Contains(body, "alice-only") || !strings.Contains(body, "everyone") {
		t.Errorf("search for bob returned %s, want only the script everyone may run", body)
	}
	if strings.Contains(body, `"*"`) {
		t.Errorf("search response exposes allowedUsers: %s", body)
	}
}

func TestRejectedStatusSocketIsNotRegistered(t *testing.T) {
	r := httptest.NewRequest("GET", "/status/rejected-run", nil)
	r.Header.Set("Connection", "upgrade")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Sec-Websocket-Version", "13")
	r.Header.Set("Sec-Websocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	HandleSocketRequest(httptest.NewRecorder(), r)
	if _, ok := sockets["rejected-run"]; ok {
		t.Fatal("rejected status socket was registered for the run")
	}
}
