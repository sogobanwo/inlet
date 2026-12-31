import type { Metadata } from "next";
import { ButtonLink, Container, Eyebrow } from "@/components/ui/primitives";
import { Reveal } from "@/components/ui/reveal";
import { cn } from "@/lib/utils";

export const metadata: Metadata = {
  title: "Security & proofs",
  description:
    "Every settled transfer is committed to a Merkle tree, and the proof verifies independently with the open SDK.",
};

const trustCards = [
  {
    icon: "◈",
    title: "Keys stored as hashes",
    body: "API keys are persisted only as SHA-256 hashes. A database leak never yields a usable credential. The plaintext key exists once, at creation.",
  },
  {
    icon: "⊟",
    title: "Least-privilege roles",
    body: "Every database role is scoped to exactly what it needs. Ingestion, settlement, and read paths cannot reach beyond their mandate.",
  },
  {
    icon: "⇥",
    title: "Separate staff auth",
    body: "The staff console authenticates on its own surface, isolated from customer API auth. Blast radius stays contained.",
  },
  {
    icon: "◉",
    title: "Atomic ingestion",
    body: "A block is processed in full or not at all. No partial writes, no double counting, no reconciliation debt accruing silently.",
  },
  {
    icon: "◆",
    title: "Verifiable settlement",
    body: "Every settled transfer ships with a Merkle proof. Your finance team verifies independently, offline, with open code.",
  },
  {
    icon: "↺",
    title: "Replay-protected webhooks",
    body: "Timestamped HMAC-SHA256 signatures reject replays. At-least-once delivery with backoff, verified in one SDK call.",
  },
];

function TreeNode({ label, active }: { label: string; active?: boolean }) {
  return (
    <div
      className={cn(
        "flex-none rounded-[9px] border px-3.5 py-2.5 font-mono text-xs",
        active
          ? "border-accent bg-[var(--primary-soft)] text-primary shadow-[0_0_0_1px_var(--accent)]"
          : "border-hair bg-surface text-muted",
      )}
    >
      {label}
    </div>
  );
}

function MerkleDiagram() {
  return (
    <div className="overflow-x-auto rounded-2xl border border-hair bg-surface p-10">
      <div className="eyebrow mb-7 text-muted">Merkle settlement proof · leaf → path → root</div>
      <div className="flex min-w-[640px] flex-col items-center gap-[22px]">
        <div className="flex items-center gap-2.5">
          <TreeNode label="root  9f2a…7c1d" active />
          <span className="font-mono text-[0.8125rem] text-ok">✓ verified</span>
        </div>
        <svg width="360" height="30" className="overflow-visible">
          <line x1="180" y1="0" x2="96" y2="30" stroke="var(--accent)" strokeWidth="1.5" />
          <line x1="180" y1="0" x2="264" y2="30" stroke="var(--hair)" strokeWidth="1.5" />
        </svg>
        <div className="flex gap-[120px]">
          <TreeNode label="h(0,1)  branch" active />
          <TreeNode label="h(2,3)  sibling" />
        </div>
        <svg width="560" height="30" className="overflow-visible">
          <line x1="140" y1="0" x2="70" y2="30" stroke="var(--accent)" strokeWidth="1.5" />
          <line x1="140" y1="0" x2="210" y2="30" stroke="var(--hair)" strokeWidth="1.5" />
          <line x1="420" y1="0" x2="350" y2="30" stroke="var(--hair)" strokeWidth="1.5" />
          <line x1="420" y1="0" x2="490" y2="30" stroke="var(--hair)" strokeWidth="1.5" />
        </svg>
        <div className="flex gap-7">
          <TreeNode label="leaf  txn_9f2a41" active />
          <TreeNode label="h(txn_7b0c88)" />
          <TreeNode label="h(txn_2de510)" />
          <TreeNode label="h(txn_51aa02)" />
        </div>
      </div>
      <div className="mt-7 max-w-[60em] text-sm leading-relaxed text-muted">
        The highlighted path, <span className="font-mono text-primary">leaf → branch → root</span>,
        is all the SDK needs to prove that{" "}
        <span className="font-mono text-ink">txn_9f2a41</span> is included in a settlement, without
        revealing or trusting anyone else&apos;s transfers.
      </div>
    </div>
  );
}

export default function SecurityPage() {
  return (
    <>
      <Container className="pb-10 pt-20">
        <Eyebrow className="mb-3.5">Security & proofs</Eyebrow>
        <h1 className="mb-[18px] max-w-[15em] font-display text-[clamp(2.5rem,5.5vw,4rem)] leading-[1.04] tracking-[-0.02em] text-ink">
          Don&apos;t trust your ledger. Verify it.
        </h1>
        <p className="max-w-[40em] text-[1.0625rem] leading-relaxed text-muted">
          Inlet&apos;s flagship guarantee is cryptographic: every settled transfer is committed to a
          Merkle tree whose root is published to a Soroban contract. Anyone can check a proof with the
          contract or the open SDK. Inlet runs on testnet and has not been audited yet, so it is not
          ready for real funds.
        </p>
      </Container>

      <Container className="pb-16 pt-6">
        <Reveal>
          <MerkleDiagram />
        </Reveal>
      </Container>

      <section className="border-t border-hair bg-surface">
        <Container className="py-16">
          <h2 className="mb-7 font-display text-[clamp(1.75rem,3.5vw,2.5rem)] tracking-[-0.015em] text-ink">
            Hardened by default
          </h2>
          <Reveal selector="[data-card]" className="grid gap-4 sm:grid-cols-2 nav:grid-cols-3">
            {trustCards.map((card) => (
              <div key={card.title} data-card className="rounded-xl border border-hair bg-surface p-6">
                <div className="mb-4 flex h-[42px] w-[42px] items-center justify-center rounded-[11px] bg-[var(--primary-soft)] text-[1.1rem] text-primary">
                  {card.icon}
                </div>
                <h3 className="mb-2 text-[1.0625rem] font-semibold tracking-[-0.01em] text-ink">
                  {card.title}
                </h3>
                <p className="body-text text-muted">{card.body}</p>
              </div>
            ))}
          </Reveal>
        </Container>
      </section>

      <Container className="pb-20 pt-16">
        <Reveal>
          <div className="rounded-2xl border border-hair bg-surface p-10 text-center">
            <div className="mb-3 font-mono text-[0.8125rem] text-ok">
              verifyProof(leaf, path, root) === true
            </div>
            <h2 className="mb-5 font-display text-[clamp(1.5rem,3vw,2.25rem)] tracking-[-0.01em] text-ink">
              Re-run the math yourself
            </h2>
            <ButtonLink href="/developers">See the code →</ButtonLink>
          </div>
        </Reveal>
      </Container>
    </>
  );
}
