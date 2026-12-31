"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { InletWordmark } from "@inlet/brand";
import { useEnv } from "@/components/providers/env-provider";
import { CopyButton } from "@/components/ui/copy-button";
import { Field, inputClass } from "@/components/ui/kit";
import { PipelineCard } from "@/components/shared/pipeline-card";
import { generated } from "@/lib/data";
import { cn } from "@/lib/utils";

const stepCopy = {
  1: {
    eyebrow: "Step one · Wallet",
    heading: "Create your first wallet",
    body: "A wallet is a funding address that receives deposits. Give it a label your team will recognize.",
    next: "Create wallet →",
  },
  2: {
    eyebrow: "Step two · Deposit route",
    heading: "Mint a deposit route",
    body: "Inlet assigns a memo to this route. Your user includes it with their deposit so Inlet can attribute it to the right account.",
    next: "Continue →",
  },
  3: {
    eyebrow: "Step three · First deposit",
    heading: "Watch it arrive",
    body: "Send a sandbox test deposit with your memo and watch it move through the pipeline in real time. This is the whole product in ten seconds.",
    next: "Go to dashboard →",
  },
} as const;

export function OnboardingFlow() {
  const router = useRouter();
  const { env } = useEnv();
  const [step, setStep] = useState<1 | 2 | 3>(1);
  const [label, setLabel] = useState("Stellar payouts");
  const memo = useMemo(() => generated.memo(env), [env]);

  const c = stepCopy[step];

  const next = () => {
    if (step < 3) setStep((s) => (s + 1) as 2 | 3);
    else router.push("/dashboard");
  };

  return (
    <div className="relative flex min-h-screen flex-col overflow-hidden bg-bg text-ink">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0"
        style={{
          background:
            "radial-gradient(45% 40% at 15% 8%, var(--glow-cobalt) 0%, transparent 60%), radial-gradient(40% 40% at 85% 92%, var(--glow-camel) 0%, transparent 55%)",
        }}
      />

      <header className="relative flex items-center justify-between px-7 py-5">
        <InletWordmark size={28} />
        <div className="flex items-center gap-3.5 text-[0.8125rem] text-muted">
          <span>Step {step} of 3</span>
          <Link href="/dashboard" className="transition-colors hover:text-ink">
            Skip for now →
          </Link>
        </div>
      </header>

      <div className="relative mx-auto w-full max-w-[640px] px-6">
        <div className="flex gap-2">
          {[1, 2, 3].map((i) => (
            <div
              key={i}
              className={cn(
                "h-1 flex-1 rounded-full",
                i <= step ? "bg-primary" : "bg-hair",
              )}
            />
          ))}
        </div>
      </div>

      <main className="relative flex flex-1 items-center justify-center px-6 py-10">
        <div
          key={step}
          className="w-[560px] max-w-full text-center"
          style={{ animation: "ob-rise 0.4s ease both" }}
        >
          <div className="mb-[22px] inline-flex items-center gap-2 rounded-full border border-hair bg-surface px-3 py-1.5 text-xs uppercase tracking-[0.04em] text-muted">
            <span className="h-1.5 w-1.5 rounded-full bg-accent" />
            {c.eyebrow}
          </div>
          <h1 className="mb-3.5 font-display text-[clamp(2.25rem,5vw,3rem)] leading-[1.05] tracking-[-0.02em]">
            {c.heading}
          </h1>
          <p className="mx-auto mb-[30px] max-w-[34em] text-base leading-relaxed text-muted">
            {c.body}
          </p>

          {step === 1 && (
            <div className="mx-auto max-w-[420px] rounded-2xl border border-hair bg-surface p-[26px] text-left">
              <Field label="Wallet label">
                <input
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                  className={inputClass}
                />
              </Field>
            </div>
          )}

          {step === 2 && (
            <div className="mx-auto max-w-[460px] rounded-2xl border border-accent-line bg-accent-soft p-[26px]">
              <div className="mb-4 text-left text-[0.8125rem] leading-normal text-accent-text">
                Show this memo to your user <b>verbatim</b>. The deposit must include it or Inlet
                can&apos;t attribute it.
              </div>
              <div className="rounded-xl border border-line bg-bg p-[18px]">
                <div className="th-label mb-2.5 text-left">Assigned memo</div>
                <div className="flex items-center justify-between gap-3">
                  <span className="font-mono text-2xl font-medium text-primary">{memo}</span>
                  <CopyButton value={memo} className="h-9 w-9 rounded-[9px]" />
                </div>
              </div>
            </div>
          )}

          {step === 3 && (
            <PipelineCard
              memo={memo}
              txHash="8c2f4e9a1b6d3f0a7c4e9b2d5f8a1c6e0d3b6a9c2f5d8e1b4a7c0f3d6e9b41c7"
              root="9f2a8c1d4e7b0a3f6c9d2e5b8a1f4c7d"
            />
          )}

          <div className="mt-8 flex justify-center gap-3">
            {step > 1 && (
              <button
                type="button"
                onClick={() => setStep((s) => (s - 1) as 1 | 2)}
                className="cursor-pointer rounded-[10px] border border-line bg-surface px-5 py-3 text-[0.9375rem] font-medium text-ink"
              >
                Back
              </button>
            )}
            <button
              type="button"
              onClick={next}
              className="cursor-pointer rounded-[10px] border-none bg-primary px-6 py-3 text-[0.9375rem] font-semibold text-primary-ink transition-[filter] hover:brightness-[1.06]"
            >
              {c.next}
            </button>
          </div>
        </div>
      </main>
    </div>
  );
}
