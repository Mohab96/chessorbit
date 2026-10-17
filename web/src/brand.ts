/** Centralized user-facing brand strings (spec §2.5.10 — renaming = 1 file here + 1 in Go). */

export const BRAND_NAME = "Postmortem";
export const BRAND_TAGLINE = "The story behind every game.";
export const BRAND_FOOTER_NOTE =
  "Puzzles powered by the Lichess puzzle database (CC0). Game data © their respective platforms.";

export const NAV_ITEMS = [
  { to: "/dashboard", label: "Dashboard" },
  { to: "/weaknesses", label: "Weaknesses" },
  { to: "/games", label: "Games" },
  { to: "/train", label: "Train" },
  { to: "/settings", label: "Settings" },
] as const;
