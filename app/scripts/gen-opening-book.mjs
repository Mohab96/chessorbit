#!/usr/bin/env node
/**
 * Generates app/internal/ingest/opening_book.go from the Lichess opening book
 * TSVs (lichess-org/chess-openings, CC0-1.0).
 *
 * Usage:
 *   node scripts/gen-opening-book.mjs /path/to/chess-openings > internal/ingest/opening_book.go
 *
 * Download the TSVs with:
 *   for f in a b c d e; do curl -O https://raw.githubusercontent.com/lichess-org/chess-openings/master/$f.tsv; done
 */
import fs from "node:fs";
import path from "node:path";

const dir = process.argv[2];
if (!dir) {
  console.error("usage: gen-opening-book.mjs <dir with a.tsv..e.tsv>");
  process.exit(1);
}

/** SAN decoration stripper — must match NormalizeSAN in opening.go. */
function normSan(s) {
  s = s.trim();
  if (s.startsWith("0-0-0")) s = "O-O-O" + s.slice(5);
  else if (s.startsWith("0-0")) s = "O-O" + s.slice(3);
  s = s.replace(/[+#!?]+$/g, "");
  return s;
}

const MAX_PLIES = 24; // deep enough for every named line variant we care about
const lines = [];
for (const f of ["a", "b", "c", "d", "e"]) {
  const file = path.join(dir, `${f}.tsv`);
  for (const raw of fs.readFileSync(file, "utf8").split("\n")) {
    if (!raw.trim()) continue;
    const [eco, name, pgn] = raw.split("\t");
    if (!eco || !name || !pgn) continue;
    const sans = pgn
      .split(/\s+/)
      .filter((t) => !/^\d+\.+$/.test(t) && !/^(\*|1-0|0-1|1\/2-1\/2)$/.test(t))
      .slice(0, MAX_PLIES)
      .map(normSan);
    if (sans.length === 0) continue;
    lines.push({ eco: eco.trim(), name: name.trim(), moves: sans.join(" ") });
  }
}

// First line per ECO code = the base family name.
const baseNames = new Map();
for (const l of lines) {
  if (!baseNames.has(l.eco)) baseNames.set(l.eco, l.name.split(":")[0].trim());
}

const q = (s) => JSON.stringify(s); // valid Go string literal too
const out = [];
out.push("// Code generated from lichess-org/chess-openings (CC0-1.0) — DO NOT EDIT.");
out.push("// Regenerate with app/scripts/gen-opening-book.mjs against the a.tsv..e.tsv files.");
out.push("");
out.push("package ingest");
out.push("");
out.push("// openingLine is one named line from the Lichess opening book.");
out.push("type openingLine struct {");
out.push("\tECO   string");
out.push("\tName  string");
out.push("\tMoves string // normalized SAN, space-joined, no move numbers");
out.push("}");
out.push("");
out.push("// openingBook holds every named line; matching takes the longest prefix.");
out.push("var openingBook = []openingLine{");
for (const l of lines) {
  out.push(`\t{${q(l.eco)}, ${q(l.name)}, ${q(l.moves)}},`);
}
out.push("}");
out.push("");
out.push("// ecoBaseNames maps an ECO code to the base family name of its first line.");
out.push("var ecoBaseNames = map[string]string{");
for (const [eco, name] of [...baseNames.entries()].sort()) {
  out.push(`\t${q(eco)}: ${q(name)},`);
}
out.push("}");
out.push("");
process.stdout.write(out.join("\n"));
