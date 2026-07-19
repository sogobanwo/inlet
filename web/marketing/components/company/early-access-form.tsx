"use client";

import { useState } from "react";

const inputStyles =
  "rounded-[10px] border border-line bg-bg px-3.5 py-3 text-[0.9375rem] text-ink outline-none transition-colors placeholder:text-muted/70 focus:border-primary";

/** No backend yet: submissions open a prefilled email to hello@inlet.dev. */
export function EarlyAccessForm() {
  const [email, setEmail] = useState("");
  const [company, setCompany] = useState("");
  const [building, setBuilding] = useState("");

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const body = encodeURIComponent(
      `Work email: ${email}\nCompany: ${company}\n\nWhat we are building:\n${building}`,
    );
    window.location.href = `mailto:hello@inlet.dev?subject=${encodeURIComponent(
      "Early access request",
    )}&body=${body}`;
  };

  return (
    <form
      onSubmit={submit}
      className="flex flex-col gap-4 rounded-[14px] border border-hair bg-bg p-7"
    >
      <label className="flex flex-col gap-1.5">
        <span className="text-xs uppercase tracking-[0.04em] text-muted">Work email</span>
        <input
          type="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          placeholder="you@company.com"
          className={inputStyles}
        />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="text-xs uppercase tracking-[0.04em] text-muted">Company</span>
        <input
          type="text"
          value={company}
          onChange={(e) => setCompany(e.target.value)}
          placeholder="Acme Payments"
          className={inputStyles}
        />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="text-xs uppercase tracking-[0.04em] text-muted">
          What are you building?
        </span>
        <textarea
          rows={3}
          value={building}
          onChange={(e) => setBuilding(e.target.value)}
          placeholder="We settle merchant payouts on Stellar and need…"
          className={`${inputStyles} resize-y`}
        />
      </label>
      <button
        type="submit"
        className="cursor-pointer rounded-[10px] bg-primary p-[13px] text-[0.9375rem] font-semibold text-primary-ink transition-[filter] hover:brightness-[1.08]"
      >
        Request access
      </button>
    </form>
  );
}
