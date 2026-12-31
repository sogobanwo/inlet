"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { issuers } from "@/lib/currencies";
import type { KiteShape } from "@/lib/products";
import { payWithTestWallet } from "@/lib/pay";
import type { OrderView } from "@/lib/types";
import { Kite } from "./kite";

const POLL_MS = 2000;
const shorten = (s: string) => `${s.slice(0, 6)}…${s.slice(-6)}`;
const explorer = (hash: string) => `https://stellar.expert/explorer/testnet/tx/${hash}`;

export function OrderStatus({ initial }: { initial: OrderView }) {
  const [order, setOrder] = useState(initial);
  const [sentTx, setSentTx] = useState("");
  const [step, setStep] = useState("");
  const [error, setError] = useState("");

  const finished = Boolean(order.receipt);
  useEffect(() => {
    if (finished) return;
    const timer = setInterval(async () => {
      if (document.hidden) return;
      try {
        const res = await fetch(`/shop/api/orders/${initial.id}`, { cache: "no-store" });
        if (res.ok) setOrder((await res.json()) as OrderView);
      } catch {
        // Offline for a moment. The next try will catch up.
      }
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [finished, initial.id]);

  async function pay() {
    setError("");
    try {
      const { address, currency, memo, memoType, remaining: amount } = order;
      setSentTx(await payWithTestWallet({ address, currency, memo, memoType, amount }, setStep));
    } catch (err) {
      console.error(err);
      setError("The payment didn't go through on Stellar's test network. Try again.");
    }
    setStep("");
  }

  const issuer = issuers[order.currency];
  const canUseTestWallet = order.currency !== "EURC";
  const last = order.payments.at(-1);
  // A payment we sent, but the shop hasn't heard about yet.
  const waiting = Boolean(sentTx) && !order.payments.some((p) => p.txHash === sentTx);
  const partly = !order.paid && order.payments.length > 0;
  const txHash = last?.txHash || sentTx;

  return (
    <>
      <section className="overflow-hidden bg-linear-to-b from-sky to-haze">
        <div className="mx-auto grid max-w-6xl grid-cols-1 items-end gap-x-12 px-5 pt-8 md:grid-cols-[1fr_20rem]">
          <div className="min-w-0 pb-10">
            <h1 className="text-5xl leading-none sm:text-6xl" aria-live="polite">
              {order.paid ? "Paid. Up it goes" : waiting ? "Payment sent" : `Pay ${order.remaining} ${order.currency}`}
            </h1>
            <ul className="mt-5 text-lg">
              {order.items.map((i) => (
                <li key={i.id}>{i.quantity} × {i.name}, {i.quantity * i.price} {order.currency}</li>
              ))}
            </ul>
            {partly && <p className="mt-3">{order.received} {order.currency} has arrived. There&apos;s {order.remaining} {order.currency} left to pay.</p>}

            {order.paid ? (
              <p className="mt-5 max-w-lg">
                Inlet confirmed your {order.received} {order.currency}, so the shop marked this order paid.{" "}
                <Link href="/" className="font-medium underline underline-offset-4">Buy another kite</Link>
              </p>
            ) : waiting ? (
              <p className="mt-5 max-w-lg" role="status">
                The shop doesn&apos;t know yet. It&apos;s waiting for Inlet to spot the payment, usually about 15 seconds.
              </p>
            ) : (
              <div className="mt-6 max-w-lg">
                {canUseTestWallet ? (
                  <>
                    <button onClick={pay} disabled={Boolean(step)} className="min-h-12 rounded-full bg-navy px-7 py-2 font-medium text-white hover:bg-grass disabled:opacity-80">
                      {step ? `${step}…` : "Pay with a test wallet"}
                    </button>
                    <p className="mt-2 text-sm">
                      We make the wallet for you and fill it with free test XLM
                      {order.currency !== "XLM" && `, which Stellar swaps to ${order.currency} as it pays`}.
                    </p>
                  </>
                ) : (
                  <p>
                    Nobody swaps test XLM for test {order.currency}, so pay this one from your own testnet wallet.{" "}
                    <A href="https://faucet.circle.com">Get free test {order.currency} from Circle</A>
                  </p>
                )}
                {error && <p role="alert" className="mt-3 font-medium text-red">{error}</p>}
                <details className="mt-5" open={!canUseTestWallet}>
                  <summary className="cursor-pointer font-medium underline underline-offset-4">Pay from your own testnet wallet</summary>
                  <dl className="mt-3 grid grid-cols-1 gap-3 rounded-2xl bg-white p-5">
                    <Detail label="Send exactly" value={`${order.remaining} ${order.currency}`} />
                    {issuer && <Detail label={`${order.currency} issuer`} value={issuer} />}
                    <Detail label="To this address" value={order.address} />
                    <Detail label={`With this memo (type: ${order.memoType})`} value={order.memo} />
                  </dl>
                  <p className="mt-2 text-sm">Include the memo. It&apos;s how Inlet knows the payment is for this order.</p>
                </details>
              </div>
            )}
          </div>
          <div aria-hidden className="mx-auto flex h-72 w-56 flex-col items-center">
            <div className="launch w-44" data-flying={order.paid}>
              <Kite shape={order.items[0].id as KiteShape} />
            </div>
            <span className="launch-line w-px flex-1 bg-navy" data-flying={order.paid} />
          </div>
        </div>
        <div aria-hidden className="h-4 bg-grass" />
      </section>

      <section className="bg-white">
        <div className="mx-auto max-w-3xl px-5 py-14">
          <h2 className="text-3xl sm:text-4xl">What happens behind the counter</h2>
          <p className="mt-2 text-slate">These are the real steps for this order, filled in as they happen.</p>
          <ol className="mt-8">
            <Step n={1} done title="The shop asked Inlet how you should pay">
              <p>Inlet gave this order its own memo, <Code>{order.memo}</Code>, on the shop&apos;s address <Code>{shorten(order.address)}</Code>.</p>
              <p className="mt-2">Your customer ID is <Code>{order.walletId}</Code>. Your receipt will name it, so you can tell the payment was credited to you.</p>
              <Source title="See the shop's code">{`const wallet = await inlet.wallets.create({ label: "Kite order ${order.id.slice(0, 8)}" });
const route = await inlet.depositRoutes.create(wallet.id);

route.address // "${order.address}"
route.memo    // "${order.memo}"
wallet.id     // "${order.walletId}"`}</Source>
            </Step>
            <Step n={2} done={Boolean(txHash)} title={txHash ? "You paid on Stellar" : "You pay on Stellar"}>
              {txHash ? (
                <p>The money went straight to the shop&apos;s address. <A href={explorer(txHash)}>See the payment on Stellar</A></p>
              ) : (
                <p>The money goes straight to the shop&apos;s address. Inlet never holds it.</p>
              )}
            </Step>
            <Step n={3} done={Boolean(last)} title={last ? "Inlet told the shop" : "Inlet tells the shop"}>
              {last ? (
                <>
                  <p>Inlet saw the payment, matched the memo and sent the shop a signed message. The shop checked the signature before trusting it.</p>
                  <Source title="See the message">{JSON.stringify(JSON.parse(last.webhookBody), null, 2)}</Source>
                  <Source title="See the shop's code">{`const event = constructEvent(body, signature, webhookSecret);

if (event.eventType === "tx.confirmed") {
  // Find the order by event.data.walletId. Check event.data.asset, issuer
  // included, then record the payment.
}`}</Source>
                </>
              ) : (
                <p>Inlet watches Stellar for the memo, then sends the shop a signed message called a webhook.</p>
              )}
            </Step>
            <Step n={4} done={order.paid} title={order.paid ? "The shop marked your order paid" : "The shop marks your order paid"}>
              <p>{order.paid ? `${order.received} ${order.currency} received. The order came to ${order.total} ${order.currency}.` : "Only Inlet's message can do this. The payment button on this page can't."}</p>
            </Step>
            <Step n={5} done={finished} title={finished ? "Your receipt is on Stellar" : "Inlet publishes your receipt"} last>
              {finished ? (
                <p>Your browser can check it against Stellar, without trusting the shop or Inlet. <A href={`/receipt${order.receipt}`}>Check your receipt</A></p>
              ) : (
                <p>{order.paid ? "This takes up to about 5 minutes. You can leave this page open." : "Inlet publishes a proof of the payment that anyone with the receipt can check."}</p>
              )}
            </Step>
          </ol>
        </div>
      </section>
    </>
  );
}

function Step({ n, title, done, last, children }: { n: number; title: string; done: boolean; last?: boolean; children: React.ReactNode }) {
  return (
    <li className="grid grid-cols-[2.25rem_1fr] gap-x-4">
      <div className="flex flex-col items-center">
        <span className={`grid size-9 shrink-0 place-items-center rounded-full border-2 font-medium ${done ? "border-grass bg-grass text-white" : "border-slate text-slate"}`}>
          <span aria-hidden>{done ? "✓" : n}</span>
          <span className="sr-only">{done ? "Done" : "Not yet"}</span>
        </span>
        {!last && <span aria-hidden className={`w-0.5 flex-1 ${done ? "bg-grass" : "bg-sky"}`} />}
      </div>
      <div className="min-w-0 pb-9">
        <h3 className="pt-1 text-xl">{title}</h3>
        <div className="mt-1 text-slate">{children}</div>
      </div>
    </li>
  );
}

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-sm text-slate">{label}</dt>
      <dd className="font-mono text-sm break-all select-all">{value}</dd>
    </div>
  );
}

function Source({ title, children }: { title: string; children: string }) {
  return (
    <details className="mt-3">
      <summary className="cursor-pointer font-medium text-navy underline underline-offset-4">{title}</summary>
      <pre tabIndex={0} className="mt-2 overflow-x-auto rounded-xl bg-navy p-4 font-mono text-xs leading-relaxed text-white">{children}</pre>
    </details>
  );
}

const Code = ({ children }: { children: string }) => <code className="font-mono text-sm break-all text-navy">{children}</code>;
const A = ({ href, children }: { href: string; children: React.ReactNode }) => (
  <a href={href} className="font-medium text-navy underline underline-offset-4">{children}</a>
);
