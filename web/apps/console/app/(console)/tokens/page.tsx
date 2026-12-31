import type { Metadata } from "next";
import { TokensScreen } from "@/components/screens/tokens";

export const metadata: Metadata = { title: "Tokens" };

export default function Page() {
  return <TokensScreen />;
}
