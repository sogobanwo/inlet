import type { Metadata } from "next";
import { WalletsContent } from "@/components/wallets/wallets-content";

export const metadata: Metadata = { title: "Wallets" };

export default function WalletsPage() {
  return <WalletsContent />;
}
