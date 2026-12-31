export interface CodeLine {
  t: string;
  muted?: boolean;
}

export interface CodeSample {
  label: string;
  lines: CodeLine[];
}

// Snippets mirror the real inlet-stellar surface (sdk/).
export const codeSamples: CodeSample[] = [
  {
    label: "Create a route",
    lines: [
      { t: 'import { InletClient } from "inlet-stellar";' },
      { t: "" },
      { t: "const inlet = new InletClient({ apiKey, baseUrl });" },
      { t: "" },
      { t: 'const wallet = await inlet.wallets.create({ label: "user-42" });' },
      { t: "// the platform assigns the memo; show it to your user verbatim", muted: true },
      { t: "const route = await inlet.depositRoutes.create(wallet.id);" },
      { t: "" },
      { t: "console.log(route.address); // GDW3KFYX…Q2K7" },
      { t: "console.log(route.memo);    // '84210937'" },
    ],
  },
  {
    label: "List transfers",
    lines: [
      { t: "const { items } = await inlet.transfers.list({" },
      { t: "  walletId: wallet.id," },
      { t: '  status: "confirmed",' },
      { t: "});" },
      { t: "" },
      { t: "for (const t of items) {" },
      { t: "  // base units as a decimal string, uint256-safe", muted: true },
      { t: "  console.log(t.memo, t.amountRaw);" },
      { t: "  // '84210937' '25000000000'", muted: true },
      { t: "}" },
    ],
  },
  {
    label: "Verify a webhook",
    lines: [
      { t: 'import { constructEvent } from "inlet-stellar";' },
      { t: "" },
      { t: "export function handler(req, res) {" },
      { t: "  // raw body bytes; HMAC-SHA256, replay-protected", muted: true },
      { t: "  const event = constructEvent(" },
      { t: "    req.rawBody," },
      { t: '    req.headers["x-inlet-signature"],' },
      { t: "    process.env.INLET_WEBHOOK_SECRET," },
      { t: "  );" },
      { t: "  res.status(200).end();" },
      { t: "}" },
    ],
  },
  {
    label: "Verify a proof",
    lines: [
      { t: 'import { verifyTransferProof } from "inlet-stellar";' },
      { t: "" },
      { t: "const proof = await inlet.transfers.proof(transfer.id);" },
      { t: "" },
      { t: "// recompute the leaf, fold the path, compare the root", muted: true },
      { t: "const valid = await verifyTransferProof(" },
      { t: "  { ...transfer, customerId: proof.customerId, salt: proof.salt }," },
      { t: "  proof.proofPath," },
      { t: "  proof.merkleRoot," },
      { t: "); // offline, no API call needed", muted: true },
      { t: "" },
      { t: "console.log(valid); // true" },
    ],
  },
];
