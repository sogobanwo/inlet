import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { CodeCard } from "@/components/auth/code-card";
import { getCode } from "@/lib/session";

export const metadata: Metadata = { title: "Enter your code", robots: { index: false } };

export default async function CodePage() {
  const code = await getCode();
  if (!code) redirect("/signin");
  return <CodeCard email={code.email} from={code.from} />;
}
