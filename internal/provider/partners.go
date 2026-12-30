package provider

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/lazyre"
)

// KindPartner identifies providers created from an old partner preset.
const KindPartner Kind = "partner"

// Partner decodes the fields of the old cache needed by saved providers.
type Partner struct {
	PresetDef
	Notes  map[string]string `json:"notes,omitempty"`
	Plugin string            `json:"plugin,omitempty"`
}

var (
	partnerID    = lazyre.New(`^[a-z0-9][a-z0-9-]{1,40}$`)
	partnerMu    sync.Mutex
	partnerState map[string]PresetDef
	partnerGen   atomic.Uint64
)

func partnerCacheFile() string { return filepath.Join(appdir.Cache(), "partners.json") }

// loadPartners reads legacy presets from this computer only. partnerMu is held.
func loadPartners() {
	if partnerState != nil {
		return
	}
	partnerState = map[string]PresetDef{}
	if os.Getenv("MAGPIE_PARTNERS") == "off" {
		return
	}
	b, err := os.ReadFile(partnerCacheFile())
	if err != nil {
		return
	}
	var cache struct {
		Partners []Partner          `json:"partners"`
		Seen     map[string]Partner `json:"seen"`
	}
	if json.Unmarshal(b, &cache) != nil {
		return
	}
	for _, p := range cache.Partners {
		keepPartner(p)
	}
	for id, p := range cache.Seen {
		if id == p.ID {
			keepPartner(p)
		}
	}
	partnerGen.Add(1)
}

func keepPartner(p Partner) {
	if p.Plugin != "" || checkPartner(p) != nil {
		return
	}
	p.Kind = KindPartner
	p.Decide, p.NoKey, p.Hosts = "", false, false
	p.Endpoint, p.EndpointHint, p.EndpointNeeded = "", "", ""
	for i := range p.Regions {
		p.Regions[i].Decide = ""
	}
	p.SplitAccounts = slices.ContainsFunc(p.Regions, func(r Region) bool { return placeOf(r) == "china" }) &&
		slices.ContainsFunc(p.Regions, func(r Region) bool { return placeOf(r) == "global" })
	if p.Chat == "" && p.Responses == "" && p.Anthropic == "" {
		// the first region is the default, as a built-in preset's is,
		// unless it is China's or Global's and the user is in the
		// other (homeRegion): its key page, site and catalog with it
		r := p.Regions[homeRegion(p.Regions, inMainlandChina())]
		p.Chat, p.Responses, p.Anthropic = r.Chat, r.Responses, r.Anthropic
		p.KeysURL, p.Website, p.Catalog = cmp.Or(r.KeysURL, p.KeysURL), cmp.Or(r.Website, p.Website), cmp.Or(r.Catalog, p.Catalog)
		if r.Website != "" {
			p.SiteHost = r.SiteHost
		}
	}
	p.Note = p.Notes["en"]
	if !strings.HasPrefix(p.Icon, "file:") || IconFile(strings.TrimPrefix(p.Icon, "file:")) == "" {
		p.Icon = "generic"
	}
	partnerState[p.ID] = p.PresetDef
}

func partnerPreset(id string) *PresetDef {
	partnerMu.Lock()
	defer partnerMu.Unlock()
	loadPartners()
	if p, ok := partnerState[id]; ok {
		return &p
	}
	return nil
}

// PartnerGen identifies the generation of cached legacy presets.
func PartnerGen() uint64 { return partnerGen.Load() }

// PartnerPresets returns cached legacy presets for identifying saved providers.
func PartnerPresets() []PresetDef {
	partnerMu.Lock()
	defer partnerMu.Unlock()
	loadPartners()
	out := make([]PresetDef, 0, len(partnerState))
	for _, p := range partnerState {
		out = append(out, p)
	}
	return out
}

// PartnersForTest temporarily supplies presets with test-only endpoints.
func PartnersForTest(ps []Partner) (restore func()) {
	partnerMu.Lock()
	was := partnerState
	partnerState = make(map[string]PresetDef, len(ps))
	for _, p := range ps {
		p.Kind = KindPartner
		partnerState[p.ID] = p.PresetDef
	}
	partnerGen.Add(1)
	partnerMu.Unlock()
	return func() {
		partnerMu.Lock()
		defer partnerMu.Unlock()
		partnerState = was
		partnerGen.Add(1)
	}
}

// homeRegion is the region a new provider of a partner starts at: the
// first, unless the first is China's or Global's and the other is listed
// too, when it is the one where the user is (inChina, from this
// computer's time zone). Unknown (0) keeps the first. Kimi Code lists
// China first, and a user abroad started at a plan that isn't theirs.
// Only a region named for China or Global counts: "Pay as you go ·
// China" is another plan, and "Auto" or "Direct" no place.
func homeRegion(rs []Region, inChina int) int {
	if len(rs) < 2 || inChina == 0 {
		return 0
	}
	first := placeOf(rs[0])
	if first == "" {
		return 0
	}
	want := "global"
	if inChina > 0 {
		want = "china"
	}
	if first == want {
		return 0
	}
	if i := slices.IndexFunc(rs, func(r Region) bool { return placeOf(r) == want }); i > 0 {
		return i
	}
	return 0
}

// placeOf says whether a region is China's ("china"), Global's ("global")
// or neither (""), by its id or its name.
func placeOf(r Region) string {
	id, name := strings.ToLower(r.ID), strings.ToLower(strings.TrimSpace(r.Name))
	switch {
	case id == "cn" || id == "china" || name == "china" || name == "china mainland" || name == "mainland china":
		return "china"
	case id == "global" || id == "intl" || name == "global" || name == "international":
		return "global"
	}
	return ""
}

// inMainlandChina says whether this computer's time zone is mainland
// China's: 1 it is, -1 it isn't, 0 unknown (no zone could be read). A
// var, so a test sets where it is.
var inMainlandChina = func() int { return chinaZone(cmp.Or(LocalZone(), systemZoneName())) }

// chinaZone reads a time zone's name: an IANA name, or Windows' own,
// whose China Standard Time is Beijing's (Hong Kong's too, which Windows
// doesn't tell apart). Hong Kong, Macau and Taipei have zones of their
// own, so they are abroad.
func chinaZone(name string) int {
	switch name {
	case "":
		return 0
	case "Asia/Shanghai", "Asia/Urumqi", "Asia/Chongqing", "Asia/Chungking", "Asia/Harbin", "Asia/Kashgar", "PRC", "China Standard Time":
		return 1
	}
	return -1
}

func checkPartner(p Partner) error {
	if !partnerID.MatchString(p.ID) {
		return errors.New("bad id")
	}
	if builtinPreset(p.ID) != nil {
		return errors.New("a built-in preset's id")
	}
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("no name")
	}
	if p.Chat == "" && p.Responses == "" && p.Anthropic == "" && len(p.Regions) == 0 {
		return errors.New("no endpoint")
	}
	urls := []string{p.Chat, p.Responses, p.Anthropic, p.Website, p.KeysURL}
	for _, r := range p.Regions {
		if r.Chat == "" && r.Responses == "" && r.Anthropic == "" {
			return errors.New("a region with no endpoint")
		}
		urls = append(urls, r.Chat, r.Responses, r.Anthropic, r.KeysURL, r.Website)
	}
	for _, u := range urls {
		if u != "" && !httpsURL(u) {
			return fmt.Errorf("not https: %s", u)
		}
	}
	return nil
}

func httpsURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}
