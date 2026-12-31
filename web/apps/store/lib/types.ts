import type { Currency } from "./currencies";

export interface OrderItem {
  id: string;
  name: string;
  quantity: number;
  price: number;
}

/** A payment Inlet told the shop about. */
export interface Payment {
  transferId: string;
  txHash: string;
  amountRaw: string;
  receivedAt: string;
  /** The webhook body, exactly as it arrived. */
  webhookBody: string;
}

export interface Order {
  id: string;
  items: OrderItem[];
  currency: Currency;
  /** In base units, the smallest part of the currency. */
  totalRaw: string;
  createdAt: string;
  walletId: string;
  address: string;
  memoType: string;
  memo: string;
  payments: Payment[];
  /** The part of the receipt link after "/receipt". */
  receipt?: string;
}

/** What the order page shows. */
export interface OrderView extends Order {
  total: string;
  received: string;
  /** "0" once the order is paid. */
  remaining: string;
  paid: boolean;
}
