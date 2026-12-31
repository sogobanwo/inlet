import { isCurrency } from "@/lib/currencies";
import { createOrder } from "@/lib/inlet";
import { MAX_QUANTITY, products } from "@/lib/products";

// Anyone can order without signing in, so cap how fast orders are made.
const MAX_ORDERS_PER_MINUTE = 30;
let recent: number[] = [];

export async function POST(request: Request) {
  const body = (await request.json().catch(() => null)) as {
    basket?: Record<string, unknown> | null;
    currency?: unknown;
  } | null;
  const items = products.flatMap(({ id, name, price }) => {
    const quantity = body?.basket?.[id];
    return typeof quantity === "number" && Number.isInteger(quantity) && quantity > 0
      ? [{ id, name, price, quantity: Math.min(quantity, MAX_QUANTITY) }]
      : [];
  });
  if (items.length === 0) {
    return Response.json({ error: "Your basket is empty." }, { status: 400 });
  }

  const currency = body?.currency;
  if (!isCurrency(currency)) {
    return Response.json({ error: "Choose XLM, USDC or EURC." }, { status: 400 });
  }

  const now = Date.now();
  recent = recent.filter((t) => now - t < 60_000);
  if (recent.length >= MAX_ORDERS_PER_MINUTE) {
    return Response.json({ error: "The shop is busy. Try again in a minute." }, { status: 429 });
  }
  recent.push(now);

  try {
    const { id } = await createOrder(items, currency);
    return Response.json({ id }, { status: 201 });
  } catch (err) {
    console.error("create order:", err);
    return Response.json(
      { error: "The shop couldn't get payment details from Inlet. Try again." },
      { status: 502 },
    );
  }
}
