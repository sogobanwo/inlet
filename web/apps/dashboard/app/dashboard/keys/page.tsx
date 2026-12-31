import { redirect } from "next/navigation";
import { KeysContent } from "@/components/keys/keys-content";
import { getSession } from "@/lib/session";

export default async function KeysPage() {
  if ((await getSession())?.kind !== "member") redirect("/dashboard/settings");
  return <KeysContent />;
}
