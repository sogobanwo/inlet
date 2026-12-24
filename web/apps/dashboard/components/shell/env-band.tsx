"use client";

import { useEnv } from "@/components/providers/env-provider";

/** Says plainly when this is not real money, or not the visitor's own account. */
export function EnvBand() {
  const { env, demo } = useEnv();
  if (env !== "sandbox" && !demo) return null;

  return (
    <div className="flex items-center gap-2.5 border-b border-accent-line bg-accent-soft px-6 py-[7px] text-[0.8125rem] text-accent-text">
      <span className="h-[7px] w-[7px] flex-none rounded-full bg-accent" />
      <span>
        {demo && "You're viewing a read-only demo account. "}
        {env === "sandbox" && "Sandbox: these are real transactions on the Stellar test network, using test money."}
      </span>
    </div>
  );
}
