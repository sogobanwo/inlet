import { InletWordmark } from "@inlet/brand";
import { SiteLink } from "@/components/ui/primitives";
import { footerCols, footerTagline, siteDescription } from "@/content/site";

export function Footer() {
  return (
    <footer className="relative z-[1] border-t border-hair bg-surface">
      <div className="mx-auto grid max-w-[1200px] grid-cols-1 gap-8 px-6 pb-8 pt-14 sm:grid-cols-2 lg:grid-cols-[1.4fr_1fr_1fr_1fr]">
        <div>
          <InletWordmark size={30} style={{ marginBottom: 14 }} />
          <p className="mb-4 max-w-[26em] text-sm leading-relaxed text-muted">
            {siteDescription}
          </p>
          <div className="inline-flex items-center gap-2 text-[0.8125rem] text-muted">
            <span
              className="h-[7px] w-[7px] rounded-full bg-ok"
              style={{ animation: "inlet-glow 2s ease-in-out infinite" }}
            />
            Live on Stellar testnet
          </div>
        </div>
        {footerCols.map((col) => (
          <div key={col.title}>
            <div className="eyebrow mb-3.5 text-muted">{col.title}</div>
            <div className="flex flex-col gap-2.5">
              {col.links.map((link) => (
                <SiteLink
                  key={link.label}
                  href={link.href}
                  className="text-sm text-ink transition-colors hover:text-primary"
                >
                  {link.label}
                </SiteLink>
              ))}
            </div>
          </div>
        ))}
      </div>
      <div className="mx-auto flex max-w-[1200px] flex-wrap justify-between gap-3 border-t border-hair px-6 py-5 text-[0.8125rem] text-muted">
        <span>© 2026 Inlet. Open source under MIT.</span>
        <span className="font-mono">{footerTagline}</span>
      </div>
    </footer>
  );
}
