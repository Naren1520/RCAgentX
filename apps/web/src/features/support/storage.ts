// Where this browser remembers its chat. The key opens one support chat and
// nothing else: it is not a sign-in and gives no access to an account.
const KEY = "rcagentx.support-chat";

export function savedKey(): string | null {
  try {
    return window.localStorage.getItem(KEY);
  } catch {
    return null; // storage is blocked: the chat still works for this visit
  }
}

export function saveKey(key: string) {
  try {
    window.localStorage.setItem(KEY, key);
  } catch {
    // see above
  }
}

export function forgetKey() {
  try {
    window.localStorage.removeItem(KEY);
  } catch {
    // see above
  }
}
