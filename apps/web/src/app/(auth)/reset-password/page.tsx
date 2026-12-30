import type { Metadata } from "next";
import { ResetPasswordForm } from "@/features/auth/forms";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "New password" };

export default function Page() {
  return (
    <PageTransition>
      <>
        <h1 className="text-3xl">Choose a new password</h1>
        <p className="mt-3 mb-8 text-moss">Saving it signs you out on every other device.</p>
        <ResetPasswordForm />
      </>
    </PageTransition>
  );
}
