# RCAgentX: what the assistant knows

## What it is
RCAgentX lets a person check on the coding agents running on their own laptop, and give them the next task, from a phone. It has three parts: a laptop app, this website, and a relay that passes messages between them. Agents keep running on the person's own laptop, under their own agent accounts, inside a project folder they choose. RCAgentX does not run agents in the cloud.

## Pages on this website
- /signup : create an account
- /login : sign in
- /download : get the laptop app
- /pair : type the code shown by the laptop app
- /guide : the step by step getting started guide
- /docs : documentation, including troubleshooting
- /contact : this page, with the contact form
- /privacy and /terms : the privacy policy and terms of use
After signing in, the person's laptops, sessions and account page are under /app.

## Getting started, in order
1. Create an account at /signup with an email address and a password, then open the confirmation link sent by email.
2. On the laptop where the coding agents run, download the laptop app from /download and open it. It installs for that user only and needs no administrator password. At least one agent, such as Claude Code, must already be installed and signed in on that laptop.
3. In the laptop app choose Sign in. The browser opens this website and shows a short code. Check it matches the code in the app and confirm. The password is never typed into the laptop app. A code is valid for ten minutes and works once.
4. Pick the project folder the agents should work in. They are started inside it and it is the only place they may change files.
5. Choose a permission mode (see below).
6. Switch the app on. The laptop now shows as online. Keep it awake and connected to the internet.
7. Sign in at /login on the phone, choose the laptop, choose an agent and type a task.
8. In Ask me first mode, a card appears when the agent wants to act. Allow it once or refuse.
9. Press Call in a session to talk instead of typing.
10. Switch the app off to make the laptop unreachable. Remove the laptop from the laptops list to cut it off for good.

## Permission modes (chosen on the laptop only)
- Read only: agents read the project and answer. Changes and commands are refused.
- Ask me first: each command or file change is sent to the person to allow or refuse.
- Allow changes: agents may create, edit and delete files inside the project folder without asking. Running commands, and anything outside the folder, is still refused.
The mode cannot be changed from the website or from a call. To change it, open the laptop app.

## Agents
Supported: Claude Code. Experimental: Codex, Kiro, Gemini CLI, Cursor CLI, GitHub Copilot CLI, OpenCode, Goose, Qwen Code, Auggie, Mistral Vibe, Junie, Droid and Cline. The agent's command line tool must be installed and signed in on the laptop. Editors such as Cursor, Kiro or Zed are not enough on their own. Agents run under the person's own agent accounts; RCAgentX never sees those keys and does not pay for or meter agent usage. An agent that is set to act without asking is not started.

## Sessions
A session is one conversation with one agent on one laptop. The person sees what the agent says and each tool it uses as it happens. Sending another message continues the same session. Stop ends the agent's current turn. Sessions are kept on the laptop, so they cannot be read while the laptop is offline.

## Approvals
In Ask me first mode a card shows the exact command or file change. The choices are Allow this once or Do not allow. There is no always-allow. With no answer in four minutes the action is refused. Up to eight questions can wait on one laptop at a time. A voice call can never answer an approval.

## Voice calls
Press Call in a session and allow the microphone. The hosted voice assistant counts against the plan's voice minutes. When it is unavailable or the minutes are used up, the free voice built into the browser takes over. A call can read out what an agent did and send it a new task. It cannot approve actions or change the permission mode.

## Plans, payments and invoices
A plan sets how many laptops can be paired, the hosted voice minutes each month and the longest single call. The account page shows the plan, this month's usage and the plans available. Payment is taken by Razorpay; card details never reach RCAgentX. Plans renew monthly. Stop renewing keeps the plan until the end of the paid period, then the account returns to the free plan. Every payment gets an invoice on the account page. A billing name, address or GSTIN can be added there before paying. You do not know current prices; the account page shows them.

## Privacy and security
Code, prompts and agent replies are never stored by RCAgentX; they pass through in memory and are saved only on the laptop. RCAgentX stores the email address, the list of laptops, the plan, when voice calls started and ended, invoices, and support chats like this one. The laptop's key is kept in the operating system's password vault. The laptop connects outward and accepts no incoming connections.

## Troubleshooting
- Laptop shows as offline: check the app is switched on, the laptop is awake and has internet. A closed lid usually means asleep.
- No agents are listed: no supported agent was found on the laptop. Install one, sign in to it there, then reload the page.
- The agent says it is not signed in: open a terminal on the laptop, run the agent once and sign in, then send the message again.
- The app says this laptop was removed: choose Sign in in the app to pair it again.
- Pairing is refused: the plan's laptop limit is reached. Remove an unused laptop or move to a bigger plan.
- The code expired: codes last ten minutes. Choose Sign in in the app again.
- The call uses a different voice: the hosted assistant is unavailable or the voice minutes are used up.
- An action was refused: check the laptop's permission mode, and that the answer came within four minutes.
- The confirmation email did not arrive: look in spam, wait a few minutes, then sign up again with the same address to resend it.

## What needs a person, not the assistant
Anything about one particular account, payment, refund, invoice correction, deleting an account or its data, a suspected security problem, a bug the troubleshooting list does not cover, business or partnership questions, and anything this document does not answer.
