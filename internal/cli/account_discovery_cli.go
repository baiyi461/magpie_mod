package cli

import (
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	fmt "github.com/yetone/magpie/internal/termsafe/termfmt"
)

func accountsDiscoverCmd(args []string) error {
	const usage = "usage: magpie accounts discover"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(usage)
		return nil
	}
	if len(args) != 0 {
		return fmt.Errorf("%s", usage)
	}
	found, err := provider.DiscoverAccounts()
	if err != nil {
		return err
	}
	fmt.Printf("Subscription sign-ins found: %d\n", found)
	return nil
}

// accountsDiscoveryCmd is `magpie accounts discovery [on|off]` (#1535):
// whether magpie reads the agents' own sign-ins (their credential files,
// the Keychain) and serves them as subscriptions; Settings → Privacy & Security's
// Subscription accounts. With no argument it says which is in effect.
func accountsDiscoveryCmd(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "on" && args[0] != "off" {
		return fmt.Errorf("usage: magpie accounts discovery [on|off]")
	}
	if len(args) == 1 {
		s := settings.Load()
		s.NoAccountDiscovery = args[0] == "off"
		if err := settings.Save(s); err != nil {
			return err
		}
		provider.ForgetAccounts()
	}
	switch {
	case !settings.AccountDiscoveryOff():
		fmt.Println("subscription accounts are on: run magpie accounts discover to scan for sign-ins")
	case settings.Shared().NoAccountDiscovery:
		fmt.Println("account discovery is off: magpie reads none of your agents' sign-ins and serves no subscription; API-key providers work as before")
	default:
		fmt.Println("account discovery is off for this run: MAGPIE_NO_ACCOUNTS is set (saved: on)")
	}
	return nil
}
