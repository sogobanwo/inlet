import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getPost, posts, type ArticleBlock } from "@/content/blog";

export function generateStaticParams() {
  return posts.map((post) => ({ slug: post.slug }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ slug: string }>;
}): Promise<Metadata> {
  const post = getPost((await params).slug);
  if (!post) return {};
  return { title: post.title, description: post.excerpt };
}

function Block({ block }: { block: ArticleBlock }) {
  switch (block.type) {
    case "h2":
      return (
        <h2 className="mb-4 mt-10 font-display text-[1.875rem] tracking-[-0.015em] text-ink">
          {block.text}
        </h2>
      );
    case "code":
      return (
        <pre className="mb-[22px] overflow-x-auto rounded-xl bg-code-bg p-5 font-mono text-[0.8125rem] leading-[1.7]">
          {block.lines.map((line, i) => (
            <div key={i} className={line.muted ? "text-code-muted" : "text-code-text"}>
              {line.t}
            </div>
          ))}
        </pre>
      );
    default:
      return (
        <p className="mb-[22px] text-[1.0625rem] leading-[1.7] text-ink">
          {block.text}
          {block.fnote !== undefined && <sup className="text-primary">{block.fnote}</sup>}
        </p>
      );
  }
}

export default async function ArticlePage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const post = getPost((await params).slug);
  if (!post) notFound();

  return (
    <article className="mx-auto max-w-[720px] px-6 pb-[88px] pt-[72px]">
      <Link href="/blog" className="text-sm text-muted transition-colors hover:text-primary">
        ← Blog
      </Link>
      <div className="mb-4 mt-6 flex items-center gap-2.5">
        <span className="rounded-full bg-[var(--primary-soft)] px-[9px] py-[3px] text-[0.6875rem] uppercase tracking-[0.05em] text-primary">
          {post.tag}
        </span>
        <span className="font-mono text-xs text-muted">
          {post.date} · {post.readTime}
        </span>
      </div>
      <h1 className="mb-5 font-display text-[clamp(2.25rem,5vw,3.25rem)] leading-[1.06] tracking-[-0.02em] text-ink">
        {post.title}
      </h1>
      <div className="mb-8 flex items-center gap-3 border-b border-hair pb-7">
        <span className="h-[38px] w-[38px] rounded-full bg-[var(--primary-soft)]" />
        <div className="text-sm text-muted">
          <b className="font-semibold text-ink">The Inlet team</b>
          <br />
          Infrastructure & reconciliation
        </div>
      </div>
      {post.body.map((block, i) => (
        <Block key={i} block={block} />
      ))}
      {post.footnotes && (
        <div className="mt-10 flex flex-col gap-2.5 border-t border-hair pt-6">
          {post.footnotes.map((note, i) => (
            <div key={i} className="flex gap-2.5 text-[0.8125rem] leading-normal text-muted">
              <span className="font-mono text-primary">{i + 1}</span>
              <span>{note}</span>
            </div>
          ))}
        </div>
      )}
    </article>
  );
}
