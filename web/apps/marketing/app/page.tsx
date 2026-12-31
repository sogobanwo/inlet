import { Hero } from "@/components/home/hero";
import {
  CodeSection,
  FinalCta,
  HowItWorks,
  OpsTeaser,
  Pillars,
  ProofStrip,
  ReliabilityBand,
  TryReceipt,
} from "@/components/home/sections";

export default function HomePage() {
  return (
    <>
      <Hero />
      <ProofStrip />
      <Pillars />
      <TryReceipt />
      <HowItWorks />
      <CodeSection />
      <ReliabilityBand />
      <OpsTeaser />
      <FinalCta />
    </>
  );
}
