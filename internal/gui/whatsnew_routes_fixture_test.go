package gui

import (
	"encoding/json"
	"net/http"

	"github.com/yetone/magpie/internal/update"
)

// Legacy upstream routes exercised by isolated tests, never mounted by Handler.
func whatsNewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/whatsnew", func(rw http.ResponseWriter, r *http.Request) {
		all, lang := r.URL.Query().Get("all") != "", pageLang(r)
		if c := backCount(r); all && c > 0 {
			writeJSON(rw, news.before(r.Context(), c, lang))
			return
		}
		if all && update.Released(Version) {
			if ahead, total := waiting(r.Context(), updates.jsonIn(askedLang(r)), lang); len(ahead) > 0 {
				j := whatsNewJSON{Current: Version, Releases: ahead, URL: update.ReleasePage(Version)}
				if total > len(ahead) {
					j.Total = total
				}
				writeJSON(rw, j)
				return
			}
		}
		writeJSON(rw, news.get(r.Context(), all, lang))
	})
	mux.HandleFunc("POST /api/whatsnew/seen", func(rw http.ResponseWriter, r *http.Request) {
		news.seen()
		rw.WriteHeader(http.StatusNoContent)
	})
	// today: the dialog's "Don't show again today", ticked or unticked
	mux.HandleFunc("POST /api/whatsnew/today", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(rw, err.Error(), http.StatusBadRequest)
			return
		}
		if err := setQuietToday(in.On); err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
}
