import type { Metadata } from "next";
import { ReceiptContent } from "@/components/verify/receipt-content";

export const metadata: Metadata = { title: "Check your deposit" };

/** Public: customers open this from a link and have no Inlet account. */
export default function ReceiptPage() {
  return <ReceiptContent />;
}
