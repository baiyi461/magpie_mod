package provider

// Manual account discovery: automatic reads of an agent's sign-in only
// keep saved accounts up to date when the identity magpie saved is still
// the one the agent is signed in to. An agent with no saved identity is
// not read at all, and a different identity is left alone until the user
// asks for DiscoverAccounts (magpie accounts discover, the GUI's Discover
// button). AccountDiscoveryOff remains the master stop above all of this.

// savedIdentity says a saved login names an identity magpie may look for.
func savedIdentity(l savedLogin) bool {
	return l.User != "" || len(l.Profile) > 0
}

// hasSavedIdentityIn says ls holds a saved login for agent that automatic
// discovery may match.
func hasSavedIdentityIn(ls []savedLogin, agent string) bool {
	return slicesContainsSavedIdentity(ls, agent, nil)
}

func slicesContainsSavedIdentity(ls []savedLogin, agent string, match func(savedLogin) bool) bool {
	for _, l := range ls {
		if l.Agent != agent || l.Hidden != "" || !savedIdentity(l) {
			continue
		}
		if match == nil || match(l) {
			return true
		}
	}
	return false
}

// hasSavedIdentity is hasSavedIdentityIn over the current saved logins.
func hasSavedIdentity(agent string) bool {
	return hasSavedIdentityIn(sharedLogins(), agent)
}

// matchesSavedIdentityIn says l is one of the identities saved for its
// agent, so automatic discovery may adopt or serve it.
func matchesSavedIdentityIn(ls []savedLogin, l savedLogin) bool {
	for _, s := range ls {
		if s.Agent != l.Agent || s.Hidden != "" || !savedIdentity(s) {
			continue
		}
		if sameLogin(s, l) {
			return true
		}
	}
	return false
}

// matchesSavedIdentity is matchesSavedIdentityIn over the current logins.
func matchesSavedIdentity(agent string, l savedLogin) bool {
	return matchesSavedIdentityIn(sharedLogins(), l)
}

// matchesSavedRefreshIn says a saved login for agent holds the same
// refresh token as auth. Native ownership of a rotating token is decided
// by the raw live login, not by the filtered one: a changed identity that
// shares the refresh token is still the native client's token to renew.
func matchesSavedRefreshIn(ls []savedLogin, agent string, auth []byte) bool {
	for _, s := range ls {
		if s.Agent == agent && sameRefresh(s.Auth, auth) {
			return true
		}
	}
	return false
}

// clearClaudeHeld takes the held mark off every saved Claude login after
// the live sign-in changed to an identity magpie did not save, so a saved
// account can stand in for it instead of being hidden as held.
func clearClaudeHeld(ls []savedLogin) bool {
	changed := false
	for i := range ls {
		if ls[i].Agent == "claude" && (ls[i].Held || ls[i].HeldAs != "") {
			ls[i].Held, ls[i].HeldAs = false, ""
			changed = true
		}
	}
	return changed
}

// codexHomeLoginsSaved reads only the Codex home folders magpie already
// has a saved login for, and returns a login only when it is still a saved
// identity. Automatic discovery never adopts a folder's new account.
func codexHomeLoginsSaved(ls []savedLogin, live savedLogin, haveLive bool) []savedLogin {
	aside, err := readCodexAside()
	if err != nil {
		return nil
	}
	var out []savedLogin
	seen := map[string]bool{}
	for _, s := range ls {
		if s.Agent != "codex" || s.Home == "" || s.Hidden != "" || !savedIdentity(s) || seen[s.Home] {
			continue
		}
		seen[s.Home] = true
		l, ok := codexLoginIn(s.Home)
		if !ok || haveLive && sameLogin(live, l) {
			continue
		}
		l.Home = s.Home
		if codexSetAside(l, aside) || !matchesSavedIdentityIn(ls, l) {
			continue
		}
		if slicesContainsCodexLogin(out, l) {
			continue
		}
		out = append(out, l)
	}
	return out
}

func slicesContainsCodexLogin(ls []savedLogin, l savedLogin) bool {
	for _, s := range ls {
		if sameLogin(s, l) {
			return true
		}
	}
	return false
}

// DiscoverAccounts looks at the agents' own sign-ins now, adopting any
// identity magpie has not saved yet and updating the accounts it finds.
// It is the explicit action behind `magpie accounts discover` and the GUI's
// Discover button. It returns how many external sign-ins it found. With
// account discovery off it reads nothing and returns errAccountDiscoveryOff.
func DiscoverAccounts() (int, error) {
	if settingsAccountDiscoveryOff() {
		return 0, errAccountDiscoveryOff
	}
	found := rememberLoginsExplicit()
	if !PluginServes("copilot") {
		cfg := copilotConfigDir()
		if _, ok := copilotLogin(cfg); ok {
			ownUser := copilotOwnUser(cfg)
			_ = sideLogins("copilot", ownUser, func(l savedLogin) bool {
				_, ok := copilotSaved(l)
				return ok
			})
			found++
		}
	}
	if !PluginServes("gemini") {
		if _, ok := geminiOwnLogin(); ok {
			_ = googleSavedLoginsExplicit("gemini")
			found++
		}
	}
	ForgetAccounts()
	return found, nil
}

func settingsAccountDiscoveryOff() bool { return discoveryOff() }
