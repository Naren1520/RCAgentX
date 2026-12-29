import * as Sentry from "@sentry/nextjs";
import { sentryDsn, sentryOptions } from "@/shared/monitoring";

if (sentryDsn) {
  Sentry.init({
    ...sentryOptions,
    // Keep the browser bundle to error capture only.
    integrations: (defaults) => defaults.filter((i) => i.name !== "BrowserTracing" && i.name !== "Replay"),
  });
}

export const onRouterTransitionStart = Sentry.captureRouterTransitionStart;
