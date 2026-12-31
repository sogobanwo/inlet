import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { AuthCard } from "@/components/auth/auth-card";
import { demoEnabled, getSession } from "@/lib/session";

export const metadata: Metadata = { title: "Sign in" };

export default async function SignInPage() {
  // A revoked key still has a cookie, so only the demo skips this page.
  if ((await getSession())?.demo) redirect("/dashboard");
  return <AuthCard demo={demoEnabled()} />;
}
