# Changelog

What changed in RCAgentX that people using it will notice. Newest first.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/). A version is released by pushing a `v*.*.*` tag.

## Unreleased

### Added

- Website pages: About, Contact, Getting started guide and Documentation, with a footer linking all of them.
- A support assistant on the Contact page that answers questions about RCAgentX and offers a contact form for anything else.
- A contact form on the Contact page.
- A new landing page with an illustrated overview of what you can do from your phone.
- A logo, used as the browser tab icon and in the header and footer.
- A "Connect your first laptop" screen for accounts with no laptop yet.
- On public pages, a button straight to your laptops when you are already signed in.

- "Load more" on the invoice list, so long histories open quickly.
- Pages fade into each other instead of jumping.
- Sending a message, removing a laptop, answering a permission request and stopping a renewal now show their result at once, and undo themselves with a message if the server refuses.
- A retried request (after a lost connection) is never carried out twice: removing a laptop, paying, cancelling and pairing are each done once.
- Responses are compressed with Brotli or gzip, so pages load faster on slow connections.
- Invoices are created by a background job that retries on its own if the payment service is briefly unavailable.
- When the payment service or an AI provider is down, the app stops waiting on it and says so at once (or uses the next provider) until it recovers.
- Optional request tracing (OpenTelemetry) and a shared cache (Redis) for people running their own copy.
- After each release, an automatic check of the live site that puts the previous version back if the new one does not answer properly.

### Changed

- The signed-in pages have a new header with "Laptops" and "Plan and usage" tabs, and a clearer plan and usage page.
- The voice assistant and the support assistant now use Google Gemini, with a second provider standing by if it is unavailable.
- Clicking the logo always goes to the landing page.
- Pages no longer bounce or stretch when scrolled past their edges.

### Security

- A support chat can only be reopened from the browser that started it, or by the signed-in owner of its email address.
