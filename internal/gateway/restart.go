package gateway

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync/atomic"

	"github.com/yetone/magpie/internal/provider"
)

// RestartPath lets a local program ask a compatible gateway to restart
// into a version already installed on disk. It does not fetch an update.
const RestartPath = "/v1/magpie/restart"

// RestartReply is what RestartPath answers.
type RestartReply struct {
	// restarting: at once; waiting: once what a restart would cut short
	// (Busy) is done; current: this magpie wasn't the one updated (another
	// copy, or nothing put in); unsupported: this magpie (magpie serve)
	// doesn't restart itself, and is restarted the way it was started
	State string `json:"state"`
	// Version is this magpie's, the one restarting
	Version string `json:"version"`
	// Handover: the new version takes the gateway over while this one
	// finishes its requests (Busy is then the Claude subscription's turns)
	Handover bool  `json:"handover,omitempty"`
	Busy     *Busy `json:"busy,omitempty"`
	// Using: waiting, the user is using one of its windows, which a
	// restart nobody clicked waits out too (T3tzuu on X: with nothing in
	// flight, the wait was told as one for requests)
	Using bool `json:"using,omitempty"`
	// Forced: asked with force, restarting at once whatever is in flight
	Forced bool `json:"forced,omitempty"`
	// Drain is the seconds a waiting restart waits at most; past it the
	// restart goes ahead and cuts what is still in flight (ljlwlcz on X: a
	// Windows magpie with long streams waited on "N requests" for good).
	// 0 from a magpie that waits without a bound.
	Drain int `json:"drain,omitempty"`
}

var restarter atomic.Pointer[func(version string) RestartReply]

// SetRestarter has RestartPath call f with the installed version the
// caller supplies. Without one the answer is
// "unsupported".
func SetRestarter(f func(version string) RestartReply) {
	if f == nil {
		restarter.Store(nil)
		return
	}
	restarter.Store(&f)
}

var forceRestarter atomic.Pointer[func(version string) RestartReply]

// SetForceRestarter handles a caller that asks to restart without waiting: f
// restarts at once, whatever is in flight. Without one a forced ask gets
// the ordinary answer, with Forced unset.
func SetForceRestarter(f func(version string) RestartReply) {
	if f == nil {
		forceRestarter.Store(nil)
		return
	}
	forceRestarter.Store(&f)
}

// restartRefused says why r may not restart this magpie, "" when it may:
// as heapRefused, only a program on this computer calling localhost or a
// loopback address, never another machine, a page, or another Host.
func restartRefused(r *http.Request) string {
	switch {
	case !local(r):
		return "only a program on this computer can ask the gateway to restart over loopback"
	case fromBrowser(r):
		return "a web page cannot ask the gateway to restart"
	case !loopbackHost(r.Host):
		return "the gateway restarts only on a call to localhost or a loopback address, not " + r.Host
	}
	return ""
}

func (s *Server) restartToUpdate(w http.ResponseWriter, r *http.Request) {
	if why := restartRefused(r); why != "" {
		log.Printf("refused %s %s from %s: %s", r.Method, r.URL.Path, PeerText(r), why)
		writeError(w, provider.Chat, http.StatusForbidden, why)
		return
	}
	var in struct {
		Version string `json:"version"`
		Force   bool   `json:"force"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	reply := RestartReply{State: "unsupported", Version: Version}
	f := restarter.Load()
	if in.Force {
		if ff := forceRestarter.Load(); ff != nil {
			f = ff
		}
	}
	if f != nil {
		reply = (*f)(in.Version)
		reply.Version = Version
	}
	log.Printf("restart to update to %q asked from %s: %s", in.Version, PeerText(r), reply.State)
	writeJSON(w, http.StatusOK, reply)
}
