import type { Metadata } from "next";
import Link from "next/link";
import { Container, Eyebrow } from "@/components/ui/primitives";
import { Reveal } from "@/components/ui/reveal";
import { cn } from "@/lib/utils";
import { posts } from "@/content/blog";

export const metadata: Metadata = {
  title: "Blog & changelog",
  description:
    "Engineering deep-dives, product changelog, and the occasional opinion about why ledgers should verify themselves.",
};

export default function BlogPage() {
  return (
    <>
      <Container className="pb-10 pt-20">
        <Eyebrow className="mb-3.5">Blog & changelog</Eyebrow>
        <h1 className="mb-[18px] max-w-[15em] font-display text-[clamp(2.5rem,5.5vw,4rem)] leading-[1.04] tracking-[-0.02em] text-ink">
          Notes from the pipeline
        </h1>
        <p className="max-w-[40em] text-[1.0625rem] leading-relaxed text-muted">
          Engineering deep-dives, product changelog, and the occasional opinion about why ledgers
          should verify themselves.
        </p>
      </Container>
      <Container className="pb-20 pt-6">
        <Reveal selector="[data-post]" className="grid gap-5 nav:grid-cols-2">
          {posts.map((post) => (
            <Link
              key={post.slug}
              href={`/blog/${post.slug}`}
              data-post
              className={cn(
                "block rounded-[14px] border border-hair bg-surface transition-colors hover:border-primary",
                post.featured ? "p-8 nav:col-span-2" : "p-6",
              )}
            >
              <div className="mb-3 flex items-center gap-2.5">
                <span className="rounded-full bg-[var(--primary-soft)] px-[9px] py-[3px] text-[0.6875rem] uppercase tracking-[0.05em] text-primary">
                  {post.tag}
                </span>
                <span className="font-mono text-xs text-muted">{post.date}</span>
              </div>
              <h3
                className={cn(
                  "mb-2.5 font-display leading-[1.12] tracking-[-0.015em] text-ink",
                  post.featured ? "text-[2rem]" : "text-[1.375rem]",
                )}
              >
                {post.title}
              </h3>
              <p
                className={cn(
                  "mb-3.5 text-[0.9375rem] leading-relaxed text-muted",
                  post.featured && "max-w-[42em]",
                )}
              >
                {post.excerpt}
              </p>
              <span className="font-mono text-xs text-muted">{post.readTime}</span>
            </Link>
          ))}
        </Reveal>
      </Container>
    </>
  );
}
