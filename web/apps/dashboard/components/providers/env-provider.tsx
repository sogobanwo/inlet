"use client";

import { createContext, useContext } from "react";
import type { Env, Me } from "@/lib/types";

interface SessionInfo {
  /** Fixed by how they signed in: a sandbox key can only ever see sandbox data. */
  env: Env;
  /** Signed in to the shared read-only demo. */
  demo: boolean;
  /** null in the demo, and for people signed in with an API key. */
  me: Me | null;
}

const EnvContext = createContext<SessionInfo>({ env: "sandbox", demo: false, me: null });

export function EnvProvider({ children, ...value }: SessionInfo & { children: React.ReactNode }) {
  return <EnvContext.Provider value={value}>{children}</EnvContext.Provider>;
}

export function useEnv() {
  const session = useContext(EnvContext);
  // Only hides buttons: the API refuses these changes itself.
  return { ...session, readOnly: session.demo || session.me?.role === "viewer" };
}
