package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

// UsersEnvVar holds the portal's credentials as comma separated user:password pairs
const UsersEnvVar = "SCRIPTPORTAL_USERS"

var users map[string]string

// Configure replaces the accepted credentials with the user:password pairs in spec. It fails if spec defines no user.
func Configure(spec string) error {
	parsed := map[string]string{}
	for _, entry := range strings.Split(spec, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, ":", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return errors.New("malformed " + UsersEnvVar + " entry, expected user:password")
		}
		parsed[parts[0]] = parts[1]
	}
	if len(parsed) == 0 {
		return errors.New(UsersEnvVar + " must define at least one user:password pair")
	}
	users = parsed
	return nil
}

// Authenticate checks the request's HTTP basic auth credentials and returns the authenticated user name
func Authenticate(r *http.Request) (string, bool) {
	name, password, ok := r.BasicAuth()
	if !ok {
		return "", false
	}
	expected, exists := users[name]
	expectedHash := sha256.Sum256([]byte(expected))
	givenHash := sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(expectedHash[:], givenHash[:]) != 1 || !exists {
		return "", false
	}
	return name, true
}

// Require wraps a handler so it only runs for requests carrying valid credentials
func Require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := Authenticate(r); !ok {
			w.Header().Set("WWW-Authenticate", `Basic realm="ScriptPortal"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}
