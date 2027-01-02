package ui

import (
	"log"
	"net/http"
	"path"
	"strings"
)

// framePolicy is for the page of a plugin. It runs as if it came from nowhere, and can load and reach nothing but itself.
const framePolicy = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; " +
	"img-src data: blob:; font-src data:; form-action 'none'; base-uri 'none'"

// hostPolicy is for the page around it. Without it the frame could go to another address, and take along what it knows.
// The app's address is the first one on a Mac and the second one on Windows.
const hostPolicy = "frame-src wails://localhost/plugin/ http://wails.localhost/plugin/"

// guard keeps the page of a plugin away from the app, should its policy fail. Our own calls have a header, which an image
// or a form can't add. A script in the frame can, on a Mac, but then the request says that it comes from nowhere. Wails
// doesn't check who calls its runtime, and no page of ours does, so that is closed. A frame that asks for runtime.js and
// goes away would even end the app.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := path.Clean("/" + r.URL.Path)
		frame := r.Header.Get("Origin") == "null"
		call := strings.HasPrefix(at, "/ui/") && r.Header.Get("X-Chyron") == ""
		wails := strings.HasPrefix(at, "/wails/") && at != "/wails/runtime.js" && at != "/wails/custom.js"
		if frame || call || wails {
			log.Println("refused a call to", at)
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
