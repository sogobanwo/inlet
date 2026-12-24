"use client";

import { createContext, useCallback, useContext, useSyncExternalStore } from "react";
import type { Env } from "@/lib/types";

interface EnvContextValue {
  env: Env;
  toggleEnv: () => void;
}

const EnvContext = createContext<EnvContextValue>({
  env: "sandbox",
  toggleEnv: () => {},
});

const STORAGE_KEY = "inlet-env";
const EVENT = "inlet-env-change";

function read(): Env {
  if (typeof window === "undefined") return "sandbox";
  return window.localStorage.getItem(STORAGE_KEY) === "live" ? "live" : "sandbox";
}

function subscribe(cb: () => void) {
  window.addEventListener(EVENT, cb);
  window.addEventListener("storage", cb);
  return () => {
    window.removeEventListener(EVENT, cb);
    window.removeEventListener("storage", cb);
  };
}

/** Global Sandbox/Live scope. Non-destructive: switching re-scopes all data. */
export function EnvProvider({ children }: { children: React.ReactNode }) {
  const env = useSyncExternalStore(subscribe, read, () => "sandbox" as Env);

  const toggleEnv = useCallback(() => {
    const next: Env = read() === "sandbox" ? "live" : "sandbox";
    window.localStorage.setItem(STORAGE_KEY, next);
    window.dispatchEvent(new Event(EVENT));
  }, []);

  return <EnvContext.Provider value={{ env, toggleEnv }}>{children}</EnvContext.Provider>;
}

export function useEnv() {
  return useContext(EnvContext);
}
