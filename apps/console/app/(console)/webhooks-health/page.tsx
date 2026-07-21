import type { Metadata } from "next";
import { WebhooksHealthContent } from "@/components/webhooks-health/webhooks-health-content";

export const metadata: Metadata = { title: "Webhooks health" };

export default function WebhooksHealthPage() {
  return <WebhooksHealthContent />;
}
