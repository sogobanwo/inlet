import type { Metadata } from "next";
import { Eyebrow } from "@/components/ui/primitives";

export const metadata: Metadata = {
  title: "Privacy policy",
  description: "A plain-language summary of how Inlet handles data.",
};

const sections = [
  {
    title: "What we collect",
    body: "Account and contact details you provide, integration configuration such as wallets and deposit routes, and operational metadata about the transfers Inlet detects on your behalf. We do not collect end-user personal data beyond the on-chain values required to attribute a deposit.",
  },
  {
    title: "How keys are stored",
    body: "API keys are persisted only as SHA-256 hashes. The plaintext key is shown once, at creation, and never stored. A breach of our datastore does not expose a usable credential.",
  },
  {
    title: "Who can access what",
    body: "Database roles are least-privilege and scoped to a single responsibility. Staff authentication is isolated from customer API authentication on a separate surface.",
  },
  {
    title: "Retention",
    body: "Operational records are retained while the demo is running. Proofs published to Stellar are public and permanent, but they contain only a fingerprint, not who was credited.",
  },
  {
    title: "Contact",
    body: "Questions about this policy? Open an issue at github.com/sogobanwo/inlet. Issues are public, so leave out anything private.",
  },
];

export default function PrivacyPage() {
  return (
    <section className="mx-auto max-w-[760px] px-6 pb-[88px] pt-[72px]">
      <Eyebrow className="mb-3.5">Legal</Eyebrow>
      <h1 className="mb-2.5 font-display text-[clamp(2.25rem,5vw,3.25rem)] leading-[1.06] tracking-[-0.02em] text-ink">
        Privacy policy
      </h1>
      <div className="mb-8 border-b border-hair pb-6 font-mono text-[0.8125rem] text-muted">
        Last updated · 2026-12-31
      </div>
      <p className="mb-4 text-[0.9375rem] leading-[1.7] text-muted">
        This is a plain-language summary of how Inlet handles data. It is written to be read, not to
        be survived. Inlet runs on a test network, and everything in the shared demo account is visible to every visitor.
      </p>
      {sections.map((section) => (
        <div key={section.title}>
          <h2 className="mb-3 mt-9 text-xl font-semibold tracking-[-0.01em] text-ink">
            {section.title}
          </h2>
          <p className="mb-4 text-[0.9375rem] leading-[1.7] text-muted">{section.body}</p>
        </div>
      ))}
    </section>
  );
}
