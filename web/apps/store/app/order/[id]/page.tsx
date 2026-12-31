import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { OrderStatus } from "@/components/order-status";
import { toView } from "@/lib/inlet";
import { getOrder } from "@/lib/store";

export const metadata: Metadata = { title: "Your order", robots: { index: false } };

export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const order = getOrder((await params).id);
  if (!order) notFound();
  return <OrderStatus initial={toView(order)} />;
}
