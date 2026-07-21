import type { Metadata } from "next";
import { AuditContent } from "@/components/audit/audit-content";

export const metadata: Metadata = { title: "Audit log" };

export default function AuditPage() {
  return <AuditContent />;
}
