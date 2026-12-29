/**
 * The documentation, as data: one entry per topic, each a list of short
 * points. Docs.tsx lays it out; the id is the anchor other pages link to.
 */
export type Topic = { id: string; title: string; summary: string; points: { term: string; text: string }[] };

export const topics: Topic[] = [
  {
    id: "how-it-works",
    title: "How it works",
    summary: "Three parts: the laptop app, this website, and a relay between them.",
    points: [
      { term: "The laptop app", text: "Runs on the machine your agents run on. It starts them, keeps their conversations, and connects outward to RCAgentX." },
      { term: "The website", text: "Where you sign in, see your laptops, read sessions, send tasks and answer questions. It works in any phone or desktop browser." },
      { term: "The relay", text: "Passes messages between your browser and your own laptops. It checks who you are on every message and stores nothing." },
    ],
  },
  {
    id: "laptops",
    title: "Laptops and pairing",
    summary: "A laptop joins your account once, with a short code.",
    points: [
      { term: "Pairing", text: "Choose Sign in in the laptop app. Your browser opens with a code; confirm it matches the one in the app. A code is valid for ten minutes and works once." },
      { term: "Online and offline", text: "A laptop is online while the app is switched on and the laptop is awake and connected. Otherwise it shows as offline and cannot be reached." },
      { term: "Renaming", text: "Give each laptop a name you will recognise on your phone, such as Work laptop." },
      { term: "Removing", text: "Remove a laptop from your list and it loses access at once. Signing out in the app does the same from the laptop's side." },
      { term: "How many", text: "The number of laptops you can pair depends on your plan." },
    ],
  },
  {
    id: "modes",
    title: "Permission modes",
    summary: "How much an agent may do. Chosen on the laptop, never remotely.",
    points: [
      { term: "Read only", text: "Agents read the project and answer. Requests to change a file or run a command are refused." },
      { term: "Ask me first", text: "Each command or file change is sent to you to allow or refuse. This is the mode for work you want to supervise from a distance." },
      { term: "Allow changes", text: "Agents may create, edit and delete files inside the project folder without asking. Running commands and touching anything outside the folder are still refused." },
      { term: "Changing it", text: "Open the laptop app and pick another mode. There is deliberately no way to do this from the website or a call." },
    ],
  },
  {
    id: "agents",
    title: "Agents",
    summary: "RCAgentX drives the command-line agents already on your laptop.",
    points: [
      { term: "Supported", text: "Claude Code." },
      { term: "Experimental", text: "Codex, Kiro, Gemini CLI, Cursor CLI, GitHub Copilot CLI, OpenCode, Goose, Qwen Code, Auggie, Mistral Vibe, Junie, Droid and Cline. They may misbehave; tell us when they do." },
      { term: "What you need", text: "The agent's command-line tool, installed and signed in on the laptop. Editors such as Cursor, Kiro or Zed are not enough on their own; it is their command-line tools that are used." },
      { term: "Your accounts", text: "Agents run under the accounts you signed in with on the laptop. RCAgentX never sees those keys and does not pay for or meter your agent usage." },
      { term: "Safety net", text: "An agent that reports it is set to act without asking is not started, and one seen acting without asking is stopped." },
    ],
  },
  {
    id: "sessions",
    title: "Sessions",
    summary: "One conversation with one agent on one laptop.",
    points: [
      { term: "Starting one", text: "Choose a laptop and an agent and send a message. The agent starts in the laptop's project folder." },
      { term: "Following along", text: "You see what the agent says and each tool it uses as it happens. Long output is shortened on screen." },
      { term: "Continuing", text: "Send another message in the same session and the agent carries on with what it already knows." },
      { term: "Stopping", text: "Stop ends the agent's current turn straight away, along with anything it started." },
      { term: "Where it is kept", text: "On the laptop. If the laptop is offline you cannot read its sessions, and nobody else can either." },
    ],
  },
  {
    id: "approvals",
    title: "Approvals",
    summary: "Saying yes or no from your phone, in Ask me first mode.",
    points: [
      { term: "What you see", text: "A card with the agent's name and the exact command or file change it wants to make." },
      { term: "Your choices", text: "Allow this once, or Do not allow. There is no always-allow: each action is asked separately." },
      { term: "Time limit", text: "The agent waits four minutes. With no answer, the action is refused and the agent is told so." },
      { term: "Limits", text: "Up to eight questions can wait on one laptop at a time. A request too large or unclear to show you in full is refused without asking." },
      { term: "Voice calls", text: "A voice call can never answer an approval. It always takes a tap from a signed-in person." },
    ],
  },
  {
    id: "voice",
    title: "Voice calls",
    summary: "Talk to a laptop instead of typing.",
    points: [
      { term: "Starting a call", text: "Press Call in a session and allow the microphone. Ask what happened, or say what to do next." },
      { term: "Two kinds", text: "The hosted voice assistant counts against your plan's voice minutes. When it is unavailable or your minutes are used up, the free voice built into your browser takes over." },
      { term: "Limits", text: "Your plan sets the voice minutes per month and the longest single call. You are warned before a call reaches its limit." },
      { term: "What a call can do", text: "Read out what an agent did and send it a new task. It cannot approve actions or change the permission mode." },
    ],
  },
  {
    id: "plans",
    title: "Plans, payments and invoices",
    summary: "What a plan gives you and how paying works.",
    points: [
      { term: "What a plan sets", text: "How many laptops you can pair, your hosted voice minutes each month, and the longest single call." },
      { term: "Seeing yours", text: "Open your account page. It shows your plan, this month's usage and the plans you can move to." },
      { term: "Paying", text: "Payment is taken by Razorpay. Your card details go to Razorpay and never reach RCAgentX. Plans renew monthly." },
      { term: "Stopping", text: "Choose Stop renewing. You keep the plan until the end of the period you paid for, then return to the free plan." },
      { term: "Invoices", text: "Every payment gets an invoice, listed on your account page, which you can open and print. Add a billing name, address or GSTIN there before paying if you need them on it." },
    ],
  },
  {
    id: "security",
    title: "Privacy and security",
    summary: "What we hold, what we never see.",
    points: [
      { term: "Never stored by us", text: "Your code, your prompts, and what your agents reply. They pass through in memory and are saved only on your laptop." },
      { term: "Stored by us", text: "Your email, your list of laptops, your plan, when voice calls started and ended, your invoices, and any chat you have with the assistant on the Contact page." },
      { term: "The laptop's key", text: "Kept in your operating system's password vault. We keep only a scrambled form of it, so it cannot be read from our database." },
      { term: "No open ports", text: "The laptop connects outward and accepts no incoming connections, so there is nothing on it for the internet to knock on." },
      { term: "Your password", text: "Typed only on this website, never into the laptop app." },
    ],
  },
  {
    id: "troubleshooting",
    title: "Troubleshooting",
    summary: "The problems people meet most, and what fixes them.",
    points: [
      { term: "My laptop shows as offline", text: "Check the app is switched on, the laptop is awake and it has internet. A closed lid usually means asleep." },
      { term: "No agents are listed", text: "No supported agent was found on the laptop. Install one, sign in to it there, then reload the page." },
      { term: "The agent says it is not signed in", text: "Open a terminal on the laptop, run the agent once and sign in. Then send your message again." },
      { term: "The app says this laptop was removed", text: "It was removed from your account. Choose Sign in in the app to pair it again." },
      { term: "Pairing is refused", text: "Your plan's laptop limit is reached. Remove a laptop you no longer use, or move to a bigger plan." },
      { term: "My code expired", text: "Codes last ten minutes. Choose Sign in in the app again for a new one." },
      { term: "The call uses a different voice", text: "The hosted assistant is unavailable or your voice minutes are used up, so your browser's own voice is doing the talking." },
      { term: "An action was refused that I wanted", text: "Check the laptop's permission mode, and that you answered within four minutes." },
      { term: "The confirmation email did not arrive", text: "Look in spam, wait a few minutes, then sign up again with the same address to resend it." },
    ],
  },
];
