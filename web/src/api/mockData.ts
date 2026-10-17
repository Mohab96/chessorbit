/**
 * Rich offline demo data used when mock mode is active (see dataSource.ts).
 *
 * The featured game is the Opera Game (Morphy–Duke of Brunswick, 1858) played
 * by "you" as Black. SANs are replayed with chess.js by the UI, so they must be
 * legal — run `npm run validate:mocks` after editing.
 */
import type {
  Dashboard,
  Game,
  GameDetail,
  Moment,
  MoveEval,
  ProgressRow,
  Puzzle,
  User,
} from "./types";

export const MOCK_USER: User = {
  id: "u1",
  email: "you@example.com",
  lichess_username: "demo_player",
  chess_com_username: null,
  time_classes: ["blitz", "rapid", "daily"],
  created_at: "2026-08-01T12:00:00Z",
};

// ---------------------------------------------------------------------------
// Eval helpers (mirror spec §4.8 so mock accuracy looks plausible)
// ---------------------------------------------------------------------------

function winPct(cp: number): number {
  const x = Math.max(-1500, Math.min(1500, cp));
  return 50 + 50 * Math.tanh((0.00368208 * x) / 2);
}

function moveAccuracy(s: number, before: number, after: number): number {
  const wb = winPct(s * before);
  const wa = winPct(s * after);
  const raw = 103.1668 * Math.exp(-0.04354 * (wb - wa)) - 3.1669;
  return Math.round(Math.max(0, Math.min(100, raw)) * 10) / 10;
}

function phaseOf(ply: number, openingEnd: number, endgameStart: number): MoveEval["phase"] {
  if (ply < openingEnd) return "opening";
  if (ply >= endgameStart) return "endgame";
  return "middlegame";
}

type BuildOpts = {
  openingEnd: number;
  endgameStart: number;
  finalEval: number;
  blackClocks?: number[];
};

/** `W[i]` = eval_white of the position BEFORE ply i (centipawns, White POV). */
function buildEvals(san: string[], W: number[], opts: BuildOpts): MoveEval[] {
  return san.map((moveSan, i) => {
    const side: MoveEval["side"] = i % 2 === 0 ? "white" : "black";
    const s = side === "white" ? 1 : -1;
    const before = W[i];
    const after = i + 1 < W.length ? W[i + 1] : opts.finalEval;
    const cpLoss = Math.max(0, Math.round(s * (before - after)));
    const clock =
      side === "black" && opts.blackClocks
        ? (opts.blackClocks[(i - 1) / 2] ?? null)
        : side === "white"
          ? 600 - Math.floor(i / 2) * 6
          : null;
    return {
      ply: i,
      move_san: moveSan,
      side,
      eval_white: before,
      cp_loss: cpLoss,
      phase: phaseOf(i, opts.openingEnd, opts.endgameStart),
      accuracy: moveAccuracy(s, before, after),
      clock_seconds: clock,
    } satisfies MoveEval;
  });
}

function userAccuracy(evals: MoveEval[], color: "white" | "black"): number {
  const rows = evals.filter((e) => e.side === color && e.accuracy !== null);
  if (rows.length === 0) return 0;
  const mean = rows.reduce((acc, r) => acc + (r.accuracy ?? 0), 0) / rows.length;
  return Math.round(mean * 10) / 10;
}

function phaseAccuracy(evals: MoveEval[], color: "white" | "black", phase: MoveEval["phase"]): number {
  const rows = evals.filter((e) => e.side === color && e.phase === phase && e.accuracy !== null);
  if (rows.length === 0) return 0;
  const mean = rows.reduce((acc, r) => acc + (r.accuracy ?? 0), 0) / rows.length;
  return Math.round(mean * 10) / 10;
}

// ---------------------------------------------------------------------------
// Game 1 — the featured game (Opera Game, user plays Black and loses)
// ---------------------------------------------------------------------------

const G1_SAN = [
  "e4", "e5", "Nf3", "d6", "d4", "Bg4", "dxe5", "Bxf3", "Qxf3", "dxe5",
  "Bc4", "Nf6", "Qb3", "Qe7", "Nc3", "c6", "Bg5", "b5", "Nxb5", "cxb5",
  "Bxb5+", "Nbd7", "O-O-O", "Rd8", "Rxd7", "Rxd7", "Rd1", "Qe6", "Bxd7+", "Nxd7",
  "Qb8+", "Nxb8", "Rd8#",
];

// eval_white before each ply (centipawns; mate encoded ±(10000-10N))
const G1_W = [
  25, 30, 30, 35, 25, 30, 20, 35, 15, 20,
  25, 30, 45, 40, 35, 40, 35, 60, 220, 210,
  250, 260, 300, 320, 700, 750, 800, 850, 1500, 6000,
  6000, 9990, 9990,
];

const G1_BLACK_CLOCKS = [600, 588, 575, 560, 548, 530, 515, 498, 480, 445, 412, 300, 245, 112, 96, 88];

export const featuredEvals: MoveEval[] = buildEvals(G1_SAN, G1_W, {
  openingEnd: 16,
  endgameStart: 28,
  finalEval: 10000,
  blackClocks: G1_BLACK_CLOCKS,
});

export const featuredMoments: Moment[] = [
  {
    ply: 17,
    move_number: 9,
    side: "black",
    played_move_san: "b5",
    best_move_san: "Be7",
    best_move_uci: "f8e7",
    cp_loss: 160,
    moment_type: "strategic",
    primary_tag: "development lag",
    concept_tags: ["development lag"],
    under_time_pressure: false,
    clock_seconds: 480,
    title: "Development lag: b5",
    explanation:
      "You played b5. Be7 was stronger — it completes your development and keeps the king safe, while pushing the b-pawn left the knight on f6 exposed to Nxb5 ideas. Estimated cost: 1.6 pawns.",
  },
  {
    ply: 23,
    move_number: 12,
    side: "black",
    played_move_san: "Rd8",
    best_move_san: "Qd7",
    best_move_uci: "e7d7",
    cp_loss: 380,
    moment_type: "tactical",
    primary_tag: "pin",
    concept_tags: ["pin", "fork"],
    under_time_pressure: false,
    clock_seconds: 300,
    title: "Missed Qd7!",
    explanation:
      "You played Rd8. Qd7 was stronger — it kept the queen connected to the defence of d7 and avoided the pin along the d-file, because after Rxd7 the fork on d7 wins material. Estimated cost: 3.8 pawns.",
  },
  {
    ply: 27,
    move_number: 14,
    side: "black",
    played_move_san: "Qe6",
    best_move_san: "Qd6",
    best_move_uci: "e7d6",
    cp_loss: 650,
    moment_type: "time_pressure",
    primary_tag: "time pressure",
    concept_tags: ["time pressure", "hanging piece"],
    under_time_pressure: true,
    clock_seconds: 112,
    title: "Blunder under time pressure",
    explanation:
      "You played Qe6 with under two minutes on the clock. Qd6 was stronger — Bxd7+ hits king and queen at the same time and wins the queen. Estimated cost: 6.5 pawns.",
  },
];

export const featuredNarrative = {
  text: [
    "The game began quietly: after 1.e4 e5 2.Nf3 d6 3.d4 Bg4 4.dxe5 Bxf3 5.Qxf3 dxe5 you had traded a bishop for a knight and reached a solid Philidor structure. Your opponent grabbed space in the centre and castled long, while your pieces clustered on the kingside. Through move eight the evaluation barely moved — both sides developed, and the game looked balanced.",
    "The turning point came when you pushed 9...b5 and, after 10.Nxb5 cxb5 11.Bxb5+, your king lost the safety of a quiet centre. 12...Rd8 was the second mistake: once the rook arrived on d8, 13.Rxd7 crashed through and the open d-file spelled disaster; the fork after Bxd7+ a few moves later won your queen. You were already short of time by then, and the constant pressure forced errors.",
    "In the final phase your position collapsed quickly: after 14...Qe6 15.Bxd7+ your queen was lost, and Morphy's 16.Qb8+!! Nxb8 17.Rd8# finished the game with a mating net. The verdict is simple — you were never outplayed in the opening; you lost the game in a five-move window where development lag, a pin on the d-file and a rushed queen move under time pressure decided everything.",
  ].join("\n\n"),
  generated_at: "2026-10-12T18:41:00Z",
};

const g1Evals = featuredEvals;

export const featuredGame: Game = {
  id: "g1",
  source: "lichess",
  result: "loss",
  player_color: "black",
  opponent_username: "bob",
  user_rating: 1452,
  opponent_rating: 1498,
  opening_name: "Philidor Defence",
  eco_code: "C41",
  time_class: "blitz",
  time_control: "600+5",
  played_at: "2026-10-12T18:22:00Z",
  num_moves: 17,
  analysis_status: "done",
  user_accuracy: userAccuracy(g1Evals, "black"),
  acc_opening: phaseAccuracy(g1Evals, "black", "opening"),
  acc_middlegame: phaseAccuracy(g1Evals, "black", "middlegame"),
  acc_endgame: phaseAccuracy(g1Evals, "black", "endgame"),
  primary_tag: "pin",
};

// ---------------------------------------------------------------------------
// Game 2 — Scholar's Mate (user plays White and wins)
// ---------------------------------------------------------------------------

const G2_SAN = ["e4", "e5", "Bc4", "Nc6", "Qh5", "Nf6", "Qxf7#"];
const G2_W = [25, 20, 30, 25, 60, 40, 900];
const g2Evals = buildEvals(G2_SAN, G2_W, {
  openingEnd: 12,
  endgameStart: 12,
  finalEval: 10000,
});

const g2Moments: Moment[] = [
  {
    ply: 5,
    move_number: 3,
    side: "black",
    played_move_san: "Nf6",
    best_move_san: "g6",
    best_move_uci: "g7g6",
    cp_loss: 860,
    moment_type: "tactical",
    primary_tag: "hanging piece",
    concept_tags: ["hanging piece", "missed mate"],
    under_time_pressure: false,
    clock_seconds: 288,
    title: "Missed g6!",
    explanation:
      "Your opponent played Nf6. g6 was necessary — it chased the queen before the f7 square was attacked twice, because Qxf7# is mate. Estimated cost: 8.6 pawns.",
  },
];

export const scholarsGame: Game = {
  id: "g2",
  source: "chess_com",
  result: "win",
  player_color: "white",
  opponent_username: "knightrider88",
  user_rating: 1452,
  opponent_rating: 1387,
  opening_name: "Bishop's Opening",
  eco_code: "C23",
  time_class: "blitz",
  time_control: "300+0",
  played_at: "2026-10-10T20:05:00Z",
  num_moves: 4,
  analysis_status: "done",
  user_accuracy: userAccuracy(g2Evals, "white"),
  acc_opening: phaseAccuracy(g2Evals, "white", "opening"),
  acc_middlegame: phaseAccuracy(g2Evals, "white", "middlegame"),
  acc_endgame: phaseAccuracy(g2Evals, "white", "endgame"),
  primary_tag: "hanging piece",
};

// ---------------------------------------------------------------------------
// Game 3 — a quiet Italian draw (user plays White)
// ---------------------------------------------------------------------------

const G3_SAN = [
  "e4", "e5", "Nf3", "Nc6", "Bc4", "Bc5", "d3", "Nf6", "Nc3", "d6",
  "Bg5", "h6", "Bxf6", "Qxf6", "Nd5", "Qd8", "c3", "Be6", "O-O",
];
const G3_W = [
  25, 30, 28, 30, 32, 30, 26, 25, 24, 22, 20, 22, 18, 20, 24, 22, 26, 25, 27,
];
const g5Evals = buildEvals(G3_SAN, G3_W, {
  openingEnd: 12,
  endgameStart: 19,
  finalEval: 0,
});

const g5Moments: Moment[] = [
  {
    ply: 11,
    move_number: 6,
    side: "black",
    played_move_san: "h6",
    best_move_san: "Be6",
    best_move_uci: "c5e6",
    cp_loss: 120,
    moment_type: "strategic",
    primary_tag: "rook activation",
    concept_tags: ["rook activation"],
    under_time_pressure: false,
    clock_seconds: 512,
    title: "Rook activation: h6",
    explanation:
      "Your opponent played h6. Be6 was stronger — trading the light-squared bishop and connecting the rooks keeps the initiative, while h6 only loosens the kingside. Estimated cost: 1.2 pawns.",
  },
];

export const italianGame: Game = {
  id: "g3",
  source: "lichess",
  result: "draw",
  player_color: "white",
  opponent_username: "quietstorm",
  user_rating: 1449,
  opponent_rating: 1455,
  opening_name: "Italian Game",
  eco_code: "C50",
  time_class: "rapid",
  time_control: "600+5",
  played_at: "2026-10-07T09:14:00Z",
  num_moves: 10,
  analysis_status: "done",
  user_accuracy: userAccuracy(g5Evals, "white"),
  acc_opening: phaseAccuracy(g5Evals, "white", "opening"),
  acc_middlegame: phaseAccuracy(g5Evals, "white", "middlegame"),
  acc_endgame: phaseAccuracy(g5Evals, "white", "endgame"),
  primary_tag: "rook activation",
};

// ---------------------------------------------------------------------------
// Games list (all analysis states represented)
// ---------------------------------------------------------------------------

export const mockGames: Game[] = [
  featuredGame,
  scholarsGame,
  {
    id: "g4",
    source: "chess_com",
    result: "loss",
    player_color: "black",
    opponent_username: "tactical_tim",
    user_rating: 1444,
    opponent_rating: 1620,
    opening_name: "Sicilian Defence",
    eco_code: "B20",
    time_class: "blitz",
    time_control: "300+2",
    played_at: "2026-10-05T21:40:00Z",
    num_moves: 34,
    analysis_status: "failed",
    analysis_error: "stockfish: timeout on position 42 — analysis failed",
    user_accuracy: null,
    acc_opening: null,
    acc_middlegame: null,
    acc_endgame: null,
    primary_tag: null,
  },
  {
    id: "g5",
    source: "lichess",
    result: "win",
    player_color: "white",
    opponent_username: "endgame_emma",
    user_rating: 1441,
    opponent_rating: 1502,
    opening_name: "Queen's Gambit Declined",
    eco_code: "D37",
    time_class: "rapid",
    time_control: "900+10",
    played_at: "2026-10-04T18:02:00Z",
    num_moves: 47,
    analysis_status: "pending",
    user_accuracy: null,
    acc_opening: null,
    acc_middlegame: null,
    acc_endgame: null,
    primary_tag: null,
  },
  italianGame,
];

// ---------------------------------------------------------------------------
// Details (every "done" game has a viewable detail)
// ---------------------------------------------------------------------------

const g5Detail: GameDetail = {
  game: italianGame,
  narrative: {
    text: [
      "You opened with the Italian and the first ten moves were a model of clean development: 2.Nf3, 3.Bc4 and 5.Nc3 all came naturally, and after 4.d3 you kept a flexible pawn structure. Neither side found anything concrete; the evaluation stayed inside a third of a pawn.",
      "The only flicker came when your opponent weakened the kingside with 11...h6 — a small inaccuracy, since it loosens the pawns in front of the king while offering no attacking gain. Your 12.Bxf6 and 13.Nd5 kept the slight edge, but no forcing continuation was on the board.",
      "The endgame never arrived: you both agreed a draw in a balanced middlegame. Verdict: a sound, unspectacular game — your development was clean and you avoided unnecessary risks. For a next step, consider keeping queens on in such positions: your minor-piece activity was the one thing promising more play.",
    ].join("\n\n"),
    generated_at: "2026-10-07T09:31:00Z",
  },
  evals: g5Evals,
  moments: g5Moments,
};

export function getMockDetail(id: string): GameDetail | null {
  if (id === "g1") {
    return {
      game: featuredGame,
      narrative: featuredNarrative,
      evals: featuredEvals,
      moments: featuredMoments,
    };
  }
  if (id === "g2") {
    return {
      game: scholarsGame,
      narrative: {
        text: [
          "You played the Bishop's Opening and developed with a clear plan: e4, Bc4, Qh5. Black answered calmly at first, but the knight on c6 was never able to defend f7 in time.",
          "The game turned on the very first contact: 3...Nf6 walked into Qxf7#. g6 had to be played to chase the queen — once that was skipped, the mate was unavoidable.",
          "There is no endgame to speak of. Verdict: you converted a simple trap, but the lesson is black's, not yours — a two-move tactic ends games, and f7 was attacked twice.",
        ].join("\n\n"),
        generated_at: "2026-10-10T20:09:00Z",
      },
      evals: g2Evals,
      moments: g2Moments,
    };
  }
  if (id === "g3") return g5Detail;
  return null;
}

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

export const mockDashboard: Dashboard = {
  window_days: 30,
  stats: {
    games_analyzed: 42,
    games_delta: 12,
    win_rate: 52.4,
    win_rate_delta: 3.1,
    avg_accuracy: 74.2,
    accuracy_delta: null,
    elo_change: 38,
  },
  weaknesses: [
    {
      tag: "pin",
      label: "Pin",
      description: "You keep allowing piece pins that cost material.",
      elo_cost: 38,
      occurrences: 9,
    },
    {
      tag: "rook activation",
      label: "Rook activation",
      description: "Your rooks stay on closed files in the middlegame.",
      elo_cost: 31,
      occurrences: 7,
    },
    {
      tag: "hanging piece",
      label: "Hanging piece",
      description: "Undefended pieces keep dropping to simple captures.",
      elo_cost: 26,
      occurrences: 11,
    },
    {
      tag: "fork",
      label: "Fork",
      description: "You miss — and allow — knight and queen forks.",
      elo_cost: 19,
      occurrences: 5,
    },
    {
      tag: "time pressure",
      label: "Time pressure",
      description: "Your accuracy collapses under three minutes on the clock.",
      elo_cost: 14,
      occurrences: 8,
    },
  ],
  phase_accuracy: { opening: 86.4, middlegame: 72.1, endgame: null },
  pattern: {
    kind: "time_pressure_drop",
    headline: "Your accuracy drops under 3 minutes",
    detail: "78% with time to think, 61% when the clock is under 3 minutes.",
    cta_concept: "time pressure",
  },
};

export const mockProgress: ProgressRow[] = [
  { concept: "pin", label: "Pin", attempts: 25, solved: 17, solve_rate: 68, trend: 8, previous_rate: 60 },
  { concept: "fork", label: "Fork", attempts: 20, solved: 11, solve_rate: 55, trend: 5, previous_rate: 50 },
  { concept: "hanging piece", label: "Hanging piece", attempts: 31, solved: 22, solve_rate: 71, trend: 3, previous_rate: 68 },
  { concept: "rook activation", label: "Rook activation", attempts: 12, solved: 6, solve_rate: 48, trend: -4, previous_rate: 52 },
  { concept: "time pressure", label: "Time pressure", attempts: 16, solved: 10, solve_rate: 62, trend: 2, previous_rate: 60 },
];

// ---------------------------------------------------------------------------
// Training queue — 10 puzzles. Positions and lines are verified by
// `npm run validate:mocks` (chess.js) so every solution is actually legal.
// ---------------------------------------------------------------------------

export const mockPuzzles: Puzzle[] = [
  {
    id: "pz01",
    fen: "7k/6pp/8/8/8/8/8/4R1K1 w - - 0 1",
    solution_uci: ["e1e8"],
    user_moves: [0],
    rating: 1180,
    themes: ["backRankMate", "mateIn1"],
  },
  {
    id: "pz02",
    fen: "r3k3/8/8/1N6/8/8/8/4K3 w - - 0 1",
    solution_uci: ["b5c7", "e8d8", "c7a8"],
    user_moves: [0, 2],
    rating: 1320,
    themes: ["fork"],
  },
  {
    id: "pz03",
    fen: "4k2r/8/8/8/3Q4/8/8/6K1 w - - 0 1",
    solution_uci: ["d4h8", "e8e7"],
    user_moves: [0],
    rating: 1240,
    themes: ["hangingPiece", "doubleAttack"],
  },
  {
    id: "pz04",
    fen: "6k1/5ppp/8/8/8/8/8/1R4K1 w - - 0 1",
    solution_uci: ["b1b8"],
    user_moves: [0],
    rating: 1100,
    themes: ["mateIn1", "backRankMate"],
  },
  {
    id: "pz05",
    fen: "6k1/8/8/8/8/8/6q1/6RK w - - 0 1",
    solution_uci: ["g1g2"],
    user_moves: [0],
    rating: 1260,
    themes: ["skewer", "endgame"],
  },
  {
    id: "pz06",
    fen: "3q2k1/8/8/8/8/1B6/8/3R1K2 w - - 0 1",
    solution_uci: ["b3e6", "g8h8", "d1d8"],
    user_moves: [0, 2],
    rating: 1470,
    themes: ["discoveredAttack"],
  },
  {
    id: "pz07",
    fen: "3k4/8/5n2/6B1/8/8/8/4K3 w - - 0 1",
    solution_uci: ["g5f6", "d8e8"],
    user_moves: [0],
    rating: 1380,
    themes: ["pin"],
  },
  {
    id: "pz08",
    fen: "r5k1/5ppp/8/3Q4/8/8/8/6K1 w - - 0 1",
    solution_uci: ["d5a8"],
    user_moves: [0],
    rating: 1290,
    themes: ["hangingPiece", "endgame"],
  },
  {
    id: "pz09",
    fen: "8/P6k/8/8/8/8/8/6K1 w - - 0 1",
    solution_uci: ["a7a8q", "h7g7"],
    user_moves: [0],
    rating: 1050,
    themes: ["promotion", "endgame"],
  },
  {
    id: "pz10",
    fen: "4k3/8/q3N3/8/8/8/8/6K1 w - - 0 1",
    solution_uci: ["e6c7", "e8e7", "c7a6"],
    user_moves: [0, 2],
    rating: 1440,
    themes: ["fork"],
  },
];
