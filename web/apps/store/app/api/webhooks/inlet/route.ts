import { WebhookVerificationError, constructEvent } from "inlet-stellar";
import type { WebhookEvent } from "inlet-stellar";
import { issuers } from "@/lib/currencies";
import { findOrderByWallet, getWebhook, saveOrder } from "@/lib/store";

/** Inlet calls this when a payment is confirmed. It is the only way an order gets paid. */
export async function POST(request: Request) {
  const webhook = getWebhook();
  if (!webhook) return new Response("Webhook not set up", { status: 503 });

  // The signature covers these exact bytes, so check it before parsing.
  const body = await request.text();
  let event: WebhookEvent;
  try {
    event = constructEvent<WebhookEvent>(
      body,
      request.headers.get("x-inlet-signature") ?? "",
      webhook.secret,
    );
  } catch (err) {
    if (err instanceof WebhookVerificationError) return new Response(err.message, { status: 400 });
    throw err;
  }

  // Other events, and deposits that aren't for this shop, need no action.
  const { data } = event;
  if (event.eventType !== "tx.confirmed" || !data.walletId) return new Response(null, { status: 204 });
  const order = findOrderByWallet(data.walletId);
  // The issuer matters as much as the symbol: anyone can make a token called USDC.
  const { chain, asset } = data;
  if (!order || chain !== "stellar" || asset?.symbol !== order.currency || asset.issuer !== issuers[order.currency]) {
    return new Response(null, { status: 204 });
  }

  // Inlet repeats a webhook it isn't sure arrived, so count each payment once.
  if (!order.payments.some((p) => p.transferId === data.transferId)) {
    const payment = {
      transferId: data.transferId,
      txHash: data.txHash,
      amountRaw: data.amountRaw,
      receivedAt: new Date().toISOString(),
      webhookBody: body,
    };
    saveOrder({ ...order, payments: [...order.payments, payment] });
  }
  return new Response(null, { status: 204 });
}
