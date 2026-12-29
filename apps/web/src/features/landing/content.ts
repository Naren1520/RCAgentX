export const steps = [
  {
    title: "Install the app on your laptop",
    body: "One small app. It connects outward, so it works on any Wi-Fi with no ports to open.",
    command: "RCAgentX-Setup.exe",
  },
  {
    title: "Sign in and confirm the code",
    body: "The app opens this site in your browser. Confirm the code matches and the laptop is linked to your account.",
    command: "K7QM 2XPD",
  },
  {
    title: "Switch it on and go",
    body: "Pick a project folder and flip the switch. Your agents are now reachable from your phone.",
    command: "On: reachable from your account",
  },
];

export const agents = {
  ready: ["Claude Code"],
  experimental: [
    "Codex",
    "Kiro",
    "Gemini CLI",
    "Cursor CLI",
    "GitHub Copilot CLI",
    "OpenCode",
    "Goose",
    "Qwen Code",
    "Auggie",
    "Mistral Vibe",
    "Junie",
    "Droid",
    "Cline",
  ],
};

export const modes = [
  {
    name: "Read only",
    body: "Agents can read the project and answer questions. Nothing on the laptop is changed.",
    note: "The starting point",
  },
  {
    name: "Ask me first",
    body: "Before an agent runs a command or changes a file, it asks you on your phone and waits. No answer means no.",
    note: "Each action, one at a time",
  },
  {
    name: "Allow changes",
    body: "Agents can create and edit files in the project folder without asking. Anything else is still refused.",
    note: "For work you trust",
  },
];

export const questions = [
  {
    q: "Does my laptop have to stay on?",
    a: "Yes. It needs to be on, awake and connected to the internet, with the app switched on. Closing the lid usually puts a laptop to sleep, so leave it open or change that setting first.",
  },
  {
    q: "Do I need a VPN, or to open ports on my router?",
    a: "No. The laptop app connects outward to RCAgentX, the same way a browser does, so it works on home Wi-Fi, office networks and phone hotspots.",
  },
  {
    q: "Is my code uploaded to your servers?",
    a: "No. Messages between your phone and your laptop pass through our servers and are not stored there. Conversations are saved on the laptop only.",
  },
  {
    q: "If someone gets into my account, can they change my code?",
    a: "Only as far as you allowed on the laptop itself. How much agents may do is chosen in the laptop app and cannot be raised from a phone or a browser. You can also remove a laptop from your account at any time, and it loses access at once.",
  },
  {
    q: "Which coding agents does it work with?",
    a: "Claude Code is fully supported. Codex, Kiro, Gemini CLI, Cursor CLI, GitHub Copilot CLI, OpenCode, Goose, Qwen Code, Auggie, Mistral Vibe, Junie, Droid and Cline are experimental. The agent has to be installed and signed in on the laptop.",
  },
  {
    q: "Which computers can run the laptop app?",
    a: "Windows, macOS and Linux. You use it from any phone or computer with a web browser; there is nothing to install on the phone.",
  },
  {
    q: "What does it cost?",
    a: "There is a free plan to start with. Paid plans add more laptops and more voice calling; the current prices are on your account page after you sign in.",
  },
];
