"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Room, RoomEvent, Track, type Participant } from "livekit-client";
import { api, ApiError } from "@/shared/api";

export type CallStatus = "idle" | "connecting" | "live";
/** What the assistant is doing, as reported by the voice agent itself. */
export type AssistantState = "joining" | "listening" | "thinking" | "speaking";
export type Snippet = { id: number; title: string; content: string };

type VoiceSession = { url: string; token: string; room: string; max_seconds: number };

const SNIPPET_TOPIC = "rcagentx.snippet";
const AGENT_STATE = "lk.agent.state";
const JOIN_TIMEOUT_MS = 20_000;
const MAX_SNIPPETS = 5;

function micMessage(error: unknown): string | undefined {
  if (!(error instanceof DOMException)) return undefined;
  if (error.name === "NotAllowedError") return "Allow microphone access for this site, then call again.";
  if (error.name === "NotFoundError") return "No microphone was found on this device.";
  return undefined;
}

function parseSnippet(raw: string): Omit<Snippet, "id"> | undefined {
  try {
    const value: unknown = JSON.parse(raw);
    if (typeof value !== "object" || value === null) return undefined;
    const { title, content } = value as Record<string, unknown>;
    if (typeof title !== "string" || typeof content !== "string" || !content) return undefined;
    return { title: title.slice(0, 120), content: content.slice(0, 10_000) };
  } catch {
    return undefined;
  }
}

/** The paid voice service cannot take this call right now (not set up, down, or over a limit). */
function serviceUnavailable(error: unknown): boolean {
  return error instanceof ApiError && (error.code === "voice_unavailable" || error.status === 429 || error.status >= 500);
}

/**
 * One voice call at a time with the assistant for a chosen laptop.
 *
 * onUnavailable is told when the voice service cannot take the call, so the
 * page can fall back to the browser's own voice. It returns true if it did,
 * and then no error is shown.
 */
export function useCall(onUnavailable?: (deviceId: string) => boolean) {
  const [status, setStatus] = useState<CallStatus>("idle");
  const [deviceId, setDeviceId] = useState<string>();
  const [assistant, setAssistant] = useState<AssistantState>("joining");
  const [muted, setMuted] = useState(false);
  const [snippets, setSnippets] = useState<Snippet[]>([]);
  const [problem, setProblem] = useState<string>();

  const roomRef = useRef<Room | null>(null);
  const roomName = useRef<string>(undefined);
  const joinTimer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const nextId = useRef(1);
  const fallback = useRef(onUnavailable);
  useEffect(() => {
    fallback.current = onUnavailable;
  }, [onUnavailable]);

  const teardown = useCallback(() => {
    clearTimeout(joinTimer.current);
    const room = roomRef.current;
    roomRef.current = null;
    if (room) {
      room.removeAllListeners();
      void room.disconnect();
    }
    // Tell the server the call is over so its time stops counting now. If
    // this does not get through, the server ends the call by itself.
    const name = roomName.current;
    roomName.current = undefined;
    if (name) void api("/v1/voice/session/end", { method: "POST", body: { room: name } }).catch(() => undefined);
    setStatus("idle");
    setDeviceId(undefined);
    setAssistant("joining");
    setMuted(false);
  }, []);

  // Leaving the page ends the call.
  useEffect(() => teardown, [teardown]);

  const start = useCallback(
    async (device: string) => {
      if (roomRef.current) return;
      setProblem(undefined);
      setStatus("connecting");
      setDeviceId(device);

      const room = new Room();
      roomRef.current = room;
      const current = () => roomRef.current === room;
      let answered = false;

      const readState = (participant: Participant) => {
        const value = participant.attributes[AGENT_STATE];
        if (value === "listening" || value === "thinking" || value === "speaking") {
          clearTimeout(joinTimer.current);
          answered = true;
          setAssistant(value);
        }
      };

      room
        .on(RoomEvent.TrackSubscribed, (track) => {
          if (track.kind !== Track.Kind.Audio) return;
          const element = track.attach();
          element.hidden = true;
          document.body.appendChild(element);
        })
        .on(RoomEvent.TrackUnsubscribed, (track) => track.detach().forEach((element) => element.remove()))
        .on(RoomEvent.ParticipantAttributesChanged, (_changed, participant) => readState(participant))
        .on(RoomEvent.ParticipantConnected, readState)
        .on(RoomEvent.ParticipantDisconnected, () => {
          // The assistant is the only other participant: when it leaves, the call is over.
          if (!current()) return;
          teardown();
          // Leaving before saying anything means it could not start, not that the call ended.
          if (!answered && fallback.current?.(device)) return;
          setProblem("The voice assistant left the call. Try again in a moment.");
        })
        .on(RoomEvent.Disconnected, () => {
          if (!current()) return;
          teardown();
          setProblem("The call dropped. Call again to pick up where you left off.");
        });

      room.registerTextStreamHandler(SNIPPET_TOPIC, async (reader) => {
        const snippet = parseSnippet(await reader.readAll());
        if (!snippet || !current()) return;
        setSnippets((prev) => [{ id: nextId.current++, ...snippet }, ...prev].slice(0, MAX_SNIPPETS));
      });

      try {
        const session = await api<VoiceSession>("/v1/voice/session", { method: "POST", body: { device_id: device } });
        if (!current()) {
          void api("/v1/voice/session/end", { method: "POST", body: { room: session.room } }).catch(() => undefined);
          return;
        }
        roomName.current = session.room;
        await room.connect(session.url, session.token);
        await room.localParticipant.setMicrophoneEnabled(true);
        await room.startAudio();
        if (!current()) return;
        setStatus("live");
        room.remoteParticipants.forEach(readState);
        joinTimer.current = setTimeout(() => {
          if (!current()) return;
          teardown();
          if (fallback.current?.(device)) return;
          setProblem("The voice assistant did not answer. Try again in a moment.");
        }, JOIN_TIMEOUT_MS);
      } catch (error) {
        if (!current()) return;
        teardown();
        if (serviceUnavailable(error) && fallback.current?.(device)) return;
        // Out of plan minutes: say so, and carry on in the free voice mode.
        if (error instanceof ApiError && error.code === "voice_limit") {
          fallback.current?.(device);
          setProblem(error.message);
          return;
        }
        setProblem(
          micMessage(error) ??
            (error instanceof ApiError ? error.message : "Could not connect the call. Check your connection and try again."),
        );
      }
    },
    [teardown],
  );

  const toggleMute = useCallback(async () => {
    const room = roomRef.current;
    if (!room) return;
    const next = !room.localParticipant.isMicrophoneEnabled;
    try {
      await room.localParticipant.setMicrophoneEnabled(next);
      setMuted(!next);
    } catch (error) {
      setProblem(micMessage(error) ?? "Could not change the microphone.");
    }
  }, []);

  const dismissSnippet = useCallback((id: number) => setSnippets((prev) => prev.filter((s) => s.id !== id)), []);
  const clearProblem = useCallback(() => setProblem(undefined), []);

  return { status, deviceId, assistant, muted, snippets, problem, start, end: teardown, toggleMute, dismissSnippet, clearProblem };
}
