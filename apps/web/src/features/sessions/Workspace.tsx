"use client";

import { Bone, ListSkeleton, Skeleton } from "@/shared/ui/skeleton";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { listDevices, platformName, removeDevice, type Device } from "@/features/devices/api";
import { ApiError, messageOf } from "@/shared/api";
import { actionKeys } from "@/shared/idempotency";
import { optimistic, takeOut } from "@/shared/optimistic";
import type {
  AgentsListResult,
  PermissionRequest,
  PermissionResolved,
  Session,
  SessionEvent,
  SessionHistoryResult,
} from "@/shared/protocol";
import { AppHeader } from "@/features/app-shell/AppHeader";
import { Button, LinkButton, Notice } from "@/shared/ui/controls";
import { CallBar } from "@/features/voice/CallBar";
import { FreeVoiceBar } from "@/features/voice/FreeVoiceBar";
import { interpret, speakable } from "@/features/voice/speech";
import { useBrowserVoice } from "@/features/voice/use-browser-voice";
import { useCall } from "@/features/voice/use-call";
import { Approvals } from "./Approvals";
import { FirstLaptop } from "./FirstLaptop";
import { RelayError } from "./relay";
import { Transcript, type Outgoing } from "./Transcript";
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
  const [pane, setPane] = useState<Pane>("laptops");

  // Free voice mode: the browser reads replies aloud and hears prompts. It is
  // also what a call falls back to when the voice service cannot take it.
  const heard = useRef<(spoken: string) => void>(() => {});
  const voice = useBrowserVoice(useCallback((spoken: string) => heard.current(spoken), []));
  const [voiceIsFallback, setVoiceIsFallback] = useState(false);
  const lastSpoken = useRef(0);
  const { start: startVoice, say } = voice;

  const startFreeVoice = useCallback(
    (device: string, asFallback: boolean) => {
      const listens = voice.support.listen;
      const opening = asFallback ? "The voice assistant is not available, so this is free voice mode. " : "Free voice mode is on. ";
      const started = startVoice(device, opening + (listens ? "Say what the agent should do." : "I will read the agent's replies aloud."));
      if (!started) return false;
      setVoiceIsFallback(asFallback);
      setPane("chat");
      return true;
    },
    [startVoice, voice.support.listen],
  );

  const call = useCall(useCallback((device: string) => startFreeVoice(device, true), [startFreeVoice]));

  const [devices, setDevices] = useState<Device[]>();
  const [devicesError, setDevicesError] = useState<string>();
  const [reloadKey, setReloadKey] = useState(0);
  const [deviceId, setDeviceId] = useState<string>();
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [removeProblem, setRemoveProblem] = useState<string>();
  // Laptops whose removal is on its way: a list loaded meanwhile must not bring them back.
  const removing = useRef(new Set<string>());
  const [removeKeys] = useState(actionKeys);

  const [info, setInfo] = useState<AgentsListResult>();
  const [sessions, setSessions] = useState<Session[]>([]);
  const [sessionId, setSessionId] = useState<string>(); // undefined = composing a new session
  const [events, setEvents] = useState<SessionEvent[]>([]);
  const [waiting, setWaiting] = useState<PermissionRequest[]>([]);
  const [pickedAgent, setAgent] = useState<string>();
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [problem, setProblem] = useState<string>();
  // The message just sent, shown in the conversation until the laptop's own
  // record of it arrives: any message from the person later than `afterSeq`.
  const [outgoing, setOutgoing] = useState<Outgoing & { afterSeq: number }>();
  const sendCount = useRef(0);
  // The session on screen, for work that finishes after the person has moved on.
  const openSession = useRef<string | undefined>(undefined);
  // Permission requests the laptop has said are settled, so a failed answer does not bring one back.
  const settled = useRef(new Set<string>());

  const voiceDeviceId = voice.deviceId;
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
        setDevices(list.filter((d) => !removing.current.has(d.id)));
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
      .then((reply) => {
        if (stale) return;
        setEvents(reply.payload?.events ?? []);
        setWaiting(reply.payload?.waiting ?? []);
      })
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
      if (
        env.type === "presence" &&
        env.device_id &&
        devices &&
        !removing.current.has(env.device_id) &&
        !devices.some((d) => d.id === env.device_id)
      ) {
        setReloadKey((k) => k + 1);
      }
      if (env.device_id !== deviceId) return;
      if (env.type === "session.updated") {
        const updated = env.payload as Session;
        setSessions((prev) => [updated, ...prev.filter((s) => s.id !== updated.id)]);
      } else if (env.type === "session.event") {
        const { session_id, event } = env.payload as { session_id: string; event: SessionEvent };
        if (session_id !== sessionId) return;
        if (voiceDeviceId === deviceId && event.seq > lastSpoken.current) {
          lastSpoken.current = event.seq;
          if (event.kind === "assistant" && event.text) say(speakable(event.text));
          else if (event.kind === "result") say("The agent has finished.");
          else if (event.kind === "error") say("The agent stopped with an error. The details are on screen.");
        }
        setEvents((prev) => (prev.some((e) => e.seq === event.seq) ? prev : [...prev, event]));
      } else if (env.type === "permission.request") {
        const request = env.payload as PermissionRequest;
        if (request.session_id !== sessionId) return;
        setWaiting((prev) => (prev.some((r) => r.id === request.id) ? prev : [...prev, request]));
        if (voiceDeviceId === deviceId) say(`The agent is asking to use ${request.tool}. Allow it or not on the screen.`);
      } else if (env.type === "permission.resolved") {
        const { id } = env.payload as PermissionResolved;
        settled.current.add(id);
        setWaiting((prev) => prev.filter((r) => r.id !== id));
      }
    });
  }, [relay, deviceId, sessionId, devices, voiceDeviceId, say]);

  function chooseDevice(id: string) {
    if (voice.live && id !== voice.deviceId) voice.end();
    setDeviceId(id);
    openSession.current = undefined;
    setSessionId(undefined);
    setSessions([]);
    setEvents([]);
    setWaiting([]);
    setOutgoing(undefined);
    setInfo(undefined);
    setAgent(undefined);
    setProblem(undefined);
    setRemoveProblem(undefined);
    setConfirmRemove(false);
    setPane("sessions");
  }

  function chooseSession(id?: string) {
    lastSpoken.current = 0;
    openSession.current = id;
    setSessionId(id);
    setEvents([]);
    setWaiting([]);
    setOutgoing(undefined);
    setProblem(undefined);
    setPane("chat");
  }

  /**
   * Sends the answer to an agent's permission request. The request leaves the
   * screen at once; if the answer does not get through it comes back where it
   * was, with the reason, so it can be answered again.
   */
  async function answer(request: PermissionRequest, allow: boolean) {
    if (!relay || !deviceId) return;
    const removal = takeOut(waiting, (r) => r.id, request.id);
    if (!removal) return;
    await optimistic({
      apply() {
        setProblem(undefined);
        setWaiting((prev) => prev.filter((r) => r.id !== request.id));
      },
      run: () => relay.request(deviceId, "permission.decision", { id: request.id, session_id: request.session_id, allow }),
      rollback(error) {
        // Already answered elsewhere or out of time: it is no longer a question.
        const over = (error instanceof RelayError && error.code === "not_found") || settled.current.has(request.id);
        // Put it back only into the conversation it belongs to.
        if (!over && openSession.current === request.session_id) setWaiting((prev) => removal.restore(prev));
        setProblem(relayMessage(error));
      },
    });
  }

  /**
   * Sends a prompt to the agent. Resolves to whether it was accepted. The
   * message shows in the conversation straight away, and is taken out again if
   * it could not be sent.
   */
  async function submit(message: string): Promise<boolean> {
    if (!relay || !deviceId || !message || sending) return false;
    const id = ++sendCount.current;
    setSending(true);
    setProblem(undefined);
    setOutgoing({ id, text: message, afterSeq: events.at(-1)?.seq ?? -1 });
    try {
      const reply = await relay.request<Session>(deviceId, "session.prompt", {
        session_id: sessionId,
        agent: sessionId ? undefined : agent,
        text: message,
      });
      setOutgoing((current) => (current?.id === id ? { ...current, sent: true } : current));
      // A new session has its id now. Open it, unless the person went elsewhere while this was sending.
      if (reply.payload && reply.payload.id !== sessionId && openSession.current === sessionId) {
        openSession.current = reply.payload.id;
        setSessionId(reply.payload.id);
      }
      return true;
    } catch (error) {
      setOutgoing((current) => (current?.id === id ? undefined : current));
      setProblem(relayMessage(error));
      return false;
    } finally {
      setSending(false);
    }
  }

  async function send(event?: FormEvent) {
    event?.preventDefault();
    const message = text.trim();
    if (!message || !canSend || sending) return;
    setText("");
    // Not sent: the words go back in the box, unless something new was typed meanwhile.
    if (!(await submit(message))) setText((current) => current || message);
  }

  /** What was said in free voice mode: a command, or a prompt for the agent. */
  async function onHeard(spoken: string) {
    const what = interpret(spoken);
    if (!what || !deviceId) return;
    if (what.kind === "end") {
      voice.end();
    } else if (what.kind === "stop") {
      if (session?.status === "running") {
        relay.send(deviceId, "session.stop", { session_id: sessionId });
        say("Stopping the agent.");
      } else {
        say("The agent is not working on anything.");
      }
    } else if (!deviceOnline || state !== "open") {
      say("The laptop is not reachable right now.");
    } else if (session?.status === "running") {
      say("The agent is still working. Say stop to stop it.");
    } else if (!sessionId && !agent) {
      say("There is no coding agent to use on this laptop.");
    } else {
      say((await submit(what.text)) ? "Sent." : "That could not be sent. The reason is on screen.");
    }
  }
  useEffect(() => {
    heard.current = (spoken) => void onHeard(spoken);
  });

  function onComposerKey(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) void send();
  }

  /**
   * Removes the selected laptop. It leaves the list at once; if the request
   * fails it goes back to the place it had, and the reason is shown.
   */
  async function remove() {
    const id = deviceId;
    const removal = id && devices ? takeOut(devices, (d) => d.id, id) : undefined;
    if (!id || !removal) return;
    const key = removeKeys.for(id);
    const outcome = await optimistic({
      apply() {
        removing.current.add(id);
        setConfirmRemove(false);
        setRemoveProblem(undefined);
        setProblem(undefined);
        setDevices((list) => list?.filter((d) => d.id !== id));
        setDeviceId(undefined);
        setPane("laptops");
      },
      async run() {
        try {
          await removeDevice(id, key);
        } catch (error) {
          // Already removed, here or somewhere else: that is what was asked for.
          if (!(error instanceof ApiError && error.status === 404)) throw error;
        }
      },
      rollback(error) {
        removing.current.delete(id);
        setDevices((list) => (list ? removal.restore(list) : list));
        // Select it again, unless the person has picked another laptop since.
        setDeviceId((current) => current ?? id);
        setRemoveProblem(`${removal.item.name} could not be removed. ${messageOf(error)}`);
      },
    });
    removing.current.delete(id);
    removeKeys.settle(key, outcome.ok ? undefined : outcome.error);
  }

  const show = (p: Pane) => (pane === p ? "flex" : "hidden md:flex");
  const working = session?.status === "running";
  const canSend = deviceOnline && state === "open" && (sessionId ? !working : Boolean(agent));
  // The sent message stands in until the laptop's own copy of it is in the conversation.
  const echo = outgoing && !events.some((e) => e.kind === "user" && e.seq > outgoing.afterSeq) ? outgoing : undefined;

  return (
    <div className="flex h-dvh flex-col">
      <AppHeader>
        {state === "offline" && (
          <span role="status" className="font-semibold text-signal">
            Reconnecting…
          </span>
        )}
      </AppHeader>

      <CallBar
        status={call.status}
        deviceName={devices?.find((d) => d.id === call.deviceId)?.name}
        assistant={call.assistant}
        muted={call.muted}
        snippets={call.snippets}
        problem={call.problem}
        onMute={() => void call.toggleMute()}
        onEnd={call.end}
        onDismissSnippet={call.dismissSnippet}
        onClearProblem={call.clearProblem}
      />
      <FreeVoiceBar
        live={voice.live}
        deviceName={devices?.find((d) => d.id === voice.deviceId)?.name}
        phase={voice.phase}
        hearing={voice.hearing}
        canListen={voice.canListen}
        notice={
          (voiceIsFallback ? "The voice assistant is not available right now, so your browser is doing the talking. " : "") +
          (voice.canListen
            ? "What you say is sent to the agent as it was heard. Say \u201cstop\u201d to stop the agent, or \u201cend voice mode\u201d to finish."
            : "Replies are read aloud. Type to answer.")
        }
        problem={voice.problem}
        onMute={voice.toggleMute}
        onInterrupt={voice.interrupt}
        onEnd={voice.end}
        onClearProblem={voice.clearProblem}
      />

      {devices?.length === 0 ? (
        <FirstLaptop />
      ) : (
      <div className="flex min-h-0 flex-1">
        {/* Laptops */}
        <section className={`${show("laptops")} w-full flex-col border-line md:w-64 md:border-r`} aria-label="Laptops">
          <h2 className="flex items-baseline justify-between px-4 pt-5 pb-3 text-lg">
            Laptops
            {devices && devices.length > 0 && (
              <span className="font-sans text-sm font-normal tracking-normal text-moss">
                {devices.filter((d) => online.has(d.id)).length} of {devices.length} online
              </span>
            )}
          </h2>
          {devicesError && (
            <div className="px-4">
              <Notice tone="error">{devicesError}</Notice>
              <Button variant="quiet" className="mt-3" onClick={reloadDevices}>
                Try again
              </Button>
            </div>
          )}
          {removeProblem && (
            <div className="px-4 pb-3">
              <Notice tone="error">{removeProblem}</Notice>
            </div>
          )}
          {!devices && !devicesError && <ListSkeleton what="your laptops" />}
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
            <LinkButton href="/download" variant="quiet" className="w-full">
              Add a laptop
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
                    {info.permission_mode === "accept-edits"
                      ? "Agents may edit files here."
                      : info.permission_mode === "ask"
                        ? "Agents ask you here before they change anything."
                        : "Read-only: agents cannot change files."}
                  </p>
                )}
              </div>
              {!deviceOnline && (
                <div className="px-4 pb-3">
                  <Notice tone="info">
                    This laptop is offline. Wake it, open RCAgentX on it and check the switch is on.
                  </Notice>
                </div>
              )}
              {deviceOnline && (
                <div className="flex flex-col gap-2 px-4 pb-3">
                  <Button variant="signal" className="w-full" onClick={() => chooseSession(undefined)}>
                    New session
                  </Button>
                  {call.status === "idle" && !voice.live && (
                    <>
                      <Button variant="quiet" className="w-full" onClick={() => void call.start(device.id)}>
                        Call this laptop
                      </Button>
                      {voice.support.speak && (
                        <button
                          onClick={() => startFreeVoice(device.id, false)}
                          className="min-h-9 text-sm underline underline-offset-4"
                        >
                          Use free voice mode instead
                        </button>
                      )}
                    </>
                  )}
                </div>
              )}
              {deviceOnline && !info && <ListSkeleton what="this laptop's sessions" />}
              {info && sessions.length === 0 && (
                <div className="mx-4 border border-dashed border-moss px-4 py-5">
                  <p className="font-semibold">No sessions yet</p>
                  <p className="mt-1 text-sm text-moss">Start one with New session and it will be listed here.</p>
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
                          {s.waiting
                            ? "needs your answer"
                            : s.status === "running"
                              ? "working"
                              : s.status === "failed"
                                ? "stopped with an error"
                                : "waiting for you"}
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
          {!devices && !devicesError ? (
            <Skeleton what="your laptops" className="m-auto w-full max-w-md p-6">
              <Bone className="h-9 w-3/5" />
              <Bone className="mt-5 h-4 w-full" />
              <Bone className="mt-3 h-4 w-4/5" />
            </Skeleton>
          ) : !device ? (
            <div className="m-auto max-w-md p-6">
              <h2 className="text-3xl">Choose a laptop</h2>
              <p className="mt-3 text-lg text-moss">
                Pick one from the list to see what its agents have been doing, or to give them the next task.
              </p>
              <p className="mt-6 border-l-2 border-signal pl-3 text-sm">
                A filled square next to a laptop means it is online and can be reached now.
              </p>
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

              {sessionId || echo ? (
                <>
                  <Transcript events={events} working={Boolean(working)} waiting={waiting.length > 0} sending={echo} />
                  <Approvals requests={waiting} onAnswer={answer} />
                </>
              ) : (
                <div className="flex-1 overflow-y-auto px-4 py-6 sm:px-6">
                  <p className="max-w-prose text-moss">
                    {deviceOnline
                      ? "Tell the agent what to do. It runs in the folder shown for this laptop."
                      : "This laptop is offline, so a new session cannot start yet."}
                  </p>
                  {deviceOnline && info && usableAgents.length === 0 && (
                    <div className="mt-4 max-w-prose">
                      <Notice tone="error">No supported coding agent is installed on this laptop. Install Claude Code or another supported agent there, then reload.</Notice>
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
      )}

      <noscript>
        <p className="p-4">
          RCAgentX needs JavaScript. <Link href="/">Back to the home page</Link>
        </p>
      </noscript>
    </div>
  );
}
