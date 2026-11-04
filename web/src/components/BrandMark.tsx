/** The supplied black Postmortem mark on the brand's emerald tile. */
export function BrandMark({ className = "" }: { className?: string }) {
  return (
    <span className={`brand-mark ${className}`} aria-hidden="true">
      <img src="/assets/postmortem-logo-black.png" alt="" />
    </span>
  );
}
