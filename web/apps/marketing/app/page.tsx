import { Hero } from "@/components/home/hero";
import {
  CodeSection,
  FinalCta,
  HowItWorks,
  OpsTeaser,
  Pillars,
  ProofStrip,
  ReliabilityBand,
  Testimonial,
  TrustMarquee,
} from "@/components/home/sections";

export default function HomePage() {
  return (
    <>
      <Hero />
      <ProofStrip />
      <TrustMarquee />
      <Pillars />
      <HowItWorks />
      <CodeSection />
      <ReliabilityBand />
      <OpsTeaser />
      <Testimonial />
      <FinalCta />
    </>
  );
}
