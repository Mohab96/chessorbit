import type { WeaknessProfileMoment } from "../api/types";

export function formatSwing(swing: WeaknessProfileMoment["swing"], mateLabel = "Missed mate in"): string {
  if (swing.kind === "mate") return `${mateLabel} ${swing.movesToMate}`;
  const magnitude = Math.min(9.9, Math.abs(swing.pawns)).toFixed(1);
  return `${swing.pawns < 0 ? "−" : ""}${magnitude} pawns`;
}

export function formatOpponent(opponent: WeaknessProfileMoment["opponent"]): string {
  return opponent.name?.trim() || "Anonymous";
}

export function formatDate(value: string, now = new Date()): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "Unknown date";
  const options: Intl.DateTimeFormatOptions = { month: "short", day: "numeric" };
  if (date.getFullYear() !== now.getFullYear()) options.year = "numeric";
  return date.toLocaleDateString("en-US", options);
}

export const formatWeaknessDate = formatDate;

/** Percentages rounded to whole numbers while preserving a 100% total. */
export function breakdownPercentages(values: number[]): number[] {
  const total = values.reduce((sum, value) => sum + Math.max(0, value), 0);
  if (total === 0) return values.map(() => 0);
  const exact = values.map((value) => Math.max(0, value) * 100 / total);
  const rounded = exact.map(Math.floor);
  let remaining = 100 - rounded.reduce((sum, value) => sum + value, 0);
  const order = exact
    .map((value, index) => ({ index, remainder: value - rounded[index] }))
    .sort((a, b) => b.remainder - a.remainder || a.index - b.index);
  for (let i = 0; i < remaining; i += 1) rounded[order[i].index] += 1;
  return rounded;
}

export function weaknessWindowLabel(key: "30d" | "90d" | "all"): string {
  if (key === "30d") return "30 days";
  if (key === "90d") return "90 days";
  return "analyzed games";
}

export function trendLabel(trend: { direction: "worse" | "better" | "flat"; deltaPct: number } | null): string {
  if (!trend) return "-";
  const arrow = trend.direction === "worse" ? "↑" : trend.direction === "better" ? "↓" : "→";
  return `${arrow} ${Math.abs(trend.deltaPct)}%`;
}
