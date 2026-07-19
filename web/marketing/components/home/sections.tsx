import Link from "next/link";
import { InletWordmark } from "@inlet/brand";
import { ButtonLink, Container, Eyebrow, SectionHeading } from "@/components/ui/primitives";
import { CodeViewer } from "@/components/ui/code-viewer";
import { Reveal } from "@/components/ui/reveal";
import { codeSamples } from "@/content/code-samples";
import { cta } from "@/content/site";
import {
  codeSection,
  finalCta,
  howItWorks,
  marqueeItems,
  opsTeaser,
  pillars,
  proofStrip,
  stats,
  testimonial,
} from "@/content/home";

export function ProofStrip() {
  return (
    <section className="border-y border-hair bg-surface">
      <Container className="flex flex-wrap items-center justify-between gap-x-7 gap-y-4 py-5">
        <div className="flex items-center gap-3 text-[0.9375rem] text-ink">
          <span className="text-[1.1rem] text-accent">◆</span>
          {proofStrip.text}
        </div>
        <div className="font-mono text-[0.8125rem] tabular-nums text-muted">
          root <span className="text-primary">{proofStrip.root}</span> · verified{" "}
          <span className="text-ok">✓</span>
        </div>
      </Container>
    </section>
  );
}

export function TrustMarquee() {
  const items = [...marqueeItems, ...marqueeItems];
  return (
    <Container className="pb-2 pt-[34px] text-center">
      <div className="eyebrow mb-5 tracking-[0.14em] text-muted">
        Building with teams across the on-chain economy
      </div>
      <div
        className="overflow-hidden"
        style={{
          maskImage: "linear-gradient(90deg, transparent, #000 12%, #000 88%, transparent)",
          WebkitMaskImage:
            "linear-gradient(90deg, transparent, #000 12%, #000 88%, transparent)",
        }}
      >
        <div
          className="inline-flex gap-14 whitespace-nowrap"
          style={{ animation: "inlet-marquee 26s linear infinite" }}
        >
          {items.map((item, i) => (
            <span
              key={`${item}-${i}`}
              className="text-lg font-semibold tracking-[-0.01em] text-muted opacity-75"
            >
              {item}
            </span>
          ))}
        </div>
      </div>
    </Container>
  );
}

export function Pillars() {
  return (
    <Container className="py-[72px]">
      <Reveal selector="[data-card]" className="grid gap-5 nav:grid-cols-3">
        {pillars.map((pillar) => (
          <div
            key={pillar.eyebrow}
            data-card
            className="rounded-[14px] border border-hair bg-surface p-[26px] transition-colors hover:border-line"
          >
            <div className="mb-[18px] flex h-11 w-11 items-center justify-center rounded-[11px] bg-[var(--primary-soft)] text-primary">
              {pillar.icon}
            </div>
            <Eyebrow className="mb-2">{pillar.eyebrow}</Eyebrow>
            <h3 className="mb-2.5 font-display text-[1.75rem] leading-[1.1] text-ink">
              {pillar.title}
            </h3>
            <p className="body-text text-muted">{pillar.body}</p>
          </div>
        ))}
      </Reveal>
    </Container>
  );
}

export function HowItWorks() {
  return (
    <section className="border-t border-hair bg-surface">
      <Container className="py-[72px]">
        <Reveal>
          <SectionHeading
            eyebrow={howItWorks.eyebrow}
            title={howItWorks.title}
            lede={howItWorks.lede}
            className="mb-10 max-w-[620px]"
          />
        </Reveal>
        <Reveal selector="[data-card]" className="grid gap-3.5 sm:grid-cols-2 nav:grid-cols-5">
          {howItWorks.steps.map((step) => (
            <div
              key={step.n}
              data-card
              className="flex min-h-[190px] flex-col gap-3 rounded-xl border border-hair bg-bg p-[18px] transition-colors hover:border-primary"
            >
              <div className="flex items-center justify-between">
                <span className="font-mono text-[0.8125rem] text-muted">0{step.n}</span>
                <span className="h-2 w-2 rounded-full bg-accent" />
              </div>
              <div className="text-[1.0625rem] font-semibold tracking-[-0.01em] text-ink">
                {step.title}
              </div>
              <div className="flex-1 text-[0.8125rem] leading-[1.55] text-muted">{step.body}</div>
              <div className="overflow-hidden text-ellipsis whitespace-nowrap rounded-md bg-[var(--primary-soft)] px-2 py-[5px] font-mono text-[0.6875rem] text-primary">
                {step.artifact}
              </div>
            </div>
          ))}
        </Reveal>
      </Container>
    </section>
  );
}

export function CodeSection() {
  return (
    <Container className="py-20">
      <div className="grid items-center gap-12 nav:grid-cols-[0.85fr_1.15fr]">
        <Reveal>
          <Eyebrow className="mb-3">{codeSection.eyebrow}</Eyebrow>
          <h2 className="display-lg mb-4 text-ink">{codeSection.title}</h2>
          <p className="mb-6 text-base leading-relaxed text-muted">{codeSection.lede}</p>
          <div className="flex flex-col gap-3">
            {codeSection.points.map((point) => (
              <div key={point} className="flex items-start gap-2.5 text-[0.9375rem] text-ink">
                <span className="flex-none text-ok">✓</span>
                <span>{point}</span>
              </div>
            ))}
          </div>
        </Reveal>
        <Reveal delay={0.1}>
          <CodeViewer samples={codeSamples} />
        </Reveal>
      </div>
    </Container>
  );
}

export function ReliabilityBand() {
  return (
    <section className="border-y border-hair bg-surface">
      <Container className="py-11">
        <Reveal selector="[data-stat]" className="grid gap-5 sm:grid-cols-2 nav:grid-cols-4">
          {stats.map((stat) => (
            <div key={stat.label} data-stat>
              <div className="mb-1.5 font-mono text-[1.75rem] font-medium tracking-[-0.01em] tabular-nums text-primary">
                {stat.value}
              </div>
              <div className="text-sm leading-snug text-muted">{stat.label}</div>
            </div>
          ))}
        </Reveal>
      </Container>
    </section>
  );
}

const queueTone = { warn: "bg-warn", err: "bg-err" } as const;

export function OpsTeaser() {
  return (
    <Container className="py-20">
      <div className="grid items-center gap-12 nav:grid-cols-2">
        <Reveal>
          <Eyebrow className="mb-3">{opsTeaser.eyebrow}</Eyebrow>
          <h2 className="display-lg mb-4 text-ink">{opsTeaser.title}</h2>
          <p className="mb-5 text-base leading-relaxed text-muted">{opsTeaser.body}</p>
          <Link
            href={opsTeaser.link.href}
            className="text-[0.9375rem] font-medium text-primary hover:underline"
          >
            {opsTeaser.link.label}
          </Link>
        </Reveal>
        <Reveal delay={0.1}>
          <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
            <div className="flex items-center justify-between border-b border-hair px-[18px] py-3.5">
              <span className="text-sm font-semibold text-ink">Reconciliation queue</span>
              <span className="font-mono text-xs text-muted">{opsTeaser.queue.length} open</span>
            </div>
            {opsTeaser.queue.map((row) => (
              <div
                key={row.id}
                className="flex items-center gap-3.5 border-b border-hair px-[18px] py-3.5 last:border-b-0"
              >
                <span className={`h-2 w-2 flex-none rounded-full ${queueTone[row.tone]}`} />
                <div className="min-w-0 flex-1">
                  <div className="font-mono text-[0.8125rem] tabular-nums text-ink">{row.id}</div>
                  <div className="text-xs text-muted">{row.reason}</div>
                </div>
                <div className="font-mono text-[0.8125rem] font-medium tabular-nums text-ink">
                  {row.amount}
                </div>
              </div>
            ))}
          </div>
        </Reveal>
      </div>
    </Container>
  );
}

export function Testimonial() {
  return (
    <Container className="pb-20 pt-2">
      <Reveal>
        <figure className="m-0 rounded-2xl border border-hair bg-surface p-11 text-center">
          <blockquote className="m-0 mb-6 font-display text-[clamp(1.5rem,3vw,2.25rem)] leading-[1.28] tracking-[-0.01em] text-ink">
            “{testimonial.quote}”
          </blockquote>
          <figcaption className="inline-flex items-center gap-3 text-[0.9375rem] text-muted">
            <span className="h-9 w-9 rounded-full bg-[var(--primary-soft)]" />
            <span>
              <b className="font-semibold text-ink">{testimonial.attribution}</b> ·{" "}
              {testimonial.detail}
            </span>
          </figcaption>
        </figure>
      </Reveal>
    </Container>
  );
}

export function FinalCta() {
  return (
    <section className="px-6 pb-[88px]">
      <Reveal className="mx-auto max-w-[1200px]">
        <div className="relative overflow-hidden rounded-[22px] px-6 py-[72px] text-center sm:px-12" style={{ background: "var(--cta-bg)" }}>
          <div
            aria-hidden
            className="pointer-events-none absolute inset-0"
            style={{
              background:
                "radial-gradient(50% 80% at 20% 0%, rgba(63,111,209,0.35) 0%, transparent 60%), radial-gradient(40% 70% at 85% 100%, rgba(199,154,104,0.28) 0%, transparent 60%)",
            }}
          />
          <div className="relative">
            <InletWordmark size={34} color="#f4efe6" style={{ marginBottom: 22 }} />
            <h2 className="mb-3.5 font-display text-[clamp(2rem,4.5vw,3.25rem)] leading-[1.06] tracking-[-0.015em] text-[#f4efe6]">
              {finalCta.title}
            </h2>
            <p className="mx-auto mb-[30px] max-w-[34em] text-[1.0625rem] leading-relaxed text-[rgba(244,239,230,0.75)]">
              {finalCta.lede}
            </p>
            <div className="flex flex-wrap justify-center gap-3">
              <ButtonLink href={cta.primary.href} variant="bone" className="rounded-[11px] px-[26px] py-3.5">
                {cta.primary.label}
              </ButtonLink>
              <ButtonLink
                href={cta.secondary.href}
                variant="outline-bone"
                className="rounded-[11px] px-[26px] py-3.5"
              >
                {cta.secondary.label} →
              </ButtonLink>
            </div>
          </div>
        </div>
      </Reveal>
    </section>
  );
}
