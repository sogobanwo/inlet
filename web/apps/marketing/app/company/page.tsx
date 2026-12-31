import type { Metadata } from "next";
import { ButtonLink, Container, Eyebrow } from "@/components/ui/primitives";
import { Reveal } from "@/components/ui/reveal";
import { cta, repoUrl } from "@/content/site";

export const metadata: Metadata = {
  title: "Company",
  description:
    "Inlet exists so that any business can accept on-chain deposits and hand its finance team a record that verifies itself.",
};

const values = [
  {
    title: "Precise",
    body: "Every state is explicit; nothing settles on a guess.",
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
          Deposits you can verify, built for people who reconcile ledgers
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

      <section id="contact" className="scroll-mt-24 border-t border-hair bg-surface">
        <Container className="py-16">
          <Reveal>
            <h2 className="mb-3.5 font-display text-[clamp(1.75rem,3.5vw,2.5rem)] tracking-[-0.015em] text-ink">
              Get in touch
            </h2>
            <p className="mb-6 max-w-[38em] text-base leading-[1.65] text-muted">
              Inlet is open source and runs on Stellar testnet today. Try the demo, read the code,
              or open an issue on GitHub with a question or an idea.
            </p>
            <div className="flex flex-wrap gap-3">
              <ButtonLink href={`${repoUrl}/issues`}>Open an issue on GitHub ↗</ButtonLink>
              <ButtonLink href={cta.primary.href} variant="secondary">
                {cta.primary.label}
              </ButtonLink>
            </div>
          </Reveal>
        </Container>
      </section>
    </>
  );
}
