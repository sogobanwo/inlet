import { redirect } from "next/navigation";

// Keys are issued by staff through the admin API; customers cannot list them.
export default function KeysPage() {
  redirect("/dashboard/settings");
}
