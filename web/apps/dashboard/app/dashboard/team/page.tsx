import { redirect } from "next/navigation";
import { TeamContent } from "@/components/team/team-content";
import { getSession } from "@/lib/session";

export default async function TeamPage() {
  if ((await getSession())?.kind !== "member") redirect("/dashboard/settings");
  return <TeamContent />;
}
