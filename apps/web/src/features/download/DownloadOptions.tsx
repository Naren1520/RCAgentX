"use client";

import { useSyncExternalStore } from "react";
import { Notice } from "@/shared/ui/controls";
import { builds, detectSystem, type Build } from "./builds";

const noop = () => () => {};

/** The visitor's system, known only in the browser. */
function useSystem() {
  return useSyncExternalStore(
    noop,
    () => detectSystem(navigator.userAgent),
    () => null,
  );
}

function DownloadLink({ base, build, primary }: { base: string; build: Build; primary: boolean }) {
  return (
    <a
      href={`${base}/${build.file}`}
      rel="noopener"
      className={
        primary
          ? "inline-flex min-h-12 items-center justify-center rounded-control bg-ink px-6 text-base font-semibold text-paper transition-colors hover:bg-moss"
          : "font-semibold underline underline-offset-4 hover:text-moss"
      }
    >
      {primary ? `Download for ${build.name}` : build.name}
    </a>
  );
}

export function DownloadOptions({ base }: { base: string | null }) {
  const system = useSystem();
  const mine = builds.find((b) => b.system === system);
  const others = builds.filter((b) => b !== mine);

  if (!base) {
    return (
      <Notice tone="info">
        The download is not published yet. If you run RCAgentX yourself, set NEXT_PUBLIC_DOWNLOAD_URL to where your
        release builds are hosted.
      </Notice>
    );
  }

  return (
    <div>
      {mine ? (
        <>
          <DownloadLink base={base} build={mine} primary />
          <p className="mt-3 text-sm text-moss">{mine.requirement}</p>
        </>
      ) : (
        <p className="max-w-[52ch] border-l-2 border-ink pl-3">
          The app goes on the laptop your coding agents run on. Open this page there, or pick its system below.
        </p>
      )}
      <p className="mt-6 flex flex-wrap items-baseline gap-x-5 gap-y-2 text-[0.95rem]">
        <span className="text-moss">{mine ? "Other systems" : "Download for"}</span>
        {others.map((b) => (
          <DownloadLink key={b.system} base={base} build={b} primary={false} />
        ))}
      </p>

      <h2 className="mt-12 text-2xl">Opening it the first time</h2>
      <dl className="mt-4 flex flex-col gap-5">
        {(mine ? [mine] : builds).map((b) => (
          <div key={b.system}>
            {!mine && <dt className="font-semibold">{b.name}</dt>}
            <dd className="max-w-[62ch] text-moss">
              {b.open} {b.warning}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
