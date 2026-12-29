"use client";

import { useState, type FormEvent } from "react";

import { Button, Field, Notice } from "@/shared/ui/controls";

import { buildMailto, topics } from "./message";

const box = "rounded-control border border-line bg-paper px-3 text-base hover:border-moss";

/**
 * The contact form. There is no mail server behind it yet, so sending opens
 * the visitor's own email app with the message already written, addressed to us.
 */
export function ContactForm({ to, name = "", email = "" }: { to: string; name?: string; email?: string }) {
  const [opened, setOpened] = useState(false);
  const [error, setError] = useState("");

  function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const value = (key: string) => String(data.get(key) ?? "").trim();
    const message = value("message");
    if (message.length < 10) {
      setError("Tell us a little more, so we can help: at least a sentence.");
      setOpened(false);
      return;
    }
    setError("");
    window.location.href = buildMailto(to, { name: value("name"), email: value("email"), topic: value("topic"), message });
    setOpened(true);
  }

  return (
    <form id="contact-form" onSubmit={send} className="flex scroll-mt-24 flex-col gap-5 border border-ink bg-paper p-5 sm:p-7">
      <h2 className="text-2xl">Send a message</h2>
      <div className="grid gap-5 sm:grid-cols-2">
        <Field id="contact-name" name="name" label="Your name" autoComplete="name" required maxLength={80} defaultValue={name} />
        <Field id="contact-email" name="email" type="email" label="Your email" autoComplete="email" required maxLength={120} defaultValue={email} />
      </div>
      <div className="flex flex-col gap-1.5">
        <label htmlFor="contact-topic" className="text-sm font-semibold">
          What is it about?
        </label>
        <select id="contact-topic" name="topic" defaultValue={topics[0]} className={`${box} min-h-11`}>
          {topics.map((t) => (
            <option key={t}>{t}</option>
          ))}
        </select>
      </div>
      <div className="flex flex-col gap-1.5">
        <label htmlFor="contact-message" className="text-sm font-semibold">
          Message
        </label>
        <textarea
          id="contact-message"
          name="message"
          required
          rows={6}
          maxLength={1500}
          aria-invalid={Boolean(error)}
          aria-describedby={error ? "contact-message-error" : "contact-message-hint"}
          className={`${box} resize-y py-2.5 ${error ? "border-rust" : ""}`}
        />
        {error ? (
          <p id="contact-message-error" className="text-sm text-rust">
            {error}
          </p>
        ) : (
          <p id="contact-message-hint" className="text-sm text-moss">
            Say what you were doing and what you saw. Never include a password.
          </p>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-4">
        <Button type="submit" variant="signal">
          Send message
        </Button>
        <p className="text-sm text-moss">Opens your email app with the message ready to send.</p>
      </div>
      {opened && (
        <Notice tone="info">
          Your email app should have opened with the message. Press send there to finish. If nothing opened, write to {to}{" "}
          directly.
        </Notice>
      )}
    </form>
  );
}
