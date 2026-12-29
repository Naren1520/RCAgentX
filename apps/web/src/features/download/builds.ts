// The laptop app's builds, as the release workflow names them.

export type System = "windows" | "mac" | "linux";

export type Build = {
  system: System;
  name: string;
  file: string;
  requirement: string;
  /** What the person does after the download finishes. */
  open: string;
  /** The operating system's warning about apps it has not seen before. */
  warning: string;
};

export const builds: Build[] = [
  {
    system: "windows",
    name: "Windows",
    file: "RCAgentX-Setup.exe",
    requirement: "Windows 10 or 11",
    open: "Open RCAgentX-Setup.exe from your Downloads folder and choose Install. It installs for your account only, so it does not ask for an administrator password.",
    warning: "Windows may say it protected your PC, because the app is new. Choose More info, then Run anyway.",
  },
  {
    system: "mac",
    name: "macOS",
    file: "RCAgentX-mac.zip",
    requirement: "macOS 11 or later, Apple or Intel chip",
    open: "Open the downloaded zip, then drag RCAgentX into your Applications folder and open it from there.",
    warning: "The first time, macOS may refuse to open it. Right-click RCAgentX, choose Open, then Open again.",
  },
  {
    system: "linux",
    name: "Linux",
    file: "RCAgentX-linux-amd64.tar.gz",
    requirement: "64-bit, with GTK 3 and WebKitGTK 4.1",
    open: "Unpack the archive and run the rcagentx-desktop program inside it.",
    warning: "If it does not start, install your distribution's WebKitGTK 4.1 package.",
  },
];

/** Guesses the visitor's system from the browser. Phones return null. */
export function detectSystem(userAgent: string): System | null {
  if (/android|iphone|ipad|ipod/i.test(userAgent)) return null;
  if (/windows/i.test(userAgent)) return "windows";
  if (/mac os x|macintosh/i.test(userAgent)) return "mac";
  if (/linux|x11/i.test(userAgent)) return "linux";
  return null;
}

/**
 * Where the builds are published, for example
 * https://github.com/<owner>/<repo>/releases/latest/download.
 * Only an https address is accepted, so a bad setting cannot produce a
 * download link to somewhere unsafe.
 */
export function downloadBase(value: string | undefined): string | null {
  if (!value) return null;
  try {
    const url = new URL(value);
    if (url.protocol !== "https:") return null;
    return url.toString().replace(/\/+$/, "");
  } catch {
    return null;
  }
}
