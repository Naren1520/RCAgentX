import type { AuthError } from "@supabase/supabase-js";

/**
 * Turns a Supabase auth error into a message for the person signing in.
 * Wrong email and wrong password get the same message, so the form never
 * reveals which addresses have accounts.
 */
export function authMessage(error: AuthError): string {
  switch (error.code) {
    case "invalid_credentials":
      return "Email or password is incorrect.";
    case "email_not_confirmed":
      return "Confirm your email address first. Check your inbox for the link we sent.";
    case "over_request_rate_limit":
    case "over_email_send_rate_limit":
      return "Too many attempts. Wait a few minutes and try again.";
    case "weak_password":
      return "That password is too easy to guess. Use at least 10 characters and avoid common passwords.";
    case "same_password":
      return "Choose a password you have not used on this account before.";
    case "user_already_exists":
    case "email_exists":
      return "That email cannot be used to create an account. Try signing in instead.";
    case "signup_disabled":
      return "New accounts are not open right now.";
    default:
      if (error.status === 0 || error.name === "AuthRetryableFetchError") {
        return "Cannot reach the sign-in service. Check your connection and try again.";
      }
      return "Something went wrong. Try again in a moment.";
  }
}

export const MIN_PASSWORD = 10;

export function checkEmail(email: string): string | undefined {
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) return "Enter a valid email address.";
}

export function checkPassword(password: string): string | undefined {
  if (password.length < MIN_PASSWORD) return `Use at least ${MIN_PASSWORD} characters.`;
  if (password.length > 72) return "Use 72 characters or fewer.";
}
