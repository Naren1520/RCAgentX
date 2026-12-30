# Network

Which addresses and ports exist, what speaks to what, and what is reachable from the internet.

## Contents

1. [Local development](#1-local-development)
2. [Production](#2-production)
3. [Ports](#3-ports)
4. [Protocols](#4-protocols)
5. [The relay connection](#5-the-relay-connection)
6. [Voice call media](#6-voice-call-media)
7. [Outbound calls to other services](#7-outbound-calls-to-other-services)
8. [Trust zones and firewall rules](#8-trust-zones-and-firewall-rules)
9. [Limits and timeouts](#9-limits-and-timeouts)

## 1. Local development

Everything listens on the developer's own machine.

```mermaid
flowchart LR
    subgraph host["Your machine"]
        br["Browser"]
        web["web :3000"]
        api["api :8080"]
        relay["relay :8081"]
        app["Laptop app"]
        vw["voice worker"]
        subgraph docker["Docker"]
            sb["Supabase gateway :54321"]
            pg[("Postgres :54322")]
            mail["Test inbox :54324"]
            lk["LiveKit :7880, :7881, :7882/udp"]
        end
        adminweb["admin web :3100"]
        adminapi["admin api :8090"]
    end

    br --> web
    br --> api
    br -->|"ws"| relay
    br --> sb
    br -->|"ws"| lk
    app -->|"ws"| relay
    app --> api
    api --> pg
    relay --> pg
    vw -->|"ws"| lk
    vw -->|"ws"| relay
    adminweb --> adminapi --> pg
    sb --> pg
    sb --> mail
```

## 2. Production

One server, or several behind a load balancer. Only Caddy is public.

```mermaid
flowchart TB
    internet(("Internet"))

    subgraph server["Server, Docker network 'internal'"]
        caddy["Caddy<br/>:80, :443 TCP and UDP"]
        web["web :3000"]
        api["api :8080"]
        relay["relay :8081"]
        voice["voice, profile 'voice'"]
        redis[("redis, profile 'scale'")]
        prom["prometheus, profile 'monitoring'<br/>127.0.0.1:9090 only"]
    end

    subgraph managed["Managed services"]
        supa["Supabase: Auth and Postgres"]
        lk["LiveKit Cloud"]
    end

    internet -->|"app.example.com"| caddy
    internet -->|"api.example.com"| caddy
    internet -->|"relay.example.com"| caddy
    caddy --> web
    caddy --> api
    caddy -->|"long-lived WebSockets"| relay
    api --> supa
    relay --> supa
    relay <--> redis
    voice --> lk
    voice --> relay
    prom -.->|"scrape"| api
    prom -.->|"scrape"| relay
```

| Public name | Goes to | Notes |
|---|---|---|
| `app.<domain>` | web :3000 | The website |
| `api.<domain>` | api :8080 | REST, plus the Razorpay and LiveKit webhooks |
| `relay.<domain>` | relay :8081 | WebSockets; Caddy keeps streams open for 5 minutes across its own reloads |

TLS certificates are obtained and renewed by Caddy. HTTP/3 is offered on UDP 443.

## 3. Ports

| Port | Service | Local | Production | Public |
|---|---|---|---|---|
| 80, 443 TCP, 443 UDP | Caddy | no | yes | yes |
| 3000 | web | yes | inside Docker | no |
| 8080 | api | yes | inside Docker | no |
| 8081 | relay | yes | inside Docker | no |
| 6379 | Redis | no | inside Docker, optional | no |
| 9090 | Prometheus | no | 127.0.0.1 only, optional | no |
| 54321 | Supabase gateway | yes | managed | n/a |
| 54322 | Postgres | yes | managed | n/a |
| 54324 | Test inbox | yes | no | n/a |
| 7880 | LiveKit signalling | yes | managed | n/a |
| 7881 TCP, 7882 UDP | LiveKit media | yes | managed | n/a |
| 3100, 8090 | Admin web and API | yes | separate deployment | separate |

The laptop app listens on no network port that other machines can reach. In "Ask me first" mode it opens one endpoint on `127.0.0.1` with a random port and a one-run key, for the agent on the same machine to ask permission through.

## 4. Protocols

| From | To | Protocol | Authentication |
|---|---|---|---|
| Browser | web | HTTPS | none for pages |
| Browser | Supabase Auth | HTTPS | email and password, then tokens |
| Browser | api | HTTPS, JSON | `Authorization: Bearer` with the sign-in token |
| Browser | relay | WebSocket, JSON | first message carries the sign-in token |
| Laptop app | api | HTTPS, JSON | pairing code and poll secret, then device token |
| Laptop app | relay | WebSocket, JSON | first message carries the device token |
| Voice worker | relay | WebSocket, JSON | signed grant limited to one account and one laptop |
| Browser, voice worker | LiveKit | WebSocket and WebRTC | short-lived room token from the api |
| Razorpay | api | HTTPS POST | HMAC-SHA256 signature of the body |
| LiveKit | api | HTTPS POST | signed token with a body hash |
| api | Razorpay | HTTPS | key id and key secret |
| Agent on the laptop | Laptop app | HTTP on 127.0.0.1 | one-run bearer key |

## 5. The relay connection

Both ends connect outward to the relay. Messages are small JSON envelopes with a `type`; the relay forwards only types that are allowed in that direction.

```mermaid
sequenceDiagram
    participant L as Laptop app
    participant R as Relay
    participant B as Browser

    L->>R: connect /ws/device
    L->>R: auth with device token
    R-->>L: auth.ok
    L->>R: hello with laptop details

    B->>R: connect /ws/browser
    B->>R: auth with sign-in token
    R-->>B: auth.ok
    R-->>B: presence, which laptops are online

    B->>R: session.prompt for laptop X
    R->>L: session.prompt
    L-->>R: session.event, repeated
    R-->>B: session.event, repeated
    L-->>R: session.updated
    R-->>B: session.updated
```

| Direction | Message types |
|---|---|
| Browser to laptop | `agents.list`, `sessions.list`, `session.history`, `session.prompt`, `session.stop`, `permission.decision` |
| Laptop to browser | `agents.list.result`, `sessions.list.result`, `session.history.result`, `session.updated`, `session.event`, `permission.request`, `permission.resolved` |
| Relay to either | `auth.ok`, `presence`, `error` |

`permission.decision` may only come from a signed-in person. A voice connection that sends it is refused.

## 6. Voice call media

Audio does not pass through the api or the relay.

```mermaid
flowchart LR
    mic["Browser microphone"] -->|"WebRTC audio"| lk["LiveKit"]
    lk -->|"audio"| vw["Voice worker"]
    vw -->|"speech to text, text to speech"| sarvam["Sarvam AI"]
    vw -->|"text"| llm["Google Gemini, or the fallback provider"]
    vw -->|"prompts and results, WebSocket"| relay["Relay"]
    relay --> laptop["Laptop app"]
    vw -->|"spoken reply"| lk
    lk --> spk["Browser speaker"]
```

When hosted voice is switched off or the plan's minutes are used up, the website uses the browser's own speech features instead, and no audio leaves the device through this system.

## 7. Outbound calls to other services

| Service | Called by | Why | Data sent |
|---|---|---|---|
| Supabase Auth | Browser | Sign-in, sign-up, password reset | Email, password |
| Supabase Postgres | api, relay | All stored data | See the data model |
| Razorpay API | api | Create plans and subscriptions, read payments, cancel | Plan price, account id as a note; no card data |
| Razorpay Checkout | Browser | Payment window | Email for the receipt |
| LiveKit | api, browser, voice worker | Rooms and audio | Room name, audio |
| Sarvam AI | Voice worker | Speech | Call audio and reply text |
| Google Gemini (xAI or Anthropic as fallback) | Voice worker, API | Voice assistant, support chat | Conversation text, support chat messages |
| Sentry | api, relay, web, voice | Error reports | Error text, no bodies or tokens |

## 8. Trust zones and firewall rules

```mermaid
flowchart TB
    subgraph z1["Zone 1: public"]
        i["Any client"]
    end
    subgraph z2["Zone 2: edge"]
        c["Caddy"]
    end
    subgraph z3["Zone 3: services, private network"]
        s["web, api, relay, voice, redis"]
    end
    subgraph z4["Zone 4: data"]
        d["Postgres, service keys"]
    end
    i -->|"80, 443 only"| c
    c -->|"3000, 8080, 8081"| s
    s -->|"TLS"| d
```

| Rule | Setting |
|---|---|
| Inbound to the server | TCP 80, TCP 443, UDP 443. Nothing else |
| Service ports | Not published to the host; reachable only on the Docker network |
| Metrics | Private addresses only; Prometheus bound to 127.0.0.1 |
| Redis | No published port; password required |
| Client address | Taken from the proxy header only when the caller is in `TRUSTED_PROXIES` |
| Cross-origin requests | Allowed only from the origins in `ALLOWED_ORIGINS` |
| Laptop | No inbound rule needed at all |

## 9. Limits and timeouts

| Limit | Value |
|---|---|
| API request body | 16 KB |
| One relay message from an agent | about 24 KB of text per event |
| Waiting permission questions per laptop | 8 |
| Time to answer a permission question | 4 minutes, then it counts as no |
| Presence record lifetime on the bus | 45 seconds, refreshed every 15 |
| Plan and settings cache in the api | 30 seconds |
| Voice room join token | 2 minutes |
| Razorpay webhook answer | within 5 seconds, or Razorpay sends it again |
| Pending checkout | payable for 1 hour |
