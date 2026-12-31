import { toView, withReceipt } from "@/lib/inlet";
import { getOrder } from "@/lib/store";

export async function GET(_: Request, { params }: { params: Promise<{ id: string }> }) {
  const order = getOrder((await params).id);
  if (!order) return Response.json({ error: "No such order." }, { status: 404 });
  return Response.json(toView(await withReceipt(order)));
}
