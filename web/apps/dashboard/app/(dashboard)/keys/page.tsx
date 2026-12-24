import type { Metadata } from "next";
import { KeysContent } from "@/components/keys/keys-content";

export const metadata: Metadata = { title: "API keys" };

export default function KeysPage() {
  return <KeysContent />;
}
