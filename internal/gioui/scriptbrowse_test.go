//go:build cgo && !ci

package gioui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const browseScript = "--[[irkki\nname = \"demo\"\nversion = \"1.0\"\ndescription = \"demo\"\n]]\nirkki.command(\"/demo\", {}, function() end)\n"

// The Browse tab lists the published scripts from a local stand-in for the
// repository, and Install goes through the review dialog and puts the script
// in the Local list, still off.
func TestScriptBrowseReviewsAndInstalls(t *testing.T) {
	sum := sha256.Sum256([]byte(browseScript))
	mux := http.NewServeMux()
	mux.HandleFunc("/index.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":1,"scripts":[{"name":"demo","version":"1.0","description":"demo","permissions":[],"hosts":[],"path":"scripts/demo.lua","sha256":%q}]}`, hex.EncodeToString(sum[:]))
	})
	mux.HandleFunc("/scripts/demo.lua", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, browseScript) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a, _, _ := scriptApp(t, nil)
	waitFor(t, a, "scripts idle", func() bool { return !a.scripts.busy })
	a.mgr.Lock()
	a.scripts.mgr.CatalogBase = srv.URL
	a.openScripts("Browse")
	if !a.scripts.mgr.OnlineStale() {
		t.Fatal("online list should start stale")
	}
	a.scriptCommand("/script available")
	a.mgr.Unlock()
	waitFor(t, a, "catalog", func() bool {
		return !a.scripts.busy && len(a.visibleRows()) == 1
	})
	a.mgr.Lock()
	r := a.visibleRows()[0]
	if r.Name != "demo" || !r.Remote {
		t.Fatalf("row %+v", r)
	}
	a.scripts.cursor = "demo"
	a.reviewInstall("demo", false)
	a.mgr.Unlock()
	waitFor(t, a, "review dialog", func() bool { return a.dlg != nil && a.dlg.title == "Review installation" })
	a.mgr.Lock()
	action(t, a.dlg, "Confirm").run()
	a.mgr.Unlock()
	waitFor(t, a, "installed", func() bool {
		if a.scripts.busy {
			return false
		}
		for _, r := range a.scripts.rows {
			if r.Name == "demo" && !r.Remote && !r.Loaded {
				return true
			}
		}
		return false
	})
}
