import type { Metadata } from "next";
import { ForgotCard } from "@/components/auth/forgot-card";

export const metadata: Metadata = { title: "Set a new password" };

export default function ForgotPage() {
  return <ForgotCard />;
}
