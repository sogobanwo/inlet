import type { Metadata } from "next";
import { LegalPage } from "@/components/legal-page";

export const metadata: Metadata = {
  title: "Terms of use",
  description: "The rules for using Inlet on the Stellar test network.",
};

const sections = [
  {
    title: "This is a test network service",
    body: "Inlet runs on Stellar testnet. Test tokens have no value. Inlet has not had a security audit, and you must not use it to accept, hold or account for real money.",
  },
  {
    title: "Stellar resets the test network",
    body: "Stellar wipes its test network from time to time. When it does, past payments and proofs on it are gone and old receipts can no longer be checked. We'll tell account owners by email before a planned reset when we can.",
  },
  {
    title: "Your account",
    body: "Give a real email and keep your password and API keys private. You're responsible for what your team and your keys do. Tell us quickly if you think someone else got in.",
  },
  {
    title: "Fair use",
    body: "Don't break the law with Inlet, attack or overload it, try to reach another business's data, or invite people who don't expect it. We may limit or close an account that does.",
  },
  {
    title: "No guarantee",
    body: "Inlet is free and provided as it is. It can be slow, wrong or unavailable, and features can change. As far as the law allows, we aren't liable for losses that come from using it.",
  },
  {
    title: "The code",
    body: "Inlet's source code has its own open-source licence, which is in the repository. These terms are about the service we host.",
  },
  {
    title: "Ending it",
    body: "You can stop at any time and ask us to delete your account. If we close the service, we'll email account owners first.",
  },
  {
    title: "Changes",
    body: "If these terms change in a way that matters, we'll email account owners before it takes effect.",
  },
  {
    title: "Contact",
    body: "Reply to any email Inlet sends you. If you don't have one, open an issue at github.com/sogobanwo/inlet. Issues are public, so leave out anything private.",
  },
];

export default function TermsPage() {
  return (
    <LegalPage
      title="Terms of use"
      updated="2026-12-31"
      intro="By creating an account or using an API key, you agree to these terms on behalf of your business."
      sections={sections}
    />
  );
}
