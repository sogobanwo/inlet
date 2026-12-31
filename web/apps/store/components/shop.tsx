"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { type Currency, currencies } from "@/lib/currencies";
import { MAX_QUANTITY, products } from "@/lib/products";
import { Kite } from "./kite";

// How high each kite flies: the length of its line, in pixels.
const lines = ["h-28", "h-14", "h-20", "h-12", "h-24", "h-16"];

export function Shop() {
  const router = useRouter();
  const [basket, setBasket] = useState<Record<string, number>>({});
  const [currency, setCurrency] = useState<Currency>("XLM");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const count = Object.values(basket).reduce((a, b) => a + b, 0);
  const total = products.reduce((sum, p) => sum + p.price * (basket[p.id] ?? 0), 0);
  const change = (id: string, by: number) =>
    setBasket((b) => ({ ...b, [id]: Math.max(0, Math.min(MAX_QUANTITY, (b[id] ?? 0) + by)) }));

  async function checkOut() {
    setBusy(true);
    setError("");
    try {
      const res = await fetch("/shop/api/orders", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ basket, currency }),
      });
      const body = (await res.json()) as { id?: string; error?: string };
      if (!res.ok || !body.id) throw new Error(body.error);
      router.push(`/order/${body.id}`);
    } catch (err) {
      setError((err instanceof Error && err.message) || "Couldn't reach the shop. Check your connection and try again.");
      setBusy(false);
    }
  }

  return (
    <>
      <section className="bg-linear-to-b from-sky to-haze">
        <div className="mx-auto max-w-6xl px-5 pt-8 pb-16">
          <h1 className="max-w-2xl text-5xl leading-none sm:text-7xl">Pick a kite, pay with Stellar</h1>
          <p className="mt-5 max-w-lg text-lg">
            Buy one with test money and watch how Inlet tells the shop you&apos;ve paid. It takes about a minute.
          </p>
          <fieldset className="mt-7">
            <legend className="mb-2 font-medium">Pay with</legend>
            <div className="flex flex-wrap gap-2">
              {currencies.map((c) => (
                <label key={c} className="cursor-pointer rounded-full border-2 border-navy px-5 py-2 font-medium has-checked:bg-navy has-checked:text-white has-focus-visible:outline-2 has-focus-visible:outline-offset-2">
                  <input type="radio" name="currency" value={c} checked={currency === c} onChange={() => setCurrency(c)} className="sr-only" />
                  Test {c}
                </label>
              ))}
            </div>
          </fieldset>
          <ul className="mt-12 grid grid-cols-2 gap-x-5 gap-y-14 lg:grid-cols-3">
            {products.map((p, i) => (
              <li key={p.id} className="flex min-w-0 flex-col justify-end">
                <Kite shape={p.id} className="mx-auto w-full max-w-44" />
                <span aria-hidden className={`mx-auto w-px bg-navy ${lines[i]}`} />
                <div className="flex flex-col rounded-2xl bg-white p-4 sm:min-h-44 sm:p-5">
                  <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                    <h2 className="text-xl sm:text-2xl">{p.name}</h2>
                    <span className="font-medium">{p.price} {currency}</span>
                  </div>
                  <p className="mt-1 mb-4 text-sm text-slate sm:text-base">{p.about}</p>
                  {basket[p.id] ? (
                    <div className="mt-auto flex h-11 items-center justify-between rounded-full border-2 border-navy">
                      <button className="h-full w-11 text-xl" aria-label={`Remove one ${p.name}`} onClick={() => change(p.id, -1)}>−</button>
                      <span className="font-medium" aria-live="polite">{basket[p.id]}<span className="sr-only"> {p.name} in basket</span></span>
                      <button className="h-full w-11 text-xl disabled:opacity-30" disabled={basket[p.id] >= MAX_QUANTITY} aria-label={`Add one more ${p.name}`} onClick={() => change(p.id, 1)}>+</button>
                    </div>
                  ) : (
                    <button className="mt-auto h-11 rounded-full border-2 border-navy font-medium hover:bg-navy hover:text-white" onClick={() => change(p.id, 1)}>
                      Add<span className="hidden sm:inline"> to basket</span><span className="sr-only">: {p.name}</span>
                    </button>
                  )}
                </div>
              </li>
            ))}
          </ul>
        </div>
      </section>

      {count > 0 && (
        <section aria-label="Basket" className="sticky bottom-0 bg-grass text-white">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-6 gap-y-2 px-5 py-4">
            <p className="text-lg">
              {count} {count === 1 ? "kite" : "kites"}, <strong>{total} {currency}</strong>
            </p>
            <button onClick={checkOut} disabled={busy} className="h-12 rounded-full bg-sun px-7 font-medium text-navy hover:bg-white disabled:opacity-70">
              {busy ? "Making your order…" : "Check out"}
            </button>
            {error && <p role="alert" className="w-full">{error}</p>}
          </div>
        </section>
      )}
    </>
  );
}
