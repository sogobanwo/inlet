import Link from "next/link";

export default function NotFound() {
  return (
    <main className="flex min-h-screen items-center justify-center bg-bg p-6 text-center text-ink">
      <div>
        <h1 className="mb-2.5 font-display text-[1.75rem]">Page not found</h1>
        <Link href="/overview" className="text-primary hover:underline">Back to overview</Link>
      </div>
    </main>
  );
}
