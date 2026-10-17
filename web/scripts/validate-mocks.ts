/**
 * Validates the hand-written mock data without a bundler:
 *   node --experimental-strip-types scripts/validate-mocks.ts
 *
 * Checks: every SAN in every mock game is legal (chess.js), every puzzle FEN is
 * valid, every solution_uci line is legal from its FEN, user_moves indexes are
 * in range, and every cp_loss is >= 0.
 */
import { Chess } from "chess.js";
import {
  featuredGame,
  featuredEvals,
  featuredMoments,
  scholarsGame,
  italianGame,
  getMockDetail,
  mockGames,
  mockMomentPuzzles,
  mockPuzzles,
  mockProgress,
} from "../src/api/mockData.ts";

let failures = 0;
function fail(msg: string) {
  failures += 1;
  console.error("FAIL:", msg);
}
function ok(msg: string) {
  console.log("ok:", msg);
}

// 1. Replay every game's SAN list.
for (const game of [featuredGame, scholarsGame, italianGame]) {
  const detail = getMockDetail(game.id);
  if (!detail) {
    fail(`${game.id}: no detail`);
    continue;
  }
  const chess = new Chess();
  let n = 0;
  for (const move of detail.evals) {
    try {
      chess.move(move.move_san);
      n += 1;
    } catch {
      fail(`${game.id}: illegal SAN "${move.move_san}" at ply ${move.ply}`);
      break;
    }
  }
  ok(`${game.id}: ${n}/${detail.evals.length} plies legal (final: ${chess.fen()})`);
  const mate = chess.isCheckmate();
  if (game.id === "g1" && !mate) fail("g1 must end in checkmate");
  if (game.id === "g2" && !mate) fail("g2 must end in checkmate");
  for (const m of detail.moments) {
    if (m.ply < 0 || m.ply >= detail.evals.length) fail(`${game.id}: moment ply ${m.ply} out of range`);
    if (m.best_move_uci && !/^[a-h][1-8][a-h][1-8][qrbn]?$/.test(m.best_move_uci)) {
      fail(`${game.id}: suspicious best_move_uci ${m.best_move_uci}`);
    }
  }
}

// 2. cp_loss >= 0 and moments have cp_loss >= 100.
for (const ev of featuredEvals) {
  if (ev.cp_loss < 0) fail(`featured: negative cp_loss at ply ${ev.ply}`);
}
for (const m of featuredMoments) {
  if (m.cp_loss < 100) fail(`featured: moment ply ${m.ply} cp_loss < 100`);
  const row = featuredEvals.find((e) => e.ply === m.ply);
  if (!row) fail(`featured: no eval row for moment ply ${m.ply}`);
}

// 3. Puzzles.
function checkPuzzle(p: { id: string; fen: string; solution_uci: string[]; user_moves: number[] }) {
  let chess: Chess;
  try {
    chess = new Chess(p.fen);
  } catch {
    fail(`puzzle ${p.id}: invalid FEN ${p.fen}`);
    return;
  }
  for (let i = 0; i < p.solution_uci.length; i += 1) {
    const uci = p.solution_uci[i].replace(/[^a-z0-9]/gi, "");
    const from = uci.slice(0, 2);
    const to = uci.slice(2, 4);
    const promotion = uci.slice(4, 5) || undefined;
    try {
      const mv = chess.move({ from, to, promotion });
      if (!mv) throw new Error("null move");
    } catch {
      fail(`puzzle ${p.id}: illegal solution move ${p.solution_uci[i]} (index ${i}) from ${p.fen}`);
      break;
    }
  }
  for (const idx of p.user_moves) {
    if (idx < 0 || idx >= p.solution_uci.length) fail(`puzzle ${p.id}: user_move ${idx} out of range`);
  }
  ok(`puzzle ${p.id}: line of ${p.solution_uci.length} moves legal, user_moves [${p.user_moves}]`);
}

for (const p of mockPuzzles) checkPuzzle(p);

// 3b. Moment puzzles: positions from the user's own games must be solvable too.
for (const p of mockMomentPuzzles) checkPuzzle(p);

// 4. Games list sanity.
const doneIds = new Set(mockGames.filter((g) => g.analysis_status === "done").map((g) => g.id));
for (const id of doneIds) {
  if (!getMockDetail(id)) fail(`games list: done game ${id} has no detail`);
}
ok(`games list: ${mockGames.length} games, ${doneIds.size} done with details`);
ok(`progress rows: ${mockProgress.length}`);

if (failures > 0) {
  console.error(`\n${failures} problem(s) found`);
  process.exit(1);
}
console.log("\nAll mock data checks passed.");
