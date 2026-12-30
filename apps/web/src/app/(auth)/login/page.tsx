import type { Metadata } from "next";
import Link from "next/link";
import { LoginForm } from "@/features/auth/forms";

export const metadata: Metadata = { title: "Sign in" };

export default function Page() {
  return (
    <>
      <h1 className="text-center text-2xl">Sign in to RCAgentX</h1>
      <div className="mt-8">
        <LoginForm />
      </div>
      <p className="mt-6 border-t border-line pt-5 text-center text-sm text-moss">
        New here?{" "}
        <Link href="/signup" className="font-semibold text-ink underline underline-offset-4">
          Create an account
        </Link>
      </p>
    </>
  );
}
