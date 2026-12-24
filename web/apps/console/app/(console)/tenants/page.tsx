import type { Metadata } from "next";
import { TenantsContent } from "@/components/tenants/tenants-content";

export const metadata: Metadata = { title: "Tenants" };

export default function TenantsPage() {
  return <TenantsContent />;
}
