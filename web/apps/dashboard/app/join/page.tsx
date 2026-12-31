import type { Metadata } from "next";
import { JoinCard } from "@/components/auth/join-card";

export const metadata: Metadata = { title: "Join your team", robots: { index: false } };

export default function JoinPage() {
  return <JoinCard />;
}
