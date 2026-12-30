package gui

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/update"
)

// Legacy upstream routes exercised by isolated tests, never mounted by Handler.
func updateRoutes(mux *http.ServeMux, w Windows) {
	// a page's word of the user's input, which a restart by itself waits
	// for to end (inUseAt); open: a dialog is open
	mux.HandleFunc("POST /api/update/using", func(rw http.ResponseWriter, r *http.Request) {
		var b struct {
			Open bool `json:"open"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&b)
		noteUse(b.Open, time.Now())
		rw.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/update", func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fresh") == "1" { // the Version row
			updates.refreshLatest(settings.Load())
		}
		writeJSON(rw, updates.jsonIn(askedLang(r)))
	})
	// notes: what changed in every release after this one up to the update,
	// newest first, shown before it is put in (Hu9956, #844); with the site's
	// list out of reach, the update's own notes
	// The update waiting is the one found when the feed was last asked, up
	// to Settings' interval ago (six hours), and releases come many a day:
	// the dialog stopped at v0.1.1020 with v0.1.1024 out (#910, Moody-Sin).
	// So a feed not asked for a while is asked again first; a newer release
	// is the one the dialog names (latest) and starts downloading, and the
	// restart waits for it, as one after a recheck does.
	mux.HandleFunc("GET /api/update/notes", func(rw http.ResponseWriter, r *http.Request) {
		updates.inLang(askedLang(r))
		updates.freshen()
		j := updates.jsonIn(askedLang(r))
		out := struct {
			Latest   string        `json:"latest,omitempty"`
			Releases []update.Note `json:"releases"`
			// Total: how many releases there are since this one when
			// more than Releases holds (MostNotes keeps the newest)
			Total int    `json:"total,omitempty"`
			Error string `json:"error,omitempty"`
		}{Latest: j.Latest, Releases: []update.Note{}}
		if j.Latest != "" {
			notes, total, err := fetchNotes(r.Context(), Version, j.Latest, pageLang(r))
			if len(notes) == 0 && strings.TrimSpace(j.Notes) != "" {
				notes = []update.Note{{Version: j.Latest, Notes: j.Notes, URL: j.URL}}
			}
			if total > len(notes) {
				out.Total = total
			}
			if len(notes) > 0 {
				out.Releases = notes
			} else if err != nil {
				out.Error = err.Error()
			}
		}
		writeJSON(rw, out)
	})
	mux.HandleFunc("POST /api/update/check", func(rw http.ResponseWriter, r *http.Request) {
		lang := askedLang(r)
		updates.inLang(lang) // the check's notes are in the page's language
		updates.check()
		writeJSON(rw, updates.jsonIn(lang))
	})
	// install restarts into the staged version; after a failed download it
	// downloads it again, and the page restarts once it's in. Only an app
	// that can't replace itself is sent to the release page.
	// The window's page names the tab it is on, to come back to it.
	mux.HandleFunc("POST /api/update/install", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			View string `json:"view"`
			// When: "now" restarts whatever is in flight, "cancel" stops
			// a restart waiting; else a busy gateway is waited for (#577)
			When string `json:"when"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.When == "cancel" {
			updates.callOff()
			writeJSON(rw, updates.json())
			return
		}
		u := updates
		u.mu.Lock()
		u.installRequests++
		u.mu.Unlock()
		defer func() {
			u.mu.Lock()
			u.installRequests--
			u.mu.Unlock()
		}()
		restart := func() bool {
			if restartFrom(w, in.View) {
				go leave(w.Quit)
				return true
			}
			return false
		}
		if updates.json().State == "ready" {
			if in.When != "now" && !updates.idle() {
				updates.waitIdle(restart, true)
				writeJSON(rw, updates.json())
				return
			}
			updates.cancelWait()
			updates.recheck(true)
			if st := updates.json().State; updates.asking() || st == "downloading" {
				// the feed hasn't answered yet, or named a newer version,
				// downloading now: the restart is still the click's, made
				// here once it is in, into the newest. The page used to
				// be told only "checking", and Settings' row read again,
				// found the download waiting and offered Restart to update
				// as before: the click did nothing (canlee886 on X, a slow
				// feed); a second one restarted.
				updates.waitIdle(restart, true)
				updates.mu.Lock()
				updates.waitNow = in.When == "now"
				updates.mu.Unlock()
				writeJSON(rw, updates.json())
				return
			}
		}
		switch j := updates.json(); {
		case j.State == "ready":
			if restartFrom(w, in.View) {
				rw.WriteHeader(http.StatusNoContent)
				go leave(w.Quit)
				return
			}
		case j.State == "error" && j.Retry, j.State == "found":
			// a click: the download is asked for, whatever Settings'
			// NoAutoDownload says (#2296)
			updates.download()
		case j.State == "available" && j.Hook != nil:
			// in a container, the update webhook pulls the newest's image
			// (Sunwuyuan on Discord); a check over a minute old is made
			// again first, as for the release page below
			if updates.askedOver(time.Minute) {
				updates.recheck(true)
				if j = updates.json(); j.Hook == nil {
					break
				}
			}
			update.FireHook(update.UpdateHook(), j.Latest, Version, true)
		case j.State == "available" && j.Stuck == "package":
			// the package manager updates it: the release page's download
			// isn't for this install
		case j.State == "available" && j.URL != "":
			// the newest's page, not the one the last check found: a check
			// over a minute old is made again first (coeo91 on Discord)
			if updates.askedOver(time.Minute) {
				updates.recheck(true)
				if j = updates.json(); j.URL == "" {
					break
				}
			}
			_ = w.OpenURL(j.URL) // nothing waits on the page: the card still shows the update
		}
		writeJSON(rw, updates.json())
	})
}
