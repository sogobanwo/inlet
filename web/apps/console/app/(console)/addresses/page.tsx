import type { Metadata } from "next";
import { AddressesScreen } from "@/components/screens/addresses";

export const metadata: Metadata = { title: "Deposit addresses" };

export default function Page() {
  return <AddressesScreen />;
}
