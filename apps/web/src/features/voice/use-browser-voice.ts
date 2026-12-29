"use client";

import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { chunks } from "./speech";

// The parts of the browser speech-recognition API this file uses. The
// standard DOM typings do not include it.
type RecognitionAlternative = { transcript: string; confidence: number };
type RecognitionResult = { isFinal: boolean; 0: RecognitionAlternative };
type RecognitionEvent = { resultIndex: number; results: { length: number; [index: number]: RecognitionResult } };
type Recognition = {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  onresult: ((event: RecognitionEvent) => void) | null;
  onerror: ((event: { error: string }) => void) | null;
  onend: (() => void) | null;
  start(): void;
  abort(): void;
};
type RecognitionWindow = Window & {
  SpeechRecognition?: new () => Recognition;
  webkitSpeechRecognition?: new () => Recognition;
};

export type FreeVoicePhase = "listening" | "speaking" | "muted" | "idle";
export type FreeVoiceSupport = { speak: boolean; listen: boolean };

const NO_SUPPORT: FreeVoiceSupport = { speak: false, listen: false };
let cachedSupport: FreeVoiceSupport | undefined;

function readSupport(): FreeVoiceSupport {
  if (!cachedSupport) {
    const w = window as RecognitionWindow;
    cachedSupport = {
      speak: "speechSynthesis" in window && "SpeechSynthesisUtterance" in window,
      listen: Boolean(w.SpeechRecognition ?? w.webkitSpeechRecognition),
    };
  }
  return cachedSupport;
}

const subscribeNever = () => () => {};

// Words the recogniser is unsure about are not worth acting on. Some browsers
// report 0 for "unknown", which is let through.
const MIN_CONFIDENCE = 0.45;
// Recognition ends by itself after a pause and is started again. If it keeps
// ending instantly something is wrong, and restarting forever would spin.
const MAX_QUICK_RESTARTS = 5;
const QUICK_RESTART_MS = 1_000;

function listenProblem(code: string): string | undefined {
  switch (code) {
    case "not-allowed":
    case "service-not-allowed":
      return "Allow microphone access for this site to speak to the agent. Replies are still read aloud.";
    case "audio-capture":
      return "No microphone was found. Replies are still read aloud.";
    case "network":
      return "This browser needs an internet connection to understand speech. Replies are still read aloud.";
    case "language-not-supported":
      return "This browser cannot understand speech in your language. Replies are still read aloud.";
    default:
      return undefined; // no-speech and aborted are part of normal use
  }
}

/**
 * Voice without any paid service: the browser's own speech synthesis reads
 * text aloud and its speech recognition turns what the user says into text.
 * It listens and speaks in turns, never both, so it does not hear itself.
 */
export function useBrowserVoice(onHeard: (text: string) => void) {
  const support = useSyncExternalStore(subscribeNever, readSupport, () => NO_SUPPORT);

  const [deviceId, setDeviceId] = useState<string>();
  const [phase, setPhase] = useState<FreeVoicePhase>("idle");
  const [hearing, setHearing] = useState("");
  const [problem, setProblem] = useState<string>();
  // Whether listening works in this session: false once the microphone is refused or keeps failing.
  const [listens, setListens] = useState(true);

  const live = useRef(false);
  const muted = useRef(false);
  const canListen = useRef(false);
  const speaking = useRef(0); // utterances still queued or being spoken
  const recognition = useRef<Recognition | null>(null);
  const lastStart = useRef(0);
  const quickRestarts = useRef(0);
  const heard = useRef(onHeard);
  useEffect(() => {
    heard.current = onHeard;
  }, [onHeard]);

  // Recognition restarts itself when it ends; the ref lets it reach the latest listen().
  const restart = useRef<() => void>(() => {});

  const stopListening = useCallback(() => {
    const current = recognition.current;
    recognition.current = null;
    if (current) {
      current.onresult = current.onerror = current.onend = null;
      current.abort();
    }
    setHearing("");
  }, []);

  const listen = useCallback(() => {
    if (!live.current || muted.current || !canListen.current || speaking.current > 0 || recognition.current) return;
    const w = window as RecognitionWindow;
    const Ctor = w.SpeechRecognition ?? w.webkitSpeechRecognition;
    if (!Ctor) return;

    const r = new Ctor();
    r.lang = navigator.language || "en-IN";
    r.continuous = false;
    r.interimResults = true;
    r.onresult = (event) => {
      let interim = "";
      for (let i = event.resultIndex; i < event.results.length; i++) {
        const result = event.results[i];
        const best = result[0];
        if (!result.isFinal) {
          interim += best.transcript;
        } else if (best.confidence === 0 || best.confidence >= MIN_CONFIDENCE) {
          setHearing("");
          heard.current(best.transcript.trim());
          return;
        }
      }
      setHearing(interim.trim());
    };
    r.onerror = (event) => {
      const message = listenProblem(event.error);
      if (!message) return;
      canListen.current = false;
      setListens(false);
      setProblem(message);
    };
    r.onend = () => {
      if (recognition.current !== r) return;
      recognition.current = null;
      setHearing("");
      if (!live.current || muted.current || speaking.current > 0) return;
      if (!canListen.current) {
        setPhase("idle");
        return;
      }
      quickRestarts.current = Date.now() - lastStart.current < QUICK_RESTART_MS ? quickRestarts.current + 1 : 0;
      if (quickRestarts.current >= MAX_QUICK_RESTARTS) {
        canListen.current = false;
        setListens(false);
        setPhase("idle");
        setProblem("Listening keeps stopping in this browser. Replies are still read aloud; type to answer.");
        return;
      }
      restart.current();
    };

    recognition.current = r;
    lastStart.current = Date.now();
    try {
      r.start();
      setPhase("listening");
    } catch {
      recognition.current = null;
    }
  }, []);

  useEffect(() => {
    restart.current = listen;
  }, [listen]);

  /** Reads text aloud, after anything already queued. Listening pauses meanwhile. */
  const say = useCallback(
    (text: string) => {
      if (!live.current || !readSupport().speak) return;
      const parts = chunks(text);
      if (parts.length === 0) return;
      stopListening();
      setPhase("speaking");
      for (const part of parts) {
        const utterance = new SpeechSynthesisUtterance(part);
        utterance.lang = navigator.language || "en-IN";
        const done = () => {
          speaking.current = Math.max(0, speaking.current - 1);
          if (speaking.current > 0 || !live.current) return;
          if (muted.current) setPhase("muted");
          else if (canListen.current) listen();
          else setPhase("idle");
        };
        utterance.onend = done;
        utterance.onerror = done;
        speaking.current += 1;
        window.speechSynthesis.speak(utterance);
      }
    },
    [listen, stopListening],
  );

  const end = useCallback(() => {
    live.current = false;
    muted.current = false;
    speaking.current = 0;
    stopListening();
    if (readSupport().speak) window.speechSynthesis.cancel();
    setDeviceId(undefined);
    setPhase("idle");
  }, [stopListening]);

  // Leaving the page ends the mode, so the browser stops talking and listening.
  useEffect(() => end, [end]);

  /** Must be called from a click: browsers only allow speech that a user action started. */
  const start = useCallback(
    (device: string, greeting: string) => {
      const available = readSupport();
      if (!available.speak) {
        setProblem("This browser cannot read text aloud, so free voice mode is not available here.");
        return false;
      }
      end();
      setProblem(undefined);
      live.current = true;
      canListen.current = available.listen;
      setListens(available.listen);
      quickRestarts.current = 0;
      setDeviceId(device);
      say(greeting);
      return true;
    },
    [end, say],
  );

  const toggleMute = useCallback(() => {
    if (!live.current) return;
    muted.current = !muted.current;
    if (muted.current) {
      stopListening();
      if (speaking.current === 0) setPhase("muted");
    } else if (speaking.current === 0) {
      listen();
    }
  }, [listen, stopListening]);

  /** Stops whatever is being read aloud and goes back to listening. */
  const interrupt = useCallback(() => {
    if (!live.current || speaking.current === 0) return;
    speaking.current = 0;
    window.speechSynthesis.cancel();
    if (muted.current) setPhase("muted");
    else if (canListen.current) listen();
    else setPhase("idle");
  }, [listen]);

  const clearProblem = useCallback(() => setProblem(undefined), []);

  return {
    support,
    live: deviceId !== undefined,
    deviceId,
    phase,
    hearing,
    problem,
    canListen: support.listen && listens,
    start,
    end,
    say,
    toggleMute,
    interrupt,
    clearProblem,
  };
}
