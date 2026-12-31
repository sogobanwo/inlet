export interface CodeBlockLine {
  t: string;
  muted?: boolean;
}

export type ArticleBlock =
  | { type: "p"; text: string; fnote?: number }
  | { type: "h2"; text: string }
  | { type: "code"; lines: CodeBlockLine[] };

export interface Post {
  slug: string;
  tag: string;
  date: string;
  readTime: string;
  title: string;
  excerpt: string;
  featured?: boolean;
  body: ArticleBlock[];
  footnotes?: string[];
}

export const posts: Post[] = [
  {
    slug: "atomic-per-block-ingestion",
    tag: "Engineering",
    date: "Jul 2026",
    readTime: "8 min read",
    title: "How atomic per-block ingestion keeps balances honest",
    excerpt:
      "A block is processed in full or not at all. Here is the state machine that guarantees it, and why half-states are the root of every reconciliation nightmare.",
    featured: true,
    body: [
      {
        type: "p",
        text: "Every reconciliation nightmare we have ever debugged traces back to the same root cause: a system that recorded part of what happened on-chain. Half a block. A transfer counted, its sibling dropped. A balance that is right until precisely the moment it isn't.",
      },
      {
        type: "p",
        text: "Inlet's answer is a rule with no exceptions: a block is processed in full, or it is not processed at all.",
      },
      { type: "h2", text: "The problem with half-states" },
      {
        type: "p",
        text: "When you ingest a block transfer-by-transfer, a crash or a timeout mid-block leaves you in a state the chain never actually had. Now every downstream number is suspect, and the only way to know is to re-derive from source.",
      },
      {
        type: "code",
        lines: [
          { t: "// each block is a single transaction boundary", muted: true },
          { t: "await db.transaction(async (tx) => {" },
          { t: "  for (const t of block.transfers) {" },
          { t: "    await ingest(tx, t); // all or nothing" },
          { t: "  }" },
          { t: "  await tx.commit(block.height);" },
          { t: "});" },
        ],
      },
      {
        type: "p",
        text: "If any transfer in the block fails to ingest, the whole transaction rolls back. The block height cursor never advances past a partial write, so a retry re-processes the block cleanly.",
        fnote: 1,
      },
      { type: "h2", text: "Idempotency at the edges" },
      {
        type: "p",
        text: "At-least-once delivery means a block can arrive twice. Ingestion keys on the transfer hash within a block window, so a replay is a no-op rather than a double count.",
        fnote: 2,
      },
      { type: "h2", text: "What this buys you" },
      {
        type: "p",
        text: "A balance you can trust without an audit, and, because every settled transfer is committed to a Merkle tree, a balance anyone can verify with one. Honesty stops being a property you hope for and becomes one you can prove.",
      },
    ],
    footnotes: [
      "Cursor advancement is itself part of the block transaction, so there is no window where the commit and the cursor disagree.",
      "The window is bounded by finality depth, after which a transfer hash cannot recur.",
    ],
  },
  {
    slug: "merkle-proofs-for-settlement",
    tag: "Deep dive",
    date: "Jun 2026",
    readTime: "6 min read",
    title: "Merkle proofs for settlement, explained without a whiteboard",
    excerpt:
      "Leaf, path, root, and why your finance team should be able to verify a transfer without ever calling your API.",
    body: [
      {
        type: "p",
        text: "A settlement proof answers one question: is this exact transfer included in the batch that was settled? Inlet answers it with three pieces of data your finance team can check on a laptop, offline.",
      },
      { type: "h2", text: "The leaf" },
      {
        type: "p",
        text: "Each settled transfer becomes a leaf: a SHA-256 digest over its identifying fields, in a fixed order. Chain, transaction hash, event index, sender, receiver, base-unit amount, asset, the customer it was credited to, and a random salt that keeps that customer private. Change any byte and the digest no longer matches.",
      },
      {
        type: "code",
        lines: [
          { t: '// leaf = SHA-256("<chain>|<tx_hash>|<event_index>|', muted: true },
          { t: '//                <from>|<to>|<amount_raw>|<asset_id>|<customer_id>|<salt>")', muted: true },
          { t: "const leaf = await computeLeaf(transferFields);" },
        ],
      },
      { type: "h2", text: "The path and the root" },
      {
        type: "p",
        text: "Leaves are hashed pairwise up to a single root. The proof for one transfer is just the sibling hashes along the way up: a handful of digests, not the whole batch. Fold them from the leaf upward and you either land exactly on the published root or you don't.",
      },
      {
        type: "p",
        text: "One deliberate choice: block coordinates are not part of the leaf. If the chain reorganizes after anchoring, a re-mined block cannot invalidate proofs that were already issued.",
      },
      { type: "h2", text: "Why offline matters" },
      {
        type: "p",
        text: "Verification never calls the Inlet API. The verifier in the open SDK recomputes the math from the proof alone, which means an auditor does not have to trust us, our uptime, or your integration to confirm a settlement.",
      },
    ],
  },
  {
    slug: "deposit-routes",
    tag: "Product",
    date: "Jun 2026",
    readTime: "5 min read",
    title: "Deposit routes: one address, every customer",
    excerpt:
      "Memo-based attribution replaces per-user address sprawl. A tour of precedence rules and the edge cases we handle so you don't.",
    body: [
      {
        type: "p",
        text: "The default way to accept deposits on-chain is to mint an address per customer. It works, until you are rotating thousands of keys, sweeping thousands of balances, and explaining to your auditor why address 4,912 exists.",
      },
      {
        type: "p",
        text: "Inlet takes the approach the big exchanges use: one funding address per chain, and a memo on each deposit that says who it belongs to. A deposit route is that mapping, from a memo value to your customer account.",
      },
      { type: "h2", text: "Memos are byte-exact identities" },
      {
        type: "p",
        text: "The platform assigns each route its memo and your app shows it to the end user verbatim. Memos are matched byte-exactly, with every memo type the chain supports handled: text, id, hash, and return on Stellar today, destination tags elsewhere tomorrow.",
      },
      { type: "h2", text: "When nothing matches" },
      {
        type: "p",
        text: "A transfer with an unknown or missing memo is never guessed at. It stays unrouted and lands in the reconciliation queue for a human decision, with its full on-chain context attached. Attribution is deterministic or it is deferred; it is never probabilistic.",
      },
    ],
  },
  {
    slug: "signed-webhooks",
    tag: "Changelog",
    date: "May 2026",
    readTime: "2 min read",
    title: "Signed webhooks, now replay-protected",
    excerpt:
      "Timestamped HMAC-SHA256 signatures, at-least-once delivery, and a one-call verifier in the SDK.",
    body: [
      {
        type: "p",
        text: "Every webhook delivery now carries an X-Inlet-Signature header: a unix timestamp plus an HMAC-SHA256 over the raw request body, keyed with your endpoint's signing secret.",
      },
      {
        type: "code",
        lines: [
          { t: "x-inlet-signature: t=1743021600, v1=8c2f4e9a…" },
          { t: "" },
          { t: "// verify and parse in one call", muted: true },
          { t: "const event = constructEvent(rawBody, header, secret);" },
        ],
      },
      {
        type: "p",
        text: "Signatures older than the tolerance window (300 seconds by default) are rejected, which closes the replay hole. Delivery is at-least-once with exponential backoff, so build your handler to be idempotent on the event id.",
      },
      {
        type: "p",
        text: "The signing secret is returned exactly once, when you create the endpoint. Store it then; we keep only what we need to sign, never to show it again.",
      },
    ],
  },
  {
    slug: "api-keys-as-hashes",
    tag: "Engineering",
    date: "May 2026",
    readTime: "4 min read",
    title: "Storing API keys as hashes, and nothing else",
    excerpt:
      "Why the plaintext key exists exactly once, and what a database leak does and doesn't expose.",
    body: [
      {
        type: "p",
        text: "When you create an Inlet API key, the plaintext is generated, shown to you once, and discarded. What we persist is its SHA-256 hash. There is no encrypted copy, no recovery flow, no admin screen that can print it back.",
      },
      { type: "h2", text: "Authentication without plaintext" },
      {
        type: "p",
        text: "Every request hashes the presented key and compares digests. The comparison is constant-time, and the stored value is useless to present as a credential: hashing is one-way, so the digest cannot be replayed as a key.",
      },
      { type: "h2", text: "What a leak exposes" },
      {
        type: "p",
        text: "If the datastore leaks, an attacker holds hashes of high-entropy random keys. There is no dictionary to attack them with, and no way to log in with a digest. The blast radius is metadata, not access.",
      },
      {
        type: "p",
        text: "Lose a key? Revoke it and mint a new one. That asymmetry, cheap rotation for you and no recovery for anyone else, is the entire design.",
      },
    ],
  },
];

export function getPost(slug: string): Post | undefined {
  return posts.find((p) => p.slug === slug);
}
