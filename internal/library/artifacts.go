package library

// withdrawArtifacts retires only the built-in server. The ordinary Library
// sync removes its managed entries and rules from agent configuration.
func (l *Library) withdrawArtifacts() bool {
	const name = "magpie-artifacts"
	s := l.server(name)
	if s == nil || !ownServer(s) || len(s.Args) != 2 || s.Args[1] != "artifacts" {
		return false
	}
	return removeServer(l, name) == nil
}
