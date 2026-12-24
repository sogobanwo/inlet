import type { Metadata } from "next";
import { RoutesContent } from "@/components/routes/routes-content";

export const metadata: Metadata = { title: "Deposit routes" };

export default function RoutesPage() {
  return <RoutesContent />;
}
