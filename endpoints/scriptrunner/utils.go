package scriptrunner

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/homedepot/ScriptPortal/endpoints/auth"
)

var configuredScripts []script

func Init(path string) (err error) {
	jsonFile, err := os.Open(path)
	if err != nil {
		return (err)
	}
	defer jsonFile.Close()
	bytes, err := ioutil.ReadAll(jsonFile)
	if err != nil {
		return (err)
	}
	json.Unmarshal(bytes, &configuredScripts)
	return
}

func selectScript(targetName string, list []script) (ret script) {
	for _, ret := range list {
		if ret.Name == targetName {
			return ret
		}
	}
	return
}

func (target script) allows(user string) bool {
	for _, allowed := range target.AllowedUsers {
		if allowed == "*" || allowed == user {
			return true
		}
	}
	return false
}

// sameOriginRequest reports whether a browser sent r from one of the portal's own pages.
// Sec-Fetch-Site compares scheme, host and port as the browser sees them, so it also works behind
// host-rewriting proxies; Origin is the fallback for browsers that don't send it. Non-browser
// clients send neither and are allowed.
func sameOriginRequest(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	originURL, err := url.Parse(origin)
	return err == nil && originURL.Host == r.Host
}

// scriptsAllowedFor lists the configured scripts the request's authenticated user may run
func scriptsAllowedFor(r *http.Request) (allowed []script) {
	user, ok := auth.Authenticate(r)
	if !ok {
		return nil
	}
	for _, target := range configuredScripts {
		if target.allows(user) {
			allowed = append(allowed, target)
		}
	}
	return allowed
}

func genUUID() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		log.Fatal(err)
	}
	uuid := fmt.Sprintf("%x-%x-%x-%x-%x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	return uuid
}

//this is deceptively named. It actually does quite a bit more than just retrieving the file name.
func getFileNameFromUpload(file multipart.File, header *multipart.FileHeader, err error) (name string) {
	defer file.Close()
	fileNameParts := strings.Split(header.Filename, ".")

	name = "/tmp/scriptportal" + genUUID() + "." + fileNameParts[len(fileNameParts)-1]

	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE, 0666)
	if err != nil {
		fmt.Println(err)
	}
	defer f.Close()
	io.Copy(f, file)
	return
}
