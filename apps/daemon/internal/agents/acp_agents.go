package agents

// The agents below all speak the Agent Client Protocol and are driven by the
// one ACP adapter. Each entry holds only what differs: the program, what
// switches the protocol on, and how its owner signs in.
//
// NOTE: every one of them is written from its own documentation and the
// protocol's public registry, and tested only against a stand-in process.
// None has been run against a real install yet, which is why each is shown as
// experimental. The adapter does not depend on an agent behaving as
// documented to stay safe: it refuses whatever it is asked and cannot show,
// will not start an agent that reports a mode in which it acts without
// asking, and stops one seen acting without asking.
//
// Never add a flag here that lets an agent act without asking (--yolo,
// --auto-approve, --allow-all-tools, --always-approve and the like).
func acpAgents() []*ACP {
	return []*ACP{
		{
			Name: "gemini", Label: "Gemini CLI", Binary: "gemini",
			Args:    []string{"--acp"},
			SignIn:  "Run `gemini` there and sign in",
			AskMode: "default",
		},
		{
			Name: "cursor", Label: "Cursor CLI", Binary: "cursor-agent",
			Args:   []string{"acp"},
			SignIn: "Run `cursor-agent login` there",
			Auth:   "cursor_login",
		},
		{
			Name: "copilot", Label: "GitHub Copilot CLI", Binary: "copilot",
			Args:   []string{"--acp", "--stdio"},
			SignIn: "Run `copilot login` there",
		},
		{
			Name: "opencode", Label: "OpenCode", Binary: "opencode",
			Args:   []string{"acp"},
			SignIn: "Run `opencode auth login` there",
		},
		{
			Name: "goose", Label: "Goose", Binary: "goose",
			Args:   []string{"acp"},
			SignIn: "Run `goose configure` there",
			// Goose acts without asking unless told otherwise.
			Env:     []string{"GOOSE_MODE=approve"},
			AskMode: "approve",
		},
		{
			Name: "qwen", Label: "Qwen Code", Binary: "qwen",
			Args:    []string{"--acp"},
			SignIn:  "Run `qwen` there and sign in with /auth",
			AskMode: "default",
		},
		{
			Name: "auggie", Label: "Auggie", Binary: "auggie",
			Args:   []string{"--acp"},
			SignIn: "Run `auggie auth login` there",
			Env:    []string{"AUGMENT_DISABLE_AUTO_UPDATE=1"},
		},
		{
			Name: "vibe", Label: "Mistral Vibe", Binary: "vibe-acp",
			SignIn: "Run `vibe` there and finish its setup",
		},
		{
			Name: "junie", Label: "Junie", Binary: "junie",
			Args:   []string{"--acp=true"},
			SignIn: "Run `junie` there and sign in",
		},
		{
			Name: "droid", Label: "Droid", Binary: "droid",
			Args:   []string{"exec", "--output-format", "acp"},
			SignIn: "Run `droid` there and sign in",
		},
		{
			Name: "cline", Label: "Cline", Binary: "cline",
			Args:   []string{"--acp"},
			SignIn: "Run `cline auth` there",
		},
	}
}
