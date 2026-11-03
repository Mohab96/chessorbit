import type { ReactNode } from "react";
import type { WeaknessWindowKey } from "../../api/types";

const WINDOWS: Array<{ key: WeaknessWindowKey; label: string }> = [
  { key: "30d", label: "30d" },
  { key: "90d", label: "90d" },
  { key: "all", label: "All" },
];

export function WindowSegment({ value, onChange, label = "Time window" }: {
  value: WeaknessWindowKey;
  onChange: (value: WeaknessWindowKey) => void;
  label?: string;
}) {
  return (
    <div className="inline-flex min-h-11 items-center rounded-[10px] border border-[#1a2535] bg-[#080e1a] p-1" aria-label={label} role="group">
      {WINDOWS.map((item) => (
        <button
          key={item.key}
          type="button"
          aria-pressed={value === item.key}
          className={`min-h-9 rounded-lg px-3.5 text-sm font-medium outline-offset-2 focus-visible:outline-2 focus-visible:outline-[#00c896] ${
            value === item.key ? "bg-[#00c896]/[0.1] text-[#00c896]" : "text-[#8b949e] hover:text-[#e6edf3]"
          }`}
          onClick={() => onChange(item.key)}
        >
          {item.label}
        </button>
      ))}
    </div>
  );
}

export function Chip({ active, children, onClick, title, className = "" }: {
  active: boolean;
  children: ReactNode;
  onClick: () => void;
  title?: string;
  className?: string;
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      title={title}
      onClick={onClick}
      className={`min-h-11 rounded-full border px-3.5 text-sm font-medium outline-offset-2 focus-visible:outline-2 focus-visible:outline-[#00c896] ${
        active
          ? "border-[#00c896] bg-[#00c896]/[0.08] text-[#00c896]"
          : "border-[#1f2937] bg-[#111827] text-[#8b949e] hover:border-[#334155] hover:bg-[#1a2333] hover:text-[#e6edf3]"
      } ${className}`}
    >
      {children}
    </button>
  );
}

export function Pill({ tone = "muted", children, className = "" }: {
  tone?: "loss" | "win" | "draw" | "muted" | "primary";
  children: ReactNode;
  className?: string;
}) {
  const toneClass = {
    loss: "border-[#f85149]/30 bg-[#f85149]/[0.13] text-[#f85149]",
    win: "border-[#3fb950]/30 bg-[#3fb950]/[0.12] text-[#3fb950]",
    draw: "border-[#566274]/40 bg-[#566274]/[0.12] text-[#8b949e]",
    muted: "border-[#1f2937] bg-[#111827] text-[#8b949e]",
    primary: "border-[#7a2a2a] bg-[#f85149]/[0.08] text-[#f0a09a]",
  }[tone];
  return <span className={`inline-flex items-center rounded-full border px-2.5 py-1 text-xs font-medium ${toneClass} ${className}`}>{children}</span>;
}
