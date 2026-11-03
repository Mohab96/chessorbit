/** Color-coded concept pill (spec §8: tactical=red, positional=amber, opening=blue, time=purple). */
import { pillClass, prettyTag } from "../lib/concepts";

export function ConceptPill({
  tag,
  onClick,
  className = "",
  label,
}: {
  tag: string;
  onClick?: (tag: string) => void;
  className?: string;
  label?: string;
}) {
  const text = label ?? prettyTag(tag);
  const styles = `pill ${pillClass(tag)} ${className}`;
  if (!onClick) {
    return <span className={styles}>{text}</span>;
  }
  return (
    <button
      type="button"
      title={`Train ${prettyTag(tag)}`}
      onClick={() => onClick(tag)}
      className={`${styles} min-h-8 cursor-pointer transition-transform hover:scale-[1.03] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400`}
    >
      {text}
    </button>
  );
}

export function ConceptPillRow({
  tags,
  onTagClick,
  className = "",
}: {
  tags: string[];
  onTagClick?: (tag: string) => void;
  className?: string;
}) {
  if (tags.length === 0) return null;
  return (
    <div className={`flex flex-wrap gap-1.5 ${className}`}>
      {tags.map((tag) => (
        <ConceptPill key={tag} tag={tag} onClick={onTagClick} />
      ))}
    </div>
  );
}
