// Vardiya mark: the "hi-vis V" app icon drawn inline. It is always the dark
// ink tile (same as the Dock icon) so the yellow arm keeps its contrast on the
// light theme's paper too; geometry matches build/appicon.icon/Assets/*.svg
// (1024 grid) — change both together.
export function Logo({ size = 18, className }: { size?: number; className?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 1024 1024" className={className} aria-hidden="true" focusable="false">
      <rect width="1024" height="1024" rx="230" fill="#1B2433" />
      <polygon points="190,260 370,260 512,489 512,780" fill="#6F93CC" />
      <polygon points="512,780 512,489 654,260 834,260" fill="#F2C230" />
    </svg>
  );
}
