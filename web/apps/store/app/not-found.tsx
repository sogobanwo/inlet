import Link from "next/link";

export default function NotFound() {
  return (
    <div className="mx-auto max-w-xl px-5 py-20">
      <h1 className="text-4xl">This page isn&apos;t here</h1>
      <p className="mt-3 text-slate">Unpaid orders are removed after a day, so an old order link may stop working.</p>
      <Link href="/" className="mt-6 inline-block font-medium underline underline-offset-4">Back to the kites</Link>
    </div>
  );
}
