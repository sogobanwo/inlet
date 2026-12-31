import type { KiteShape } from "@/lib/products";

const RED = "#d8341f";
const SUN = "#ffc928";
const NAVY = "#0f2f4f";
const GRASS = "#1b7a4b";
const WHITE = "#ffffff";

/** Each kite's line ties on at the middle of the bottom edge, (60, 120). */
const shapes: Record<KiteShape, React.ReactNode> = {
  diamond: (
    <>
      <path d="M60 8 98 48H60z" fill={RED} />
      <path d="M60 8 22 48H60z" fill={SUN} />
      <path d="M22 48h38v60z" fill={RED} />
      <path d="M98 48H60v60z" fill={NAVY} />
      <path d="M60 108v12" stroke={NAVY} />
    </>
  ),
  delta: (
    <>
      <path d="M60 22 4 78l40-6z" fill={GRASS} />
      <path d="M60 22l56 56-40-6z" fill={GRASS} />
      <path d="M60 22 44 72l16 18 16-18z" fill={SUN} />
      <path d="M60 90v30" stroke={NAVY} />
    </>
  ),
  ribbon: (
    <>
      <circle cx="60" cy="30" r="24" fill={SUN} />
      <path d="M60 6a24 24 0 0 1 0 48z" fill={RED} />
      <path d="M46 50c-26 18 14 28-8 46-8 7-14 10-20 20" stroke={RED} strokeWidth="7" fill="none" />
      <path d="M74 50c26 18-14 28 8 46 8 7 14 10 20 20" stroke={NAVY} strokeWidth="7" fill="none" />
      <path d="M60 54v66" stroke={NAVY} />
    </>
  ),
  sled: (
    <>
      <path d="M34 22h52l16 30-16 42H34L18 52z" fill={NAVY} />
      <path d="M46 22h28v72H46z" fill={WHITE} />
      <path d="M46 46h28v24H46z" fill={RED} />
      <path d="M18 52l42 68 42-68" stroke={NAVY} fill="none" />
    </>
  ),
  box: (
    <>
      <path d="M34 14 60 4l26 10-26 10z" fill={WHITE} />
      <path d="M34 14l26 10v24L34 38z" fill={RED} />
      <path d="M86 14 60 24v24l26-10z" fill={SUN} />
      <path d="M34 66l26 10v24L34 90z" fill={RED} />
      <path d="M86 66 60 76v24l26-10z" fill={SUN} />
      <path d="M34 14v76M60 24v96M86 14v76" stroke={NAVY} strokeWidth="2" />
    </>
  ),
  stunt: (
    <>
      <path d="M60 24 2 84l34-14z" fill={NAVY} />
      <path d="M60 24l58 60-34-14z" fill={NAVY} />
      <path d="M60 24 36 70l24 6 24-6z" fill={RED} />
      <path d="M60 24 50 58l10 18 10-18z" fill={WHITE} />
      <path d="M36 70l24 50 24-50" stroke={NAVY} fill="none" />
    </>
  ),
};

export function Kite({ shape, className }: { shape: KiteShape; className?: string }) {
  return (
    <svg viewBox="0 0 120 120" className={className} aria-hidden>
      {shapes[shape]}
    </svg>
  );
}
