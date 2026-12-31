import type { Metadata } from "next";
import Link from "next/link";
import { Container, Eyebrow } from "@/components/ui/primitives";
import { CodeViewer } from "@/components/ui/code-viewer";
import { Reveal } from "@/components/ui/reveal";
import { codeSamples } from "@/content/code-samples";

export const metadata: Metadata = {
  title: "Developers",
  description:
    "A zero-dependency TypeScript SDK for detecting deposits, routing by memo, and verifying signed webhooks and Merkle proofs offline.",
};

const quickstart = [
  { n: "1", title: "Get inlet-stellar, the SDK (in sdk/)", code: "git clone https://github.com/sogobanwo/inlet" },
  { n: "2", title: "Initialize the client", code: "const inlet = new InletClient({ apiKey, baseUrl });" },
  { n: "3", title: "Create a wallet and route", code: "await inlet.depositRoutes.create(wallet.id)" },
];

const apiSurface = [
  {
    name: "wallets",
    methods: "POST · GET /v1/wallets",
    body: "Wallets that group your deposit routes and transfers.",
  },
  {
    name: "deposit_routes",
    methods: "POST /v1/wallets/:id/deposit-routes",
    body: "Platform-assigned memos that map deposits to accounts.",
  },
  {
    name: "transfers",
    methods: "GET /v1/transfers",
    body: "XLM, USDC and EURC deposits with exact base-unit amounts, the token's issuer, and whether it is verified.",
  },
  {
    name: "proofs",
    methods: "GET /v1/transfers/:id/proof",
    body: "Exportable Merkle proofs, independently verifiable offline.",
  },
];

export default function DevelopersPage() {
  return (
    <>
      <Container className="pb-10 pt-20">
        <Eyebrow className="mb-3.5">Developers</Eyebrow>
        <h1 className="mb-[18px] max-w-[15em] font-display text-[clamp(2.5rem,5.5vw,4rem)] leading-[1.04] tracking-[-0.02em] text-ink">
          Build against a ledger you can verify
        </h1>
        <p className="max-w-[40em] text-[1.0625rem] leading-relaxed text-muted">
          A zero-dependency TypeScript SDK for detecting deposits, routing by memo, and verifying
          signed webhooks and Merkle proofs offline. Exact base-unit amounts throughout, so values
          are never lossy.
        </p>
      </Container>

      <Container className="pb-16 pt-4">
        <div className="grid items-start gap-12 nav:grid-cols-[0.9fr_1.1fr]">
          <Reveal selector="[data-step]" className="flex flex-col gap-6">
            <div className="eyebrow text-muted">Quickstart</div>
            {quickstart.map((step) => (
              <div key={step.n} data-step className="grid grid-cols-[40px_1fr] items-start gap-4">
                <div className="flex h-10 w-10 items-center justify-center rounded-[10px] bg-[var(--primary-soft)] font-semibold text-primary">
                  {step.n}
                </div>
                <div>
                  <div className="mb-2 pt-2 font-semibold text-ink">{step.title}</div>
                  <div className="overflow-x-auto rounded-[9px] bg-code-bg px-3.5 py-3 font-mono text-[0.8125rem] text-code-text">
                    {step.code}
                  </div>
                </div>
              </div>
            ))}
          </Reveal>
          <Reveal delay={0.1}>
            <div className="eyebrow mb-3 text-muted">Common calls</div>
            <CodeViewer samples={codeSamples} />
          </Reveal>
        </div>
      </Container>

      <section id="api" className="scroll-mt-24 border-t border-hair bg-surface">
        <Container className="py-16">
          <h2 className="mb-7 font-display text-[clamp(1.75rem,3.5vw,2.5rem)] tracking-[-0.015em] text-ink">
            API surface
          </h2>
          <Reveal selector="[data-card]" className="grid gap-4 sm:grid-cols-2 nav:grid-cols-4">
            {apiSurface.map((item) => (
              <div
                key={item.name}
                data-card
                className="rounded-xl border border-hair bg-surface p-5 transition-colors hover:border-primary"
              >
                <div className="mb-2.5 font-mono text-[0.9375rem] font-medium text-ink">
                  {item.name}
                </div>
                <div className="mb-2.5 font-mono text-xs text-primary">{item.methods}</div>
                <div className="text-sm leading-[1.55] text-muted">{item.body}</div>
              </div>
            ))}
          </Reveal>
        </Container>
      </section>

      <section id="webhooks" className="scroll-mt-24">
        <Container className="pb-20 pt-16">
          <div className="grid items-center gap-12 nav:grid-cols-2">
            <Reveal>
              <Eyebrow className="mb-3">Webhooks</Eyebrow>
              <h2 className="mb-3.5 font-display text-[clamp(1.75rem,3.5vw,2.5rem)] tracking-[-0.015em] text-ink">
                Verify every signature
              </h2>
              <p className="mb-[18px] text-base leading-[1.65] text-muted">
                Each webhook carries an{" "}
                <span className="font-mono text-[0.9em] text-ink">X-Inlet-Signature</span> header: a
                timestamp and an HMAC-SHA256 over the raw body. The SDK verifies it and rejects
                replays in a single call. No crypto to hand-roll.
              </p>
              <Link
                href="/security"
                className="text-[0.9375rem] font-medium text-primary hover:underline"
              >
                How signatures and proofs work →
              </Link>
            </Reveal>
            <Reveal delay={0.1}>
              <div className="overflow-x-auto rounded-xl border border-hair bg-code-bg p-[18px] font-mono text-[0.8125rem] leading-[1.8] text-code-text">
                <div className="text-code-muted"># request headers</div>
                <div>POST /webhooks/inlet</div>
                <div>
                  <span className="text-code-muted">x-inlet-signature:</span> t=1743021600,
                  v1=8c2f4e9a…
                </div>
                <div>
                  <span className="text-code-muted">content-type:</span> application/json
                </div>
                <div className="h-2.5" />
                <div>
                  {"{ "}
                  <span className="text-code-muted">&quot;event_type&quot;</span>:{" "}
                  <span className="text-[#9ec1ff]">&quot;tx.confirmed&quot;</span>,
                </div>
                <div>
                  {"  "}
                  <span className="text-code-muted">&quot;memo&quot;</span>:{" "}
                  <span className="text-[#d9b38c]">&quot;84210937&quot;</span>,
                </div>
                <div>
                  {"  "}
                  <span className="text-code-muted">&quot;amount_raw&quot;</span>:{" "}
                  <span className="text-[#9ec1ff]">&quot;25000000000&quot;</span>
                  {" }"}
                </div>
              </div>
            </Reveal>
          </div>
        </Container>
      </section>
    </>
  );
}
