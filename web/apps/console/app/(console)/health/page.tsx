import type { Metadata } from "next";
import { HealthScreen } from "@/components/screens/health";

export const metadata: Metadata = { title: "Health" };

export default function Page() {
  return <HealthScreen />;
}
