import type { Metadata } from "next";
import { Container, Eyebrow } from "@/components/ui/primitives";
import { Reveal } from "@/components/ui/reveal";
import { EarlyAccessForm } from "@/components/company/early-access-form";

export const metadata: Metadata = {
  title: "Company",
  description:
    "Inlet exists so that any business can accept on-chain deposits and hand its finance team a record that verifies itself.",
};

const values = [
  {
    title: "Precise",
    body: "We reconcile ledgers for a living. Every state is explicit; nothing settles on a guess.",
  },
  {
    title: "Verifiable",
    body: "Trust is not a claim we make. It is a proof we ship, one anyone can re-run.",
  },
  {
    title: "Calm",
    body: "No hype, no rockets. Infrastructure earns confidence by being boring in the ways that matter.",
  },
];

export default function CompanyPage() {
  return (
    <>
      <Container className="pb-10 pt-20">
        <Eyebrow className="mb-3.5">Company</Eyebrow>
        <h1 className="mb-[18px] max-w-[15em] font-display text-[clamp(2.5rem,5.5vw,4rem)] leading-[1.04] tracking-[-0.02em] text-ink">
          Verified wallet infrastructure, built by people who reconcile ledgers
        </h1>
        <p className="max-w-[40em] text-[1.0625rem] leading-relaxed text-muted">
          Money moving on-chain should be as reconcilable as money moving anywhere else, and more
          provable. Inlet exists so that any business can accept on-chain deposits and hand its
          finance team a record that verifies itself.
        </p>
      </Container>

      <Container className="pb-16 pt-6">
        <Reveal selector="[data-card]" className="grid gap-4 nav:grid-cols-3">
          {values.map((value) => (
            <div key={value.title} data-card className="rounded-xl border border-hair bg-surface p-6">
              <h3 className="mb-2 text-[1.0625rem] font-semibold tracking-[-0.01em] text-ink">
                {value.title}
              </h3>
              <p className="body-text text-muted">{value.body}</p>
            </div>
          ))}
        </Reveal>
      </Container>

      <section id="early-access" className="scroll-mt-24 border-t border-hair bg-surface">
        <Container className="grid items-start gap-12 py-16 nav:grid-cols-2">
          <Reveal>
            <h2 className="mb-3.5 font-display text-[clamp(1.75rem,3.5vw,2.5rem)] tracking-[-0.015em] text-ink">
              Request early access
            </h2>
            <p className="mb-3 text-base leading-[1.65] text-muted">
              We are onboarding design partners across exchanges, fintechs, PSPs, and remittance
              apps. Tell us what you are building and we will get you into a sandbox.
            </p>
            <div className="font-mono text-[0.8125rem] text-muted">hello@inlet.dev</div>
          </Reveal>
          <Reveal delay={0.1}>
            <EarlyAccessForm />
          </Reveal>
        </Container>
      </section>
    </>
  );
}
