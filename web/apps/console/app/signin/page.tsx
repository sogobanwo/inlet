import type { Metadata } from "next";
import { SigninScreen } from "@/components/auth/signin-screen";

export const metadata: Metadata = { title: "Sign in" };

export default function SigninPage() {
  return <SigninScreen />;
}
