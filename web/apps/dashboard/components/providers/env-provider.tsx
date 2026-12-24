"use client";

import { createContext, useContext } from "react";
import type { Env } from "@/lib/types";

interface SessionInfo {
  /** Fixed by the API key: a sandbox key can only ever see sandbox data. */
  env: Env;
  /** Signed in to the shared read-only demo. */
  demo: boolean;
}

const EnvContext = createContext<SessionInfo>({ env: "sandbox", demo: false });

export function EnvProvider({ children, ...value }: SessionInfo & { children: React.ReactNode }) {
  return <EnvContext.Provider value={value}>{children}</EnvContext.Provider>;
}

export function useEnv() {
  return useContext(EnvContext);
}
