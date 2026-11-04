/** Centralized user-facing brand strings (spec §2.5.10 — renaming = 1 file here + 1 in Go). */

export const BRAND_NAME = "Postmortem";
export const BRAND_TAGLINE = "The story behind every game.";
export const BRAND_FOOTER_NOTE =
  "Training puzzles come from a CC0 community puzzle set. Game data © their respective platforms.";

export const NAV_ITEMS = [
  { to: "/dashboard", label: "Dashboard" },
  { to: "/games", label: "Games" },
  { to: "/weaknesses", label: "Weaknesses" },
  { to: "/train", label: "Train" },
  { to: "/settings", label: "Settings" },
] as const;
