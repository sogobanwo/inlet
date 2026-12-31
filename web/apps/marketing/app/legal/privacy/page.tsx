import type { Metadata } from "next";
import { LegalPage } from "@/components/legal-page";

export const metadata: Metadata = {
  title: "Privacy policy",
  description: "What Inlet collects, why, who else handles it and how to have it removed.",
};

const sections = [
  {
    title: "What we collect",
    body: "When you create an account: your name, your email, your business's name and a password. As you use Inlet: your wallets, deposit routes, webhook addresses, API key names, and a record of who changed what in your business. For each deposit: what is public on Stellar, which is the addresses, amount, memo and transaction.",
  },
  {
    title: "How we use it",
    body: "To run your account, to credit deposits to the right customer, to send you codes, invites and security alerts, and to stop abuse. We don't sell your data, show adverts or send marketing.",
  },
  {
    title: "Passwords and keys",
    body: "Passwords are stored only as bcrypt hashes. API keys, sessions and codes are stored only as SHA-256 hashes. We can't read them back, and we will never ask you for them.",
  },
  {
    title: "Who else handles it",
    body: "Resend delivers our emails, so it receives your address and the message. Cloudflare carries traffic to the site and sees your IP address. OVH hosts the server. Webhooks go to the addresses your business chooses.",
  },
  {
    title: "Cookies",
    body: "Inlet uses cookies only to keep you signed in, to remember a device that has confirmed a code, and to finish signing in. There are no tracking cookies.",
  },
  {
    title: "What is public forever",
    body: "Proofs published to Stellar can't be removed by anyone. They contain a fingerprint, not a name or an email. Whoever holds a receipt can see the deposit it describes.",
  },
  {
    title: "How long we keep it",
    body: "Account data stays while your account is open. Codes and sent emails are cleared once used or expired, and the record that an email was sent goes after 30 days. Backups can hold older copies for up to 30 days more.",
  },
  {
    title: "Your choices",
    body: "You can ask for a copy of your data, a correction, or for your account to be deleted. An owner can remove people from their team at any time.",
  },
  {
    title: "Contact",
    body: "Reply to any email Inlet sends you. If you don't have one, open an issue at github.com/sogobanwo/inlet. Issues are public, so leave out anything private.",
  },
];

export default function PrivacyPage() {
  return (
    <LegalPage
      title="Privacy policy"
      updated="2026-12-31"
      intro="This is what Inlet collects, why, and who else handles it. Inlet runs on the Stellar test network. Everything in the shared demo account can be seen by every visitor."
      sections={sections}
    />
  );
}
