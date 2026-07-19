import type { Metadata } from "next";
import Link from "next/link";
import { Container, Eyebrow } from "@/components/ui/primitives";
import { Reveal } from "@/components/ui/reveal";
import { cn } from "@/lib/utils";
import { faqs, header, tiers } from "@/content/pricing";

export const metadata: Metadata = {
  title: "Pricing",
  description: header.lede,
};

export default function PricingPage() {
  return (
    <>
      <Container className="pb-10 pt-20 text-center">
        <Eyebrow className="mb-3.5">Pricing</Eyebrow>
        <h1 className="mx-auto mb-[18px] max-w-[14em] font-display text-[clamp(2.5rem,5.5vw,4rem)] leading-[1.04] tracking-[-0.02em] text-ink">
          {header.title}
        </h1>
        <p className="mx-auto max-w-[34em] text-[1.0625rem] leading-relaxed text-muted">
          {header.lede}
        </p>
      </Container>

      <div className="mx-auto max-w-[1100px] px-6 pb-16 pt-6">
        <Reveal selector="[data-tier]" className="grid items-start gap-5 nav:grid-cols-3">
          {tiers.map((tier) => (
            <div
              key={tier.name}
              data-tier
              className={cn(
                "relative flex flex-col gap-[18px] rounded-2xl bg-surface p-7",
                tier.featured
                  ? "border border-primary shadow-[0_0_0_1px_var(--primary),0_24px_60px_-34px_rgba(29,63,175,0.4)]"
                  : "border border-hair",
              )}
            >
              {tier.featured && (
                <div className="absolute -top-[11px] left-7 rounded-full bg-primary px-2.5 py-[3px] text-[0.6875rem] uppercase tracking-[0.06em] text-primary-ink">
                  Most popular
                </div>
              )}
              <div>
                <div className="mb-1.5 text-lg font-semibold tracking-[-0.01em] text-ink">
                  {tier.name}
                </div>
                <div className="min-h-[2.6em] text-sm text-muted">{tier.description}</div>
              </div>
              <div className="flex items-baseline gap-1.5">
                <span className="font-display text-[2.75rem] leading-none text-ink">
                  {tier.price}
                </span>
                {tier.priceNote && <span className="text-sm text-muted">{tier.priceNote}</span>}
              </div>
              <Link
                href={tier.cta.href}
                className={cn(
                  "rounded-[10px] p-3 text-center text-[0.9375rem] font-medium transition-[filter] hover:brightness-[1.05]",
                  tier.cta.primary
                    ? "bg-primary text-primary-ink"
                    : "border border-line bg-bg text-ink",
                )}
              >
                {tier.cta.label}
              </Link>
              <div className="flex flex-col gap-0.5 border-t border-hair pt-4">
                {tier.features.map((feature) => (
                  <div
                    key={feature}
                    className="flex items-start gap-2.5 py-[5px] text-[0.9375rem] text-ink"
                  >
                    <span className="flex-none text-ok">✓</span>
                    <span>{feature}</span>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </Reveal>
      </div>

      <div className="mx-auto max-w-[760px] px-6 pb-24 pt-10">
        <h2 className="mb-3 text-center font-display text-[clamp(1.75rem,3.5vw,2.5rem)] tracking-[-0.015em] text-ink">
          Questions, answered
        </h2>
        <Reveal className="mt-5">
          {faqs.map((faq) => (
            <details key={faq.q} className="group border-b border-hair py-5">
              <summary className="flex cursor-pointer items-center justify-between gap-4 text-[1.0625rem] font-medium tracking-[-0.01em] text-ink [list-style:none]">
                {faq.q}
                <span className="text-[1.3rem] text-accent transition-transform group-open:rotate-45">
                  +
                </span>
              </summary>
              <p className="mt-3.5 text-[0.9375rem] leading-[1.65] text-muted">{faq.a}</p>
            </details>
          ))}
        </Reveal>
      </div>
    </>
  );
}
