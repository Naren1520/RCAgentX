# Security

## Reporting a problem

If you find a security problem in RCAgentX, report it privately. Do not open a public issue, and do not post details anywhere public until it is fixed.

Email **narensonu1520@gmail.com** with the subject "Security: RCAgentX".

Include:

- what the problem is and what someone could do with it
- the steps to reproduce it, or a proof of concept
- which part is affected (for example the website, the API, the relay or the laptop app) and the version or commit if you know it
- how to reach you

## What happens next

| When | What we do |
|---|---|
| Within 3 working days | Confirm we received the report |
| Within 10 working days | Tell you whether we can reproduce it and how serious we judge it |
| When fixed | Tell you, and credit you if you want that |

Please give us a reasonable time to fix the problem before telling anyone else.

## While you test

- Use only accounts and laptops that are yours.
- Do not read, change or delete other people's data.
- Do not run tests that slow the service down for others, such as flooding it with requests.
- Stop and report as soon as you have shown the problem exists.

## In scope

- The website, the API and the relay
- The laptop app and how it pairs with an account
- Sign-in, pairing codes, device tokens and permission modes
- Remote approvals: anything that lets an agent act without the owner's yes
- Payments and invoices
- The support assistant on the Contact page

## Out of scope

- Problems in other companies' services (Supabase, LiveKit, Sarvam, Razorpay, Google, GitHub). Report those to them.
- Reports that need a device that is already compromised, or physical access to an unlocked laptop.
- Missing security headers or settings with no way shown to misuse them.
- Social engineering of staff.

## Supported versions

Only the latest release and the current `main` branch get security fixes.
