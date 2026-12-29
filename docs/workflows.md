# Workflows

How the main things happen, step by step.

## Contents

1. [Sign-up and sign-in](#1-sign-up-and-sign-in)
2. [Pairing a laptop](#2-pairing-a-laptop)
3. [Sending a prompt](#3-sending-a-prompt)
4. [Approving an agent's action from the phone](#4-approving-an-agents-action-from-the-phone)
5. [Voice call](#5-voice-call)
6. [Paying for a plan](#6-paying-for-a-plan)
7. [Renewal, failed payment and stopping](#7-renewal-failed-payment-and-stopping)
8. [Issuing an invoice](#8-issuing-an-invoice)
9. [Removing a laptop](#9-removing-a-laptop)
10. [Plan limits](#10-plan-limits)
11. [Change and release](#11-change-and-release)

## 1. Sign-up and sign-in

```mermaid
sequenceDiagram
    actor P as Person
    participant W as Website
    participant S as Supabase Auth
    participant A as API

    P->>W: enter email and password
    W->>S: sign up
    S-->>P: confirmation email
    P->>W: open the link in the email
    W->>S: confirm
    S-->>W: session with a short-lived token
    W->>A: GET /v1/devices with the token
    A->>A: verify the token
    A-->>W: the account's laptops
```

The website keeps the session; the token is refreshed by Supabase's client. The API and the relay verify every token themselves and trust nothing else from the browser.

## 2. Pairing a laptop

Based on the OAuth 2.0 device authorization grant. The laptop never sees the person's password.

```mermaid
sequenceDiagram
    actor P as Person
    participant L as Laptop app
    participant A as API
    participant W as Website
    participant D as Database

    P->>L: switch on
    L->>A: POST /v1/pairing/start
    A->>D: store code and hash of poll secret, 10 minute life
    A-->>L: code and poll secret
    L-->>P: opens the website with the code
    P->>W: signs in, confirms the code
    W->>A: POST /v1/pairing/claim
    A->>A: check the plan allows another laptop
    A->>D: create device, mark request claimed
    loop every few seconds
        L->>A: POST /v1/pairing/poll
    end
    A-->>L: device token, once
    A->>D: mark request consumed
    L->>L: store the token in the OS password vault
    L->>A: connect to the relay with the token
```

If the plan's laptop limit is reached, the claim is refused with a message saying so and nothing is created.

## 3. Sending a prompt

```mermaid
sequenceDiagram
    actor P as Person
    participant B as Browser
    participant R as Relay
    participant L as Laptop app
    participant G as Agent program

    P->>B: type a prompt, press Send
    B->>R: session.prompt
    R->>R: is this laptop in the same account, is the type allowed
    R->>L: session.prompt
    L->>L: save to the session file
    L->>G: start the agent with the prompt on standard input
    loop while the agent works
        G-->>L: output line
        L-->>R: session.event
        R-->>B: session.event
        B-->>P: transcript updates
    end
    G-->>L: finished
    L-->>R: session.updated
    R-->>B: session.updated
```

The prompt is passed to the agent on standard input, never as a command-line argument, so its text cannot be read as a flag or by a shell. The history is written to the laptop's disk only.

## 4. Approving an agent's action from the phone

Used when the laptop is set to "Ask me first".

```mermaid
sequenceDiagram
    actor P as Person
    participant B as Browser
    participant R as Relay
    participant L as Laptop app
    participant G as Agent program

    G->>L: may I run this command or change this file
    L->>L: record the question, start a 4 minute clock
    L-->>R: permission.request with the full details
    R-->>B: permission.request
    B-->>P: card with Allow and Do not allow
    alt person answers
        P->>B: Allow or Do not allow
        B->>R: permission.decision
        R->>R: refuse if this is a voice connection
        R->>L: permission.decision
        L->>G: allow, or deny with a reason
    else no answer in time
        L->>G: deny
    end
    L-->>R: permission.resolved
    R-->>B: permission.resolved
```

```mermaid
flowchart TD
    q["Agent asks to act"] --> m{"Laptop's permission mode"}
    m -->|"Read only"| no["Refused"]
    m -->|"Allow changes"| e{"A file change in the work folder"}
    e -->|"yes"| yes["Allowed"]
    e -->|"no"| no
    m -->|"Ask me first"| show{"Can the full action be shown"}
    show -->|"no"| no
    show -->|"yes"| wait["Shown on the phone"]
    wait -->|"Allow"| yes
    wait -->|"Do not allow"| no
    wait -->|"4 minutes pass"| no
    wait -->|"agent stopped"| no
```

| Agent | How it asks |
|---|---|
| Claude Code | A local permission tool the laptop app hosts on 127.0.0.1 for that run only |
| Codex | Approval requests on its app-server connection |
| Kiro, Gemini CLI, Cursor CLI, GitHub Copilot CLI, OpenCode, Goose, Qwen Code, Auggie, Mistral Vibe, Junie, Droid, Cline | Permission requests on the Agent Client Protocol connection each one offers |

Whatever is unclear, malformed or unanswered is refused. An agent that reports it is set to act without asking is not started, and one seen running a command or changing a file without asking first is stopped. "Always allow" is never chosen on the person's behalf: each action is asked separately.

## 5. Voice call

```mermaid
sequenceDiagram
    actor P as Person
    participant B as Browser
    participant A as API
    participant K as LiveKit
    participant V as Voice worker
    participant R as Relay
    participant L as Laptop app

    P->>B: press Call
    B->>A: POST /v1/voice/session
    A->>A: voice switched on, minutes left, one call at a time
    A-->>B: room token and the most seconds this call may last
    B->>K: join the room
    K->>V: dispatch a worker with a grant for this laptop only
    V->>R: connect with the grant
    loop conversation
        P->>K: speech
        K->>V: audio
        V->>V: speech to text, decide, text to speech
        V->>R: session.prompt, when the person asks for work
        R->>L: session.prompt
        L-->>V: results, through the relay
        V->>K: spoken reply
    end
    alt person hangs up
        B->>A: POST /v1/voice/session/end
    else limit reached
        V->>K: spoken warning, then close the room
    else tab closed
        K->>A: webhook, room finished
    end
    A->>A: close the call record, minutes counted
```

```mermaid
flowchart TD
    c["Person presses Call"] --> on{"Hosted voice switched on"}
    on -->|"no"| free["Free voice mode in the browser"]
    on -->|"yes"| left{"Minutes left this month"}
    left -->|"no"| free
    left -->|"yes"| hosted["Hosted call, capped at the plan's call length and the minutes left"]
```

## 6. Paying for a plan

```mermaid
sequenceDiagram
    actor P as Person
    participant B as Browser
    participant A as API
    participant Z as Razorpay
    participant D as Database

    P->>B: press Get Pro
    B->>A: POST /v1/billing/checkout
    A->>D: read the plan and its price
    A->>Z: create plan, only if the price changed
    A->>Z: create subscription with the account id as a note
    A-->>B: key id and subscription id
    B->>Z: open the payment window
    P->>Z: pay, card details stay with Razorpay
    Z-->>B: payment id and signature
    B->>A: POST /v1/billing/confirm
    A->>A: check the signature
    A->>Z: read the subscription
    A->>A: does its note name this account
    A->>D: store the subscription, write history
    A->>D: issue the invoice
    A-->>B: active
    Z->>A: webhook, subscription.charged
    A->>A: check signature, skip if this event was seen
    A->>Z: read the subscription again
    A->>D: same result, nothing changes twice
```

The browser is never trusted for the outcome. The API confirms the signature, then reads the truth from Razorpay. The webhook reaches the same state independently, so closing the tab at the wrong moment loses nothing.

## 7. Renewal, failed payment and stopping

```mermaid
flowchart TD
    ev["Razorpay event arrives"] --> sig{"Signature valid"}
    sig -->|"no"| r401["Refuse"]
    sig -->|"yes"| seen{"Event id seen before"}
    seen -->|"yes"| ok["Answer OK, do nothing"]
    seen -->|"no"| fetch["Read the subscription from Razorpay"]
    fetch --> st{"Its status now"}
    st -->|"active"| act["Active until the new period end"]
    st -->|"pending"| pend["Keep the period already paid for"]
    st -->|"halted, cancelled, completed, expired, paused"| over{"Paid time left"}
    over -->|"yes"| keep["Active until that date, will not renew"]
    over -->|"no"| cancel["Canceled, default plan applies"]
    st -->|"created, authenticated"| ignore["Ignore, not paid yet"]
    act --> pay{"Event names a payment"}
    keep --> pay
    pend --> pay
    pay -->|"yes, captured"| inv["Issue the invoice"]
    pay -->|"no"| rec["Record the event id"]
    inv --> rec
```

Events can arrive late or out of order, so what an event says is not used; only the subscription's current state at Razorpay is. If anything fails, the API answers with an error and Razorpay sends the event again.

Stopping:

```mermaid
sequenceDiagram
    actor P as Person
    participant B as Browser
    participant A as API
    participant Z as Razorpay

    P->>B: Stop renewing, confirm
    B->>A: POST /v1/billing/cancel
    A->>Z: cancel at the end of the cycle
    A->>A: mark cancel_at_period_end
    A-->>B: plan ends on the paid-up date
    Note over A,Z: at the end of the period
    Z->>A: webhook, subscription.cancelled
    A->>A: account returns to the default plan
```

When staff replace or remove a paid subscription in the admin app, the admin app adds the subscription to `payment_cancellations`, and the API cancels it at Razorpay within a minute. The admin app holds no Razorpay keys.

## 8. Issuing an invoice

```mermaid
flowchart TD
    p["A captured payment"] --> lock["Lock on this payment id"]
    lock --> ex{"Invoice already exists"}
    ex -->|"yes"| done["Nothing to do"]
    ex -->|"no"| sel["Read seller settings and buyer details"]
    sel --> reg{"Seller has a GSTIN and a rate above zero"}
    reg -->|"no"| rcpt["Receipt, no tax lines"]
    reg -->|"yes"| state{"Buyer's state"}
    state -->|"same as seller, or not given"| cs["CGST and SGST, half each"]
    state -->|"another state"| ig["IGST"]
    rcpt --> num["Take the next number in this financial year"]
    cs --> num
    ig --> num
    num --> ins["Insert the invoice with copies of seller and buyer"]
```

Plan prices include tax, so the tax is worked out from the total: for 499.00 at 18 percent, the price before tax is 422.88 and the tax 76.12. Numbers run without gaps within a financial year (April to March, Indian time). An invoice is never edited afterwards.

## 9. Removing a laptop

```mermaid
sequenceDiagram
    actor P as Person
    participant B as Browser
    participant A as API
    participant D as Database
    participant R as Relay
    participant L as Laptop app

    P->>B: Remove this laptop
    B->>A: DELETE /v1/devices/id
    A->>D: set revoked_at
    A-->>B: done
    L->>R: next connection attempt
    R->>D: token belongs to a revoked laptop
    R-->>L: refused
    L->>L: forget the token, show signed out
```

Switching the laptop app off does the same from the other side: it tells the API to revoke its own token.

## 10. Plan limits

```mermaid
flowchart LR
    a["Action"] --> k{"Which limit"}
    k -->|"pair a laptop"| d{"Laptops below the plan's number"}
    d -->|"no"| e1["409 device_limit"]
    d -->|"yes"| ok1["Paired"]
    k -->|"start a call"| v{"Voice on, minutes left"}
    v -->|"switched off"| e2["503 voice_unavailable"]
    v -->|"no minutes"| e3["402 voice_limit"]
    v -->|"yes"| ok2["Call starts, length capped"]
```

The plan that applies is the account's active subscription, or the default plan if there is none. Limits are read from the database, so a change in the admin app takes effect within 30 seconds.

## 11. Change and release

```mermaid
flowchart LR
    dev["Change on a branch"] --> pr["Pull request"]
    pr --> ci["CI: formatting, vet, tests, website build, voice tests, images build"]
    ci -->|"passes"| merge["Merge to main"]
    merge --> img["Deploy workflow: build and push images"]
    img --> srv["Server pulls images and restarts"]
    merge --> mig["Supabase workflow: apply new migrations"]
    tag["Version tag"] --> rel["Release workflow: build laptop app installers"]
```

Details of each workflow and the server setup are in [deploy/README.md](../deploy/README.md).
