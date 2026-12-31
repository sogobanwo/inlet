import { ButtonLink, Container } from "@/components/ui/primitives";
import { cta } from "@/content/site";
import { hero, pipelineStages } from "@/content/home";

export function Hero() {
  return (
    <Container className="grid items-center gap-14 pb-16 pt-16 nav:grid-cols-[1.05fr_0.95fr] nav:pt-[88px]">
      <div>
        <div
          data-rise
          className="mb-[26px] inline-flex items-center gap-2 rounded-full border border-hair bg-surface px-3 py-1.5 text-xs uppercase tracking-[0.04em] text-muted"
        >
          <span className="h-1.5 w-1.5 rounded-full bg-accent" />
          {hero.eyebrow}
        </div>
        <h1 data-rise className="display-xl mb-[22px] text-ink" style={{ animationDelay: "0.06s" }}>
          Deposits, detected.
          <br />
          Records, <span className="italic text-primary">proven.</span>
        </h1>
        <p
          data-rise
          className="mb-8 max-w-[33em] text-[1.0625rem] leading-relaxed text-muted"
          style={{ animationDelay: "0.12s" }}
        >
          {hero.lede}
        </p>
        <div data-rise className="flex flex-wrap gap-3" style={{ animationDelay: "0.18s" }}>
          <ButtonLink href={cta.primary.href}>{cta.primary.label}</ButtonLink>
          <ButtonLink href={cta.demo.href} variant="secondary">
            {cta.demo.label}
          </ButtonLink>
          <ButtonLink href={cta.shop.href} variant="secondary">
            {cta.shop.label}
          </ButtonLink>
        </div>
      </div>
      <PipelineCard />
    </Container>
  );
}

function PipelineCard() {
  return (
    <div data-rise className="glass-panel relative rounded-2xl p-[22px]" style={{ animationDelay: "0.2s" }}>
      <div className="mb-[18px] flex items-center justify-between">
        <span className="text-xs uppercase tracking-[0.04em] text-muted">
          A real testnet deposit
        </span>
        <span className="inline-flex items-center gap-1.5 text-xs text-muted">
          <span
            className="h-[7px] w-[7px] rounded-full bg-ok"
            style={{ animation: "inlet-glow 2s ease-in-out infinite" }}
          />
          proven
        </span>
      </div>
      <div className="relative flex flex-col gap-2.5">
        <div className="absolute bottom-2 left-[26px] top-2 z-0 w-[2px] bg-hair" />
        {pipelineStages.map((stage) => (
          <div
            key={stage.n}
            className="relative z-[1] flex items-start gap-3.5 rounded-[11px] border border-hair bg-surface px-3.5 py-3"
            style={{ animation: "inlet-stage 8s ease-in-out infinite", animationDelay: stage.delay }}
          >
            <div className="flex h-[26px] w-[26px] flex-none items-center justify-center rounded-lg bg-[var(--primary-soft)] text-[0.8125rem] font-semibold text-primary">
              {stage.n}
            </div>
            <div className="min-w-0 flex-1">
              <div className="mb-[3px] text-xs uppercase tracking-[0.04em] text-muted">
                {stage.label}
              </div>
              <div className="overflow-hidden text-ellipsis whitespace-nowrap font-mono text-[0.8125rem] font-medium tabular-nums text-ink">
                {stage.value}
              </div>
            </div>
          </div>
        ))}
        <div
          className="absolute left-[21.5px] z-[2] h-2.5 w-2.5 rounded-full bg-accent"
          style={{
            boxShadow: "0 0 12px 2px var(--glow-camel)",
            animation: "inlet-dot 8s cubic-bezier(0.5,0,0.5,1) infinite",
          }}
        />
      </div>
    </div>
  );
}
