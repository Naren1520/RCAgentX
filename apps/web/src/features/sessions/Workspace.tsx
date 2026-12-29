"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState, type FormEvent, type KeyboardEvent } from "react";
import { listDevices, platformName, removeDevice, type Device } from "@/features/devices/api";
import { messageOf } from "@/shared/api";
import type { AgentsListResult, Session, SessionEvent, SessionHistoryResult } from "@/shared/protocol";
import { supabase } from "@/shared/supabase/client";
import { Button, LinkButton, Notice, Wordmark } from "@/shared/ui/controls";
import { RelayError } from "./relay";
import { Transcript } from "./Transcript";
import { useRelay } from "./use-relay";

type Pane = "laptops" | "sessions" | "chat";

const relayMessage = (error: unknown) =>
  error instanceof RelayError ? error.message : "Something unexpected went wrong. Try again.";

function lastSeen(device: Device): string {
  if (!device.last_seen_at) return "Never connected";
  const minutes = Math.round((Date.now() - new Date(device.last_seen_at).getTime()) / 60_000);
  if (minutes < 2) return "Seen just now";
  if (minutes < 60) return `Seen ${minutes} min ago`;
  if (minutes < 60 * 24) return `Seen ${Math.round(minutes / 60)} h ago`;
  return `Seen ${new Date(device.last_seen_at).toLocaleDateString()}`;
}

function StatusDot({ on }: { on: boolean }) {
  return (
    <span
      aria-hidden
      className={`size-2.5 shrink-0 outline outline-1 ${on ? "bg-signal outline-ink" : "bg-transparent outline-moss"}`}
    />
  );
}

export function Workspace() {
  const router = useRouter();
  const { relay, state, online } = useRelay();

  const [devices, setDevices] = useState<Device[]>();
  const [devicesError, setDevicesError] = useState<string>();
  const [reloadKey, setReloadKey] = useState(0);
  const [deviceId, setDeviceId] = useState<string>();
  const [confirmRemove, setConfirmRemove] = useState(false);

  const [info, setInfo] = useState<AgentsListResult>();
  const [sessions, setSessions] = useState<Session[]>([]);
  const [sessionId, setSessionId] = useState<string>(); // undefined = composing a new session
  const [events, setEvents] = useState<SessionEvent[]>([]);
  const [pickedAgent, setAgent] = useState<string>();
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [pane, setPane] = useState<Pane>("laptops");

  const device = devices?.find((d) => d.id === deviceId);
  const deviceOnline = Boolean(deviceId && online.has(deviceId));
  const session = sessions.find((s) => s.id === sessionId);
  const usableAgents = useMemo(() => info?.agents.filter((a) => a.available) ?? [], [info]);

  const agent = pickedAgent ?? usableAgents[0]?.name;
  const reloadDevices = () => setReloadKey((k) => k + 1);

  useEffect(() => {
    let stale = false;
    listDevices()
      .then((list) => {
        if (stale) return;
        setDevices(list);
        setDevicesError(undefined);
      })
      .catch((error) => !stale && setDevicesError(messageOf(error)));
    return () => {
      stale = true;
    };
  }, [reloadKey]);

  useEffect(() => {
    if (state === "signed-out") router.replace("/login?next=/app");
  }, [state, router]);

  // Load what the selected laptop has whenever it is (or comes back) online.
  useEffect(() => {
    if (!relay || !deviceId || !deviceOnline) return;
    let stale = false;
    Promise.all([
      relay.request<AgentsListResult>(deviceId, "agents.list"),
      relay.request<{ sessions: Session[] }>(deviceId, "sessions.list"),
    ])
      .then(([agents, list]) => {
        if (stale) return;
        setInfo(agents.payload);
        setSessions(list.payload?.sessions ?? []);
        setProblem(undefined);
      })
      .catch((error) => !stale && setProblem(relayMessage(error)));
    return () => {
      stale = true;
    };
  }, [relay, deviceId, deviceOnline]);

  // Load a session's transcript when it is opened, or when the laptop reconnects.
  useEffect(() => {
    if (!relay || !deviceId || !sessionId || !deviceOnline) return;
    let stale = false;
    relay
      .request<SessionHistoryResult>(deviceId, "session.history", { session_id: sessionId })
      .then((reply) => !stale && setEvents(reply.payload?.events ?? []))
      .catch((error) => !stale && setProblem(relayMessage(error)));
    return () => {
      stale = true;
    };
  }, [relay, deviceId, sessionId, deviceOnline]);

  // Live updates from the selected laptop.
  useEffect(() => {
    if (!relay) return;
    return relay.onMessage((env) => {
      // A laptop we do not know about came online: it was just paired.
      if (env.type === "presence" && env.device_id && devices && !devices.some((d) => d.id === env.device_id)) {
        setReloadKey((k) => k + 1);
      }
      if (env.device_id !== deviceId) return;
      if (env.type === "session.updated") {
        const updated = env.payload as Session;
        setSessions((prev) => [updated, ...prev.filter((s) => s.id !== updated.id)]);
      } else if (env.type === "session.event") {
        const { session_id, event } = env.payload as { session_id: string; event: SessionEvent };
        if (session_id !== sessionId) return;
        setEvents((prev) => (prev.some((e) => e.seq === event.seq) ? prev : [...prev, event]));
      }
    });
  }, [relay, deviceId, sessionId, devices]);

  function chooseDevice(id: string) {
    setDeviceId(id);
    setSessionId(undefined);
    setSessions([]);
    setEvents([]);
    setInfo(undefined);
    setAgent(undefined);
    setProblem(undefined);
    setConfirmRemove(false);
    setPane("sessions");
  }

  function chooseSession(id?: string) {
    setSessionId(id);
    setEvents([]);
    setProblem(undefined);
    setPane("chat");
  }

  async function send(event?: FormEvent) {
    event?.preventDefault();
    const message = text.trim();
    if (!relay || !deviceId || !message || sending) return;
    setSending(true);
    setProblem(undefined);
    try {
      const reply = await relay.request<Session>(deviceId, "session.prompt", {
        session_id: sessionId,
        agent: sessionId ? undefined : agent,
        text: message,
      });
      setText("");
      if (reply.payload && reply.payload.id !== sessionId) setSessionId(reply.payload.id);
    } catch (error) {
      setProblem(relayMessage(error));
    } finally {
      setSending(false);
    }
  }

  function onComposerKey(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) void send();
  }

  async function remove() {
    if (!deviceId) return;
    try {
      await removeDevice(deviceId);
      setDeviceId(undefined);
      setPane("laptops");
      reloadDevices();
    } catch (error) {
      setProblem(messageOf(error));
    } finally {
      setConfirmRemove(false);
    }
  }

  async function signOut() {
    await supabase().auth.signOut();
    router.replace("/login");
  }

  const show = (p: Pane) => (pane === p ? "flex" : "hidden md:flex");
  const working = session?.status === "running";
  const canSend = deviceOnline && state === "open" && (sessionId ? !working : Boolean(agent));

  return (
    <div className="flex h-dvh flex-col">
      <header className="flex items-center justify-between border-b border-line bg-paper px-4 py-3">
        <Wordmark href="/app" />
        <div className="flex items-center gap-4 text-sm">
          {state === "offline" && <span className="text-rust">Reconnecting…</span>}
          <button onClick={signOut} className="font-semibold underline underline-offset-4">
            Sign out
          </button>
        </div>
      </header>

      <div className="flex min-h-0 flex-1">
        {/* Laptops */}
        <section className={`${show("laptops")} w-full flex-col border-line md:w-64 md:border-r`} aria-label="Laptops">
          <h2 className="px-4 pt-5 pb-3 text-lg">Laptops</h2>
          {devicesError && (
            <div className="px-4">
              <Notice tone="error">{devicesError}</Notice>
              <Button variant="quiet" className="mt-3" onClick={reloadDevices}>
                Try again
              </Button>
            </div>
          )}
          {!devices && !devicesError && <p className="px-4 text-sm text-moss">Loading…</p>}
          {devices?.length === 0 && (
            <p className="px-4 text-sm text-moss">No laptops yet. Pair one to reach the agents running on it.</p>
          )}
          <ul className="flex-1 overflow-y-auto">
            {devices?.map((d) => {
              const on = online.has(d.id);
              return (
                <li key={d.id}>
                  <button
                    onClick={() => chooseDevice(d.id)}
                    aria-current={d.id === deviceId}
                    className={`flex w-full items-center gap-3 border-l-4 px-4 py-3 text-left hover:bg-paper ${
                      d.id === deviceId ? "border-ink bg-paper" : "border-transparent"
                    }`}
                  >
                    <StatusDot on={on} />
                    <span className="min-w-0">
                      <span className="block truncate font-semibold">{d.name}</span>
                      <span className="block text-sm text-moss">
                        {platformName[d.platform]}, {on ? "online" : lastSeen(d).toLowerCase()}
                      </span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
          <div className="border-t border-line p-4">
            <LinkButton href="/pair" variant="quiet" className="w-full">
              Pair a laptop
            </LinkButton>
          </div>
        </section>

        {/* Sessions */}
        <section className={`${show("sessions")} w-full flex-col border-line md:w-72 md:border-r`} aria-label="Sessions">
          {!device ? (
            <p className="hidden p-5 text-sm text-moss md:block">Choose a laptop to see its sessions.</p>
          ) : (
            <>
              <div className="px-4 pt-4 pb-3">
                <button onClick={() => setPane("laptops")} className="mb-2 text-sm underline underline-offset-4 md:hidden">
                  All laptops
                </button>
                <h2 className="truncate text-lg">{device.name}</h2>
                {info && (
                  <p className="mt-1 text-sm text-moss">
                    <span className="font-mono text-[0.8rem] break-all">{info.work_dir}</span>
                    <br />
                    {info.permission_mode === "accept-edits" ? "Agents may edit files here." : "Read-only: agents cannot change files."}
                  </p>
                )}
              </div>
              {!deviceOnline && (
                <div className="px-4 pb-3">
                  <Notice tone="info">
                    This laptop is offline. Wake it and run <span className="font-mono text-[0.8rem]">rcagentx run</span>.
                  </Notice>
                </div>
              )}
              {deviceOnline && (
                <div className="px-4 pb-3">
                  <Button variant="signal" className="w-full" onClick={() => chooseSession(undefined)}>
                    New session
                  </Button>
                </div>
              )}
              <ul className="flex-1 overflow-y-auto">
                {sessions.map((s) => (
                  <li key={s.id}>
                    <button
                      onClick={() => chooseSession(s.id)}
                      aria-current={s.id === sessionId}
                      className={`flex w-full items-start gap-3 border-l-4 px-4 py-3 text-left hover:bg-paper ${
                        s.id === sessionId ? "border-ink bg-paper" : "border-transparent"
                      }`}
                    >
                      <span className="mt-1.5">
                        <StatusDot on={s.status === "running"} />
                      </span>
                      <span className="min-w-0">
                        <span className="block truncate">{s.title}</span>
                        <span className={`block text-sm ${s.status === "failed" ? "text-rust" : "text-moss"}`}>
                          {info?.agents.find((a) => a.name === s.agent)?.label ?? s.agent},{" "}
                          {s.status === "running" ? "working" : s.status === "failed" ? "stopped with an error" : "waiting for you"}
                        </span>
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              <div className="border-t border-line p-4">
                {confirmRemove ? (
                  <div className="flex flex-col gap-2">
                    <p className="text-sm">Remove {device.name}? It loses access right away and must be paired again.</p>
                    <div className="flex gap-2">
                      <Button variant="danger" className="flex-1" onClick={() => void remove()}>
                        Remove
                      </Button>
                      <Button variant="quiet" className="flex-1" onClick={() => setConfirmRemove(false)}>
                        Keep
                      </Button>
                    </div>
                  </div>
                ) : (
                  <button onClick={() => setConfirmRemove(true)} className="text-sm text-rust underline underline-offset-4">
                    Remove this laptop
                  </button>
                )}
              </div>
            </>
          )}
        </section>

        {/* Conversation */}
        <section className={`${show("chat")} min-w-0 flex-1 flex-col bg-paper`} aria-label="Conversation">
          {!device ? (
            <div className="m-auto max-w-sm p-6 text-center">
              <h2 className="text-2xl">Nothing selected</h2>
              <p className="mt-2 text-moss">Pick a laptop on the left, then open a session or start a new one.</p>
            </div>
          ) : (
            <>
              <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3 sm:px-6">
                <div className="min-w-0">
                  <button onClick={() => setPane("sessions")} className="text-sm underline underline-offset-4 md:hidden">
                    {device.name}
                  </button>
                  <h2 className="truncate text-lg">{session?.title ?? "New session"}</h2>
                </div>
                {working && (
                  <Button variant="quiet" onClick={() => relay.send(device.id, "session.stop", { session_id: sessionId })}>
                    Stop
                  </Button>
                )}
              </div>

              {sessionId ? (
                <Transcript events={events} working={Boolean(working)} />
              ) : (
                <div className="flex-1 overflow-y-auto px-4 py-6 sm:px-6">
                  <p className="max-w-prose text-moss">
                    {deviceOnline
                      ? "Tell the agent what to do. It runs in the folder shown for this laptop."
                      : "This laptop is offline, so a new session cannot start yet."}
                  </p>
                  {deviceOnline && info && usableAgents.length === 0 && (
                    <div className="mt-4 max-w-prose">
                      <Notice tone="error">No supported coding agent is installed on this laptop. Install Claude Code or Codex, then reload.</Notice>
                    </div>
                  )}
                  {usableAgents.length > 0 && (
                    <fieldset className="mt-6">
                      <legend className="text-sm font-semibold">Agent</legend>
                      <div className="mt-2 flex flex-wrap gap-2">
                        {usableAgents.map((a) => (
                          <label
                            key={a.name}
                            className={`cursor-pointer rounded-control border px-3 py-2 text-sm has-focus-visible:outline-2 has-focus-visible:outline-ink ${
                              agent === a.name ? "border-ink bg-ink text-paper" : "border-line hover:border-ink"
                            }`}
                          >
                            <input type="radio" name="agent" value={a.name} checked={agent === a.name} onChange={() => setAgent(a.name)} className="sr-only" />
                            {a.label}
                            {a.note ? ` (${a.note.replace(/\.$/, "").toLowerCase()})` : ""}
                          </label>
                        ))}
                      </div>
                    </fieldset>
                  )}
                </div>
              )}

              <form onSubmit={send} className="border-t border-line p-3 sm:p-4">
                {problem && (
                  <div className="mb-3">
                    <Notice tone="error">{problem}</Notice>
                  </div>
                )}
                <div className="flex items-end gap-2">
                  <label htmlFor="prompt" className="sr-only">
                    Message for the agent
                  </label>
                  <textarea
                    id="prompt"
                    value={text}
                    onChange={(e) => setText(e.target.value)}
                    onKeyDown={onComposerKey}
                    rows={2}
                    maxLength={32000}
                    disabled={!canSend}
                    placeholder={working ? "The agent is working…" : sessionId ? "Ask for changes or the next task" : "What should the agent do?"}
                    className="min-h-11 flex-1 resize-none rounded-control border border-line bg-stone px-3 py-2.5 text-base placeholder:text-moss/80 hover:border-moss disabled:opacity-60"
                  />
                  <Button type="submit" variant="signal" busy={sending} disabled={!canSend || !text.trim()}>
                    Send
                  </Button>
                </div>
              </form>
            </>
          )}
        </section>
      </div>

      <noscript>
        <p className="p-4">
          RCAgentX needs JavaScript. <Link href="/">Back to the home page</Link>
        </p>
      </noscript>
    </div>
  );
}
