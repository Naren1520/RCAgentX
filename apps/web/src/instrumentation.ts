import * as Sentry from "@sentry/nextjs";
import { sentryDsn, sentryOptions } from "@/shared/monitoring";

/** Runs once when the Next.js server starts. */
export function register() {
  if (sentryDsn) Sentry.init(sentryOptions);
}

/** Reports errors thrown while rendering or handling a request on the server. */
export const onRequestError = Sentry.captureRequestError;
