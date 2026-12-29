// Error reporting settings shared by the browser, the server and the edge
// runtime. With no NEXT_PUBLIC_SENTRY_DSN nothing is initialised and no
// errors leave the page, which is the default for local development.
import type { BrowserOptions } from "@sentry/nextjs";

export const sentryDsn = process.env.NEXT_PUBLIC_SENTRY_DSN ?? "";

export const sentryOptions: BrowserOptions = {
  dsn: sentryDsn,
  enabled: Boolean(sentryDsn),
  environment: process.env.NEXT_PUBLIC_APP_ENV ?? process.env.NODE_ENV,
  // Errors only: no performance tracing, no session replay, and no
  // cookies, IP addresses or request bodies attached to reports.
  tracesSampleRate: 0,
  dataCollection: {
    userInfo: false,
    cookies: false,
    httpHeaders: false,
    httpBodies: [],
    urlQueryParams: false,
  },
  beforeSend(event) {
    // Links in emails carry one-time tokens in the query string.
    if (event.request?.url) event.request.url = event.request.url.split("?")[0];
    delete event.request?.query_string;
    delete event.request?.cookies;
    return event;
  },
  beforeBreadcrumb(breadcrumb) {
    if (typeof breadcrumb.data?.url === "string") breadcrumb.data.url = breadcrumb.data.url.split("?")[0];
    if (typeof breadcrumb.data?.to === "string") breadcrumb.data.to = breadcrumb.data.to.split("?")[0];
    if (typeof breadcrumb.data?.from === "string") breadcrumb.data.from = breadcrumb.data.from.split("?")[0];
    return breadcrumb;
  },
};
