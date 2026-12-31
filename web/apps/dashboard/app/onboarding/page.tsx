import { redirect } from "next/navigation";

// The guided flow was a mock-up. Wallets and routes are created for real there.
export default function OnboardingPage() {
  redirect("/dashboard/wallets");
}
