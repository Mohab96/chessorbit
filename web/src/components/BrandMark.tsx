/** ChessOrbit's orbital knight mark. */
export function BrandMark({ className = "" }: { className?: string }) {
  return (
    <span className={`brand-mark ${className}`} aria-hidden="true">
      <img src="/chessorbit-mark.svg" alt="" />
    </span>
  );
}
