import { ButtonLink } from "@/components/ui/primitives";

export default function NotFound() {
  return (
    <section className="mx-auto max-w-[640px] px-6 pb-[140px] pt-[120px] text-center">
      <div className="mb-6 font-mono text-[0.8125rem] text-muted">
        status: 404 · route unresolved
      </div>
      <div className="mb-2 font-display text-[clamp(4rem,14vw,8rem)] leading-[0.9] tracking-[-0.03em] text-primary">
        404
      </div>
      <h1 className="mb-3.5 font-display text-[clamp(1.75rem,4vw,2.5rem)] tracking-[-0.015em] text-ink">
        No route matched this memo
      </h1>
      <p className="mx-auto mb-[30px] max-w-[30em] text-[1.0625rem] leading-relaxed text-muted">
        This one went to the ops queue. The page you were after doesn&apos;t exist, or the deposit
        for it hasn&apos;t settled yet.
      </p>
      <div className="flex flex-wrap justify-center gap-3">
        <ButtonLink href="/">Back home</ButtonLink>
        <ButtonLink href="/developers" variant="secondary">
          For developers →
        </ButtonLink>
      </div>
    </section>
  );
}
