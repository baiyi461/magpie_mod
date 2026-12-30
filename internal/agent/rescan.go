package agent

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/proc"
	"github.com/yetone/magpie/internal/settings"
)

// Rescan forgets what was found of the agents on this machine a while ago,
// so the next read of them looks again at once: the reader asked for it with
// the Agents page's refresh (#844), having just installed an agent, or
// removed one, or changed its settings outside magpie. What is read from an
// agent's files every time needs nothing forgotten; these are the answers
// kept for a while because asking was slow (the apps folder, wsl.exe, Alma's
// server), and where each command was found on PATH (proc.LookPath).
func Rescan() {
	proc.Forget()
	forgetLooks() // a profile made since shows by its name

	// where updates come from is asked again, too: a version published
	// after magpie started showed no update until the memo ran out (#4980)
	latests.expireAll()
	wslProbes.expireAll()

	cursorLocalSeen.Lock()
	cursorLocalSeen.at = time.Time{}
	cursorLocalSeen.Unlock()

	wsl.Lock()
	wsl.at, wsl.runAt = time.Time{}, time.Time{}
	// a running distro is asked again, and one that failed is retried now
	// rather than in ten minutes
	wsl.probed, wsl.failed = map[string]bool{}, map[string]time.Time{}
	wsl.Unlock()

	almaRead.Lock()
	almaRead.at, almaRead.body = nil, nil
	almaRead.gen++
	almaRead.Unlock()
}

type manualScan struct {
	IDs      map[string]bool `json:"ids"`
	Installs InstallSet      `json:"installs"`
}

var manualScanMu sync.Mutex

func displayScanPath() string { return filepath.Join(settings.Dir(), "agent-scan.json") }

// ScanForDisplay records what one explicit scan found, so reopening magpie
// can show the same inventory without looking for new clients.
func ScanForDisplay() error {
	manualScanMu.Lock()
	defer manualScanMu.Unlock()
	path := displayScanPath()
	Rescan()
	all := All()
	scan := manualScan{IDs: make(map[string]bool), Installs: installsIn(all)}
	for i, answer := range detectedAnswers(all) {
		if answer.ok {
			scan.IDs[all[i].ID] = true
		}
	}
	b, err := json.Marshal(scan)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return edit.WriteAtomic(path, b)
}

func displayScan() manualScan {
	scan, _ := filememo.Read("agent-scan", displayScanPath(), func(b []byte) (manualScan, error) {
		var scan manualScan
		err := json.Unmarshal(b, &scan)
		return scan, err
	})
	return scan
}

// DisplayAgents describes local clients and WSL clients from the cached
// inventory. WSL's on-disk cache also holds clients wired before manual scans.
func DisplayAgents() []*Agent {
	home, cfg := homes()
	own := displayBuiltins(home, cfg)
	return append(own, pluggedAgents(home, own, nil)...)
}

func displayBuiltins(home, cfg string) []*Agent {
	all := onMachine(home, cfg)
	if !wslLooks() {
		return all
	}
	distros := wslKnown()
	if len(distros) == 0 {
		cached, _ := filememo.Read("agent-wsl-display", wslStatePath(), func(b []byte) (map[string]distro, error) {
			var ds map[string]distro
			err := json.Unmarshal(b, &ds)
			return ds, err
		})
		for _, name := range slices.Sorted(maps.Keys(cached)) {
			if d := cached[name]; d.Name != "" && d.Home != "" {
				distros = append(distros, d)
			}
		}
	}
	return append(all, wslAgentsOf(distros)...)
}

// DisplayDetected lists explicitly scanned or previously connected agents.
func DisplayDetected(all []*Agent) []*Agent {
	scan := displayScan()
	var out []*Agent
	for _, a := range all {
		if !a.Nested && (scan.IDs[a.ID] || a.setUp()) {
			out = append(out, a)
		}
	}
	return out
}

// DisplayPresent reports whether a scan found a specific agent or magpie
// already manages its connection.
func DisplayPresent(a *Agent) bool { return displayScan().IDs[a.ID] || a.setUp() }

func DisplayInstalls() InstallSet { return displayScan().Installs }
