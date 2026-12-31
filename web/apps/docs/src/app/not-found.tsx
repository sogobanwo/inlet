import Link from "next/link";

export default function NotFound() {
  return (
    <main className="relative flex min-h-screen flex-col items-center justify-center px-4 py-16 text-fd-foreground">
      <p className="font-mono text-sm text-fd-muted-foreground">status: 404 · route unresolved</p>
      <h1 className="mt-3 text-4xl font-semibold tracking-tight sm:text-5xl">Page not found</h1>
      <p className="mt-4 max-w-md text-center text-fd-muted-foreground">
        The link may be broken, or the page may have moved. Try one of these.
      </p>
      <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
        <Link
          href="/docs"
          className="inline-flex h-10 items-center rounded-md bg-fd-primary px-5 text-sm font-semibold text-fd-primary-foreground transition-opacity hover:opacity-90"
        >
          Read the docs
        </Link>
        <Link
          href="https://inlet.thecodedcoder.xyz"
          className="inline-flex h-10 items-center rounded-md border border-fd-border px-5 text-sm font-medium transition-colors hover:bg-fd-muted"
        >
          Back to Inlet
        </Link>
      </div>
    </main>
  );
}
