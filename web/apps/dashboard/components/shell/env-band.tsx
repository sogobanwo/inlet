"use client";

import { useEnv } from "@/components/providers/env-provider";

/** Persistent camel band while in sandbox, so screenshots are unambiguous. */
export function EnvBand() {
  const { env, toggleEnv } = useEnv();
  if (env !== "sandbox") return null;

  return (
    <div className="flex items-center gap-2.5 border-b border-accent-line bg-accent-soft px-6 py-[7px] text-[0.8125rem] text-accent-text">
      <span className="h-[7px] w-[7px] flex-none rounded-full bg-accent" />
      <span>
        Sandbox environment. Data here is for testing and may be reset.{" "}
        <button
          type="button"
          onClick={toggleEnv}
          className="cursor-pointer border-none bg-transparent p-0 font-medium text-primary"
        >
          Switch to live
        </button>
      </span>
    </div>
  );
}
