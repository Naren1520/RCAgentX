package agents

// NewKiro drives the Kiro command-line tool through `kiro-cli acp`.
//
// NOTE: written from the Kiro and Agent Client Protocol documentation and
// tested only against a stand-in process, not yet run against a real Kiro
// install. In particular the names Kiro gives a file-write capability, the
// fields of a tool's input that hold its paths, and the error it reports when
// not signed in are read from the documentation or guessed, and are handled
// so that a wrong guess refuses rather than allows.
func NewKiro() *ACP {
	return &ACP{
		Name:  "kiro",
		Label: "Kiro",
		// `kiro` on PATH is the Kiro editor; only `kiro-cli` is the agent.
		Binary: "kiro-cli",
		// No --trust-tools, --agent or --model: they switch Kiro to an older engine.
		Args:   []string{"acp"},
		SignIn: "Run `kiro-cli login` there",
	}
}
