package gui

import (
	"encoding/json"
	"net/http"

	"github.com/yetone/magpie/internal/provider"
)

// Bringing over the providers another app (CC Switch, Alma) has set up:
// the page lists them, keys masked, and posts back the ones the user
// picked; the keys are read again here, never sent to the page.

func importAppsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/importapps", func(rw http.ResponseWriter, r *http.Request) {
		type source struct {
			provider.AppSource
			Items []provider.AppImport `json:"items"`
		}
		sources := []source{}
		for _, s := range provider.ImportSources() {
			out := source{AppSource: s, Items: []provider.AppImport{}}
			for _, it := range s.Items {
				p := &it.Provider
				p.Key, p.Keys = provider.Mask(p.Key), nil
				out.Items = append(out.Items, it)
			}
			sources = append(sources, out)
		}
		writeJSON(rw, sources)
	})
	mux.HandleFunc("POST /api/importapps", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Picks []provider.AppPick }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		had := provider.KeysHeld()
		added, err := provider.ImportFromApps(in.Picks)
		// a key imported beside others is given the models its own list
		// has, as one added by hand is (PrefillNewKeys); those an import
		// that stopped part way added too
		provider.PrefillNewKeys(r.Context(), had)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, struct {
			Added []string `json:"added"`
			State any      `json:"state"`
		}{added, providersState()})
	})
}
