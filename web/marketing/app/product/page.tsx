import type { Metadata } from "next";
import { Container, Eyebrow, KvCard } from "@/components/ui/primitives";
import { Reveal } from "@/components/ui/reveal";
import { header, stages } from "@/content/product";

export const metadata: Metadata = {
  title: "Product",
  description: header.lede,
};

export default function ProductPage() {
  return (
    <>
      <Container className="pb-10 pt-20">
        <Eyebrow className="mb-3.5">{header.eyebrow}</Eyebrow>
        <h1 className="mb-[18px] max-w-[15em] font-display text-[clamp(2.5rem,5.5vw,4rem)] leading-[1.04] tracking-[-0.02em] text-ink">
          {header.title}
        </h1>
        <p className="max-w-[40em] text-[1.0625rem] leading-relaxed text-muted">{header.lede}</p>
      </Container>
      <Container className="pb-[72px] pt-6">
        {stages.map((stage, i) => (
          <Reveal key={stage.id}>
            <div
              id={stage.id}
              className="grid scroll-mt-24 items-center gap-11 border-t border-hair py-11 nav:grid-cols-2"
            >
              <div className={i % 2 === 1 ? "nav:order-2" : undefined}>
                <div className="mb-4 inline-flex items-center gap-2.5">
                  <span className="rounded-[7px] bg-[var(--primary-soft)] px-2.5 py-1 font-mono text-sm text-primary">
                    stage {stage.n}
                  </span>
                  <span className="h-2 w-2 rounded-full bg-accent" />
                </div>
                <h2 className="mb-3 font-display text-[clamp(1.75rem,3vw,2.5rem)] leading-[1.1] tracking-[-0.015em] text-ink">
                  {stage.title}
                </h2>
                <p className="text-base leading-[1.65] text-muted">{stage.body}</p>
              </div>
              <div className={i % 2 === 1 ? "nav:order-1" : undefined}>
                <KvCard title={stage.artifact.title} rows={stage.artifact.rows} />
              </div>
            </div>
          </Reveal>
        ))}
      </Container>
    </>
  );
}
