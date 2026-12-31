import { redirect } from "next/navigation";
import { ActivityContent } from "@/components/activity/activity-content";
import { getSession } from "@/lib/session";

export default async function ActivityPage() {
  if ((await getSession())?.kind !== "member") redirect("/dashboard/settings");
  return <ActivityContent />;
}
