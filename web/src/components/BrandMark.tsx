/** The supplied Postmortem mark, with a source asset for each app theme. */
export function BrandMark({ className = "" }: { className?: string }) {
  return (
    <span className={`brand-mark ${className}`} aria-hidden="true">
      <img className="brand-mark-dark" src="/assets/postmortem-logo-white.png" alt="" />
      <img className="brand-mark-light" src="/assets/postmortem-logo-black.png" alt="" />
    </span>
  );
}
