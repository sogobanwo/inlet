import type { Metadata } from "next";
import { UnmatchedScreen } from "@/components/screens/unmatched";

export const metadata: Metadata = { title: "Unmatched deposits" };

export default function Page() {
  return <UnmatchedScreen />;
}
