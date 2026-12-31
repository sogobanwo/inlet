"use client";

import { Btn, StateCard } from "@/components/ui/kit";

/** Catches the console layout too, which fails when the API is down. */
export default function ConsoleError({ reset }: { reset: () => void }) {
  return (
    <main className="flex min-h-screen items-center bg-bg p-6">
      <StateCard
        title="This page didn't load"
        body="The staff console can't reach Inlet right now."
        action={<Btn variant="secondary" onClick={reset}>Try again</Btn>}
      />
    </main>
  );
}
