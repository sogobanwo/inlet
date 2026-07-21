import type { Metadata } from "next";
import { PageHeader } from "@/components/ui/kit";

export const metadata: Metadata = { title: "System states" };

const cards = [
  {
    status: "status: 404 · route unresolved",
    heading: "Page not found",
    body: "This view does not exist, or your role cannot reach it.",
    cta: "Back to overview",
  },
  {
    status: "status: 500 · internal error",
    heading: "Something went wrong",
    body: "An error occurred on our side. The pipeline and audit trail are unaffected.",
    cta: "Retry",
  },
  {
    status: "role: analyst · required: platform",
    heading: "You do not have access to this view",
    body: "Your role does not include this area. Ask an admin if you need access, the request is audited.",
    cta: "Back to overview",
  },
];

export default function StatesPage() {
  return (
    <>
      <PageHeader
        title="System states"
        sub="Reference: 404, error, session-expired, and permission-denied. In production these render in place."
      />

      {cards.map((c) => (
        <div key={c.heading} className="rounded-[14px] border border-hair bg-surface p-10 text-center">
          <div className="mb-4 font-mono text-[0.8125rem] text-muted">{c.status}</div>
          <div className="mb-2.5 font-display text-[1.75rem] tracking-[-0.015em] text-ink">
            {c.heading}
          </div>
          <div className="mx-auto mb-[22px] max-w-[30em] text-[0.9375rem] leading-relaxed text-muted">
            {c.body}
          </div>
          <button
            type="button"
            className="cursor-pointer rounded-[9px] border border-line bg-bg px-3.5 py-[9px] text-sm font-medium text-ink"
          >
            {c.cta}
          </button>
        </div>
      ))}

      <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
        <div className="border-b border-hair px-[18px] py-3.5 text-sm font-semibold text-ink">
          Session-expired modal
        </div>
        <div className="relative h-80 overflow-hidden bg-bg">
          <div className="absolute inset-0 bg-[rgba(10,11,15,0.55)]" />
          <div className="absolute left-1/2 top-1/2 w-[380px] max-w-[90%] -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-line bg-bg p-[26px] text-center shadow-[0_30px_80px_-30px_rgba(0,0,0,0.6)]">
            <div className="mb-3 font-mono text-xs text-muted">session expired</div>
            <div className="mb-2 text-lg font-semibold text-ink">Your staff session ended</div>
            <div className="mb-5 text-sm leading-normal text-muted">
              Staff sessions are short by design. Re-authenticate to continue.
            </div>
            <button
              type="button"
              className="w-full cursor-pointer rounded-[10px] border-none bg-primary p-3 text-[0.9375rem] font-semibold text-primary-ink"
            >
              Sign in again
            </button>
          </div>
        </div>
      </div>
    </>
  );
}
