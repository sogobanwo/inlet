import { Eyebrow } from "@/components/ui/primitives";

export interface LegalSection {
  title: string;
  body: string;
}

export function LegalPage({ title, updated, intro, sections }: { title: string; updated: string; intro: string; sections: LegalSection[] }) {
  return (
    <section className="mx-auto max-w-[760px] px-6 pb-[88px] pt-[72px]">
      <Eyebrow className="mb-3.5">Legal</Eyebrow>
      <h1 className="mb-2.5 font-display text-[clamp(2.25rem,5vw,3.25rem)] leading-[1.06] tracking-[-0.02em] text-ink">
        {title}
      </h1>
      <div className="mb-8 border-b border-hair pb-6 font-mono text-[0.8125rem] text-muted">Last updated · {updated}</div>
      <p className="mb-4 text-[0.9375rem] leading-[1.7] text-muted">{intro}</p>
      {sections.map((section) => (
        <div key={section.title}>
          <h2 className="mb-3 mt-9 text-xl font-semibold tracking-[-0.01em] text-ink">{section.title}</h2>
          <p className="mb-4 text-[0.9375rem] leading-[1.7] text-muted">{section.body}</p>
        </div>
      ))}
    </section>
  );
}
