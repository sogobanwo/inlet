import "server-only";
import { mkdirSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import path from "node:path";
import type { Order } from "./types";

// A JSON file is enough for a demo that runs as one process. A real shop would
// use its own database here.
interface Data {
  orders: Record<string, Order>;
  webhook?: { url: string; secret: string };
}

const file = process.env.SHOP_DATA_FILE ?? path.join(process.cwd(), ".data", "shop.json");
const UNPAID_ORDER_LIFETIME_MS = 24 * 60 * 60 * 1000;

// Next bundles each route separately, so module variables aren't shared.
const shared = globalThis as typeof globalThis & { shopData?: Data };

function load(): Data {
  if (shared.shopData) return shared.shopData;
  try {
    shared.shopData = JSON.parse(readFileSync(file, "utf8")) as Data;
  } catch (err) {
    // Only a missing file means a new shop. Anything else would lose orders.
    if ((err as NodeJS.ErrnoException).code !== "ENOENT") throw err;
    shared.shopData = { orders: {} };
  }
  return shared.shopData;
}

/** Writes the change to disk before keeping it, so a failed save changes nothing. */
function save(next: Data) {
  mkdirSync(path.dirname(file), { recursive: true });
  // The file holds the webhook secret, so only this user may read it.
  writeFileSync(`${file}.tmp`, JSON.stringify(next), { mode: 0o600 });
  renameSync(`${file}.tmp`, file);
  shared.shopData = next;
}

export function getOrder(id: string): Order | undefined {
  const { orders } = load();
  return Object.hasOwn(orders, id) ? orders[id] : undefined;
}

export function findOrderByWallet(walletId: string): Order | undefined {
  return Object.values(load().orders).find((o) => o.walletId === walletId);
}

export function saveOrder(order: Order) {
  const data = load();
  const oldest = Date.now() - UNPAID_ORDER_LIFETIME_MS;
  const kept = Object.values(data.orders).filter(
    (o) => o.payments.length > 0 || Date.parse(o.createdAt) > oldest,
  );
  save({ ...data, orders: Object.fromEntries([...kept, order].map((o) => [o.id, o])) });
}

export const getWebhook = () => load().webhook;
export const saveWebhook = (webhook: Data["webhook"]) => save({ ...load(), webhook });
