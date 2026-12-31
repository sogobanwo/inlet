import "server-only";
import { InletApiError, InletClient, formatBaseUnits, parseToBaseUnits } from "inlet-stellar";
import type { Transfer, TransferProof } from "inlet-stellar";
import { getOrder, getWebhook, saveOrder, saveWebhook } from "./store";
import type { Currency } from "./currencies";
import type { Order, OrderItem, OrderView } from "./types";

// Every asset on Stellar has seven decimal places.
const DECIMALS = 7;

function required(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`Set ${name}. See .env.example.`);
  return value;
}

const client = () =>
  new InletClient({ apiKey: required("INLET_API_KEY"), baseUrl: required("INLET_API_URL") });

// Shared by every route: see lib/store.ts.
const shared = globalThis as typeof globalThis & {
  webhookSetup?: Promise<void>;
  receiptChecks?: Map<string, number>;
};

/** Tells Inlet where to send payment news. Runs once, before the first order. */
function ensureWebhook(): Promise<void> {
  const url = `${required("SHOP_PUBLIC_URL").replace(/\/+$/, "")}/shop/api/webhooks/inlet`;
  if (getWebhook()?.url === url) return Promise.resolve();
  shared.webhookSetup ??= client()
    .webhookEndpoints.create({ url })
    .then(({ signingSecret }) => {
      if (!signingSecret) throw new Error("Inlet returned no signing secret.");
      saveWebhook({ url, secret: signingSecret });
    })
    .finally(() => {
      shared.webhookSetup = undefined;
    });
  return shared.webhookSetup;
}

export async function createOrder(items: OrderItem[], currency: Currency): Promise<Order> {
  await ensureWebhook();
  const inlet = client();
  const id = crypto.randomUUID();
  // One wallet per order, so the payment itself says which order it is for.
  const wallet = await inlet.wallets.create({ label: `Kite order ${id.slice(0, 8)}` });
  const route = await inlet.depositRoutes.create(wallet.id, { chain: "stellar" });
  if (!route.memo || !route.memoType) throw new Error("Inlet returned no memo for this order.");

  const total = items.reduce((sum, item) => sum + item.price * item.quantity, 0);
  const order: Order = {
    id,
    items,
    currency,
    totalRaw: parseToBaseUnits(String(total), DECIMALS),
    createdAt: new Date().toISOString(),
    walletId: wallet.id,
    address: route.address,
    memoType: route.memoType,
    memo: route.memo,
    payments: [],
  };
  saveOrder(order);
  return order;
}

export function toView(order: Order): OrderView {
  const received = order.payments.reduce((sum, p) => sum + BigInt(p.amountRaw), BigInt(0));
  const due = BigInt(order.totalRaw) - received;
  const show = (raw: bigint) => formatBaseUnits(raw.toString(), DECIMALS);
  return {
    ...order,
    total: show(BigInt(order.totalRaw)),
    received: show(received),
    remaining: show(due > BigInt(0) ? due : BigInt(0)),
    paid: due <= BigInt(0),
  };
}

const RECEIPT_CHECK_MS = 10_000;

/** Adds the receipt once Inlet has published the payment's proof on Stellar. */
export async function withReceipt(order: Order): Promise<Order> {
  const payment = order.payments[0];
  if (!payment || order.receipt || !toView(order).paid) return order;

  const checks = (shared.receiptChecks ??= new Map());
  if (Date.now() - (checks.get(order.id) ?? 0) < RECEIPT_CHECK_MS) return order;
  checks.set(order.id, Date.now());

  try {
    const inlet = client();
    const [transfer, proof] = await Promise.all([
      inlet.transfers.get(payment.transferId),
      inlet.transfers.proof(payment.transferId),
    ]);
    const receipt = receiptHash(transfer, proof);
    if (!receipt) return order;
    checks.delete(order.id);
    // Read again: another payment may have been saved while we waited.
    const updated = { ...(getOrder(order.id) ?? order), receipt };
    saveOrder(updated);
    return updated;
  } catch (err) {
    // 409 until the payment is in a published batch, which takes a few minutes.
    if (!(err instanceof InletApiError && err.status === 409)) console.error("receipt check:", err);
    return order;
  }
}

/** Same format as receiptPath in apps/dashboard/lib/receipt.ts, which reads it. */
function receiptHash(t: Transfer, p: TransferProof): string | null {
  if (!p.customerId || !p.salt || !p.anchorContract) return null;
  const receipt = {
    transfer: {
      amount_raw: t.amountRaw,
      asset_id: t.assetId,
      chain: t.chain,
      event_index: t.eventIndex,
      from_address: t.fromAddress,
      to_address: t.toAddress,
      tx_hash: t.txHash,
    },
    proof: {
      anchorContract: p.anchorContract,
      merkleRoot: p.merkleRoot,
      proofPath: p.proofPath,
      customerId: p.customerId,
      salt: p.salt,
    },
  };
  return `#${Buffer.from(JSON.stringify(receipt)).toString("base64url")}`;
}
