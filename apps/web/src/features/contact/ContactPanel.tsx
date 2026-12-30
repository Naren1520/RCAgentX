"use client";

import { CardSkeleton } from "@/shared/ui/skeleton";
import { useEffect, useState } from "react";

import { chatEnabled } from "@/features/support/api";
import { SupportChat } from "@/features/support/SupportChat";

import { ContactForm } from "./ContactForm";

/**
 * The working half of the Contact page. The assistant comes first; the form
 * appears when the assistant says a person is needed, when the visitor asks
 * for it, or when the assistant is switched off.
 */
export function ContactPanel({ to }: { to: string }) {
  // null while we find out whether the chat is on.
  const [chat, setChat] = useState<boolean | null>(null);
  const [form, setForm] = useState(false);
  const [visitor, setVisitor] = useState({ name: "", email: "" });

  useEffect(() => {
    let cancelled = false;
    chatEnabled()
      .catch(() => false) // cannot reach the server: the form still works
      .then((enabled) => {
        if (!cancelled) setChat(enabled);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  if (chat === null) {
    return <CardSkeleton what="the contact options" />;
  }
  if (!chat) {
    return <ContactForm to={to} />;
  }
  return (
    <div className="flex flex-col gap-6">
      <SupportChat
        onNeedForm={(who) => {
          setVisitor({ name: who.name, email: who.email });
          setForm(true);
        }}
      />
      {form ? (
        // Keyed so that a name and email learned later still fill the form in.
        <ContactForm key={visitor.email} to={to} name={visitor.name} email={visitor.email} />
      ) : (
        <p className="text-moss">
          Prefer to write to a person?{" "}
          <button type="button" onClick={() => setForm(true)} className="font-semibold text-ink underline underline-offset-4">
            Open the contact form
          </button>
        </p>
      )}
    </div>
  );
}
