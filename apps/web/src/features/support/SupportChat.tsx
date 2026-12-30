"use client";

import { CardSkeleton } from "@/shared/ui/skeleton";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";

import { ApiError, messageOf } from "@/shared/api";
import { Button, Field, Notice } from "@/shared/ui/controls";

import { type ChatInfo, type ChatMessage, deleteChat, openChat, sendMessage, startChat } from "./api";
import { linkify } from "./linkify";
import { forgetKey, saveKey, savedKey } from "./storage";

const starters = ["How do I create an account?", "How do I set up my laptop?", "What do the permission modes mean?"];

const MAX_LENGTH = 1000;

type Visitor = { name: string; email: string };

/**
 * The support chat. A visitor gives a name and an email, then asks about the
 * product. `onNeedForm` is called when an answer says a person should take over.
 */
export function SupportChat({ onNeedForm }: { onNeedForm: (visitor: Visitor) => void }) {
  const [key, setKey] = useState<string | null>(null);
  const [chat, setChat] = useState<ChatInfo | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [loading, setLoading] = useState(true);
  const [waiting, setWaiting] = useState(false);
  const [error, setError] = useState("");
  const [confirmDelete, setConfirmDelete] = useState(false);
  const list = useRef<HTMLDivElement>(null);

  // A browser that already has a chat goes straight back into it.
  useEffect(() => {
    const saved = savedKey();
    let cancelled = false;
    Promise.resolve(saved ? openChat(saved) : null)
      .then((result) => {
        if (cancelled || !saved || !result) return;
        setKey(saved);
        setChat(result.chat);
        setMessages(result.messages);
      })
      .catch((cause) => {
        // The chat was deleted or has expired: start again.
        if (cause instanceof ApiError && cause.status === 401) forgetKey();
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    list.current?.scrollTo({ top: list.current.scrollHeight });
  }, [messages, waiting]);

  async function begin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setError("");
    setWaiting(true);
    try {
      const result = await startChat(String(data.get("name") ?? ""), String(data.get("email") ?? ""));
      saveKey(result.token);
      setKey(result.token);
      setChat(result.chat);
      setMessages(result.messages);
    } catch (cause) {
      setError(messageOf(cause));
    } finally {
      setWaiting(false);
    }
  }

  async function send(text: string) {
    text = text.trim();
    if (!key || !chat || !text || waiting) return false;
    setError("");
    setWaiting(true);
    // Show the question at once; the server's copy replaces it with the answer.
    // Only one question waits at a time, so one placeholder id is enough.
    const pending: ChatMessage = { id: -1, role: "visitor", body: text, show_form: false, created_at: "" };
    setMessages((current) => [...current, pending]);
    try {
      const result = await sendMessage(key, text);
      setMessages((current) => [...current.filter((m) => m !== pending), ...result.messages]);
      if (result.messages.some((m) => m.show_form)) onNeedForm(chat);
      return true;
    } catch (cause) {
      setMessages((current) => current.filter((m) => m !== pending));
      if (cause instanceof ApiError && cause.status === 401) {
        leave();
      }
      setError(messageOf(cause));
      return false;
    } finally {
      setWaiting(false);
    }
  }

  function leave() {
    forgetKey();
    setKey(null);
    setChat(null);
    setMessages([]);
    setConfirmDelete(false);
  }

  async function remove() {
    if (!key) return;
    setError("");
    try {
      await deleteChat(key);
      leave();
    } catch (cause) {
      setError(messageOf(cause));
    }
  }

  if (loading) {
    return <CardSkeleton what="the chat" />;
  }

  if (!chat) {
    return (
      <form onSubmit={begin} className="flex flex-col gap-5 border border-ink bg-paper p-5 sm:p-7">
        <div>
          <h2 className="text-2xl">Ask the assistant</h2>
          <p className="mt-2 text-moss">
            It answers questions about RCAgentX and can walk you through setting it up. First, tell us who is asking.
          </p>
        </div>
        <div className="grid gap-5 sm:grid-cols-2">
          <Field id="chat-name" name="name" label="Your name" autoComplete="name" required maxLength={80} />
          <Field id="chat-email" name="email" type="email" label="Your email" autoComplete="email" required maxLength={254} />
        </div>
        {error && <Notice tone="error">{error}</Notice>}
        <div>
          <Button type="submit" variant="signal" busy={waiting}>
            {waiting ? "Starting…" : "Start the chat"}
          </Button>
        </div>
        <p className="text-sm text-moss">
          Answers are written by an AI assistant and can be wrong. The chat is saved with your name and email so that we
          can help; see the{" "}
          <Link href="/privacy" className="underline underline-offset-4 hover:text-ink">
            privacy policy
          </Link>
          .
        </p>
      </form>
    );
  }

  return (
    <section aria-label="Chat with the assistant" className="flex flex-col border border-ink bg-paper">
      <header className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-b border-ink px-5 py-4 sm:px-7">
        <h2 className="text-2xl">Ask the assistant</h2>
        <p className="text-sm text-moss">Chatting as {chat.email}</p>
      </header>

      <div ref={list} role="log" aria-live="polite" className="flex max-h-[30rem] min-h-64 flex-col gap-3 overflow-y-auto px-5 py-5 sm:px-7">
        <Bubble role="assistant">
          Hello {chat.name}. Ask me anything about RCAgentX: creating an account, setting up your laptop, permission modes,
          calls or plans.
        </Bubble>
        {messages.map((m) => (
          <Bubble key={m.id} role={m.role}>
            {linkify(m.body).map((part, i) =>
              part.href ? (
                <Link key={i} href={part.href} className="font-semibold underline underline-offset-4">
                  {part.text}
                </Link>
              ) : (
                part.text
              ),
            )}
            {m.show_form && (
              <a href="#contact-form" className="mt-2 block font-semibold underline underline-offset-4">
                Go to the contact form
              </a>
            )}
          </Bubble>
        ))}
        {waiting && <p className="text-sm text-moss">Writing an answer…</p>}
        {messages.length === 0 && !waiting && (
          <ul className="mt-1 flex flex-wrap gap-2">
            {starters.map((question) => (
              <li key={question}>
                <button
                  type="button"
                  onClick={() => send(question)}
                  className="rounded-control border border-line px-3 py-2 text-left text-sm font-semibold hover:border-ink"
                >
                  {question}
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      <Composer disabled={waiting} onSend={send} />

      {error && (
        <div className="px-5 pb-4 sm:px-7">
          <Notice tone="error">{error}</Notice>
        </div>
      )}

      <footer className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t border-line px-5 py-3 text-sm text-moss sm:px-7">
        <p>Written by an AI assistant. It can be wrong, and it cannot see your account.</p>
        {confirmDelete ? (
          <p className="flex items-center gap-3">
            Delete this chat for good?
            <button type="button" onClick={remove} className="font-semibold text-rust underline underline-offset-4">
              Delete
            </button>
            <button type="button" onClick={() => setConfirmDelete(false)} className="font-semibold underline underline-offset-4">
              Keep
            </button>
          </p>
        ) : (
          <button type="button" onClick={() => setConfirmDelete(true)} className="font-semibold underline underline-offset-4 hover:text-ink">
            Delete this chat
          </button>
        )}
      </footer>
    </section>
  );
}

function Bubble({ role, children }: { role: "visitor" | "assistant"; children: React.ReactNode }) {
  const mine = role === "visitor";
  return (
    <div className={`flex ${mine ? "justify-end" : "justify-start"}`}>
      <div
        className={`max-w-[85%] rounded-control px-4 py-2.5 whitespace-pre-wrap [overflow-wrap:anywhere] ${
          mine ? "bg-ink text-paper" : "border border-line bg-stone"
        }`}
      >
        <span className="sr-only">{mine ? "You: " : "Assistant: "}</span>
        {children}
      </div>
    </div>
  );
}

function Composer({ disabled, onSend }: { disabled: boolean; onSend: (text: string) => Promise<boolean> }) {
  const [text, setText] = useState("");

  async function submit() {
    if (await onSend(text)) setText("");
  }

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    // Enter sends, Shift+Enter starts a new line. Never while a word is still
    // being composed (Japanese, Chinese and Korean keyboards).
    if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
      event.preventDefault();
      void submit();
    }
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
      className="flex items-end gap-3 border-t border-ink px-5 py-4 sm:px-7"
    >
      <div className="flex flex-1 flex-col gap-1.5">
        <label htmlFor="chat-message" className="text-sm font-semibold">
          Your question
        </label>
        <textarea
          id="chat-message"
          rows={2}
          maxLength={MAX_LENGTH}
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={onKeyDown}
          placeholder="For example: my laptop shows as offline"
          className="resize-none rounded-control border border-line bg-paper px-3 py-2.5 text-base placeholder:text-moss/70 hover:border-moss"
        />
      </div>
      <Button type="submit" variant="signal" disabled={disabled || text.trim() === ""}>
        Send
      </Button>
    </form>
  );
}
