import type { Metadata } from "next";
import { ProofsContent } from "@/components/proofs/proofs-content";

export const metadata: Metadata = { title: "Proofs" };

export default function ProofsPage() {
  return <ProofsContent />;
}
