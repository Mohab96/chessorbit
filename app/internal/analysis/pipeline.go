package analysis

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/notnil/chess"

	"postmortem/internal/engine"
	"postmortem/internal/model"
)

type Options struct {
	MaxPlies int // 0 = analyze the whole game (dev can shorten)
}

type Result struct {
	Evals          []model.MoveEval
	Moments        []model.Moment
	NumMoves       int
	Accuracy       *float64
	AccOpening     *float64
	AccMiddlegame  *float64
	AccEndgame     *float64
	BishopPairUser *bool
	OCB            *bool
}

// Analyze evaluates every position of the game with Stockfish and derives
// per-move evals, phases, critical moments, concept tags and accuracy.
//
// userColor is "white" or "black" ("" defaults to white).
func Analyze(ctx context.Context, eng *engine.Engine, pgn, userColor string, opts Options) (*Result, error) {
	opt, err := chess.PGN(strings.NewReader(pgn))
	if err != nil {
		return nil, fmt.Errorf("parse pgn: %w", err)
	}
	game := chess.NewGame(opt)
	positions := game.Positions()
	moves := game.Moves()
	n := len(moves)
	if n == 0 {
		return nil, errors.New("game has no moves")
	}
	if userColor != "white" && userColor != "black" {
		userColor = "white"
	}
	userIsWhite := userColor == "white"

	evalCount := n
	if opts.MaxPlies > 0 && opts.MaxPlies < n {
		evalCount = opts.MaxPlies
	}

	// ---- Step 1: engine evaluation of every position 0..evalCount-1 ----
	W := make([]int, 0, evalCount) // white POV
	bestMoves := make([]*chess.Move, 0, evalCount)
	for i := 0; i < evalCount; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ev, err := eng.EvalFEN(positions[i].String())
		if err != nil {
			return nil, fmt.Errorf("eval ply %d: %w", i, err)
		}
		score := ev.CP
		if ev.HasMate {
			score = MateToCP(ev.Mate)
		}
		W = append(W, ToWhite(score, positions[i].Turn() == chess.White))
		bestMoves = append(bestMoves, matchMove(positions[i], ev.BestMove))
	}
	terminal := terminalEval(game, W)
	wAfter := func(ply int) int {
		if ply+1 < evalCount {
			return W[ply+1]
		}
		if ply+1 == n {
			return terminal
		}
		return W[ply] // truncated dev analysis boundary
	}

	phases := PlyPhases(positions)
	clocks := ParseClocks(pgn)
	clockAt := func(ply int) *int {
		if ply < len(clocks) {
			return clocks[ply]
		}
		return nil
	}

	// ---- Steps 2-4: per-ply data ----
	evals := make([]model.MoveEval, 0, evalCount)
	computed := make([]ComputedPly, 0, evalCount)
	seenPieceType := map[chess.Color]map[chess.PieceType]int{
		chess.White: {}, chess.Black: {},
	}

	for i := 0; i < evalCount; i++ {
		moverIsWhite := i%2 == 0
		mover := chess.White
		side := "white"
		if !moverIsWhite {
			mover = chess.Black
			side = "black"
		}
		s := 1
		if !moverIsWhite {
			s = -1
		}
		wa := wAfter(i)
		cpLoss := CpLoss(moverIsWhite, W[i], wa)
		beforeMover := s * W[i]
		afterMover := s * wa

		missedMate, mateInN := false, 0
		if beforeMover >= MateThreshold {
			if afterMover < MateThreshold {
				missedMate = true
				mateInN = (MateBase - beforeMover) / 10
			}
		}

		phase := phases[i]
		acc := MoveAccuracy(beforeMover, afterMover)

		e := model.MoveEval{
			Ply: i, MoveNumber: i/2 + 1, Side: side,
			FenBefore: positions[i].String(),
			MoveUCI:   uciOf(moves[i]), MoveSAN: sanOf(positions[i], moves[i]),
			EvalWhiteBefore: W[i], EvalWhiteAfter: wa,
			CpLoss: cpLoss, Phase: phase, ClockSeconds: clockAt(i), Accuracy: acc,
		}
		if bm := bestMoves[i]; bm != nil {
			u, sn := uciOf(bm), sanOf(positions[i], bm)
			e.BestMoveUCI, e.BestMoveSAN = &u, &sn
		}
		evals = append(evals, e)

		computed = append(computed, ComputedPly{
			Ply: i, CpLoss: cpLoss, MissedMate: missedMate, MateInN: mateInN,
			MoverIsWhite: moverIsWhite, EvalBeforeMover: beforeMover,
			EvalAfterMover: afterMover, Phase: phase, ClockSeconds: clockAt(i),
		})

		// tempo-loss bookkeeping: did THIS side move this piece type before?
		if p := positions[i].Board().Piece(moves[i].S1()); p != chess.NoPiece {
			seenPieceType[mover][p.Type()]++
		}
	}

	// ---- Step 5: critical moments with tags ----
	// Only the requesting user's own moves become moments (opponent mistakes
	// are not actionable), and non-max suppression must consider only those.
	userPlies := make([]ComputedPly, 0, len(computed)/2+1)
	for _, cp := range computed {
		if cp.MoverIsWhite == userIsWhite {
			userPlies = append(userPlies, cp)
		}
	}
	var moments []model.Moment
	negativePlies := make(map[int]bool)
	for _, ply := range SelectMomentPlies(userPlies) {
		negativePlies[ply] = true
		cp := computed[ply]
		mover := chess.White
		if !cp.MoverIsWhite {
			mover = chess.Black
		}
		var bestMove *chess.Move
		var bestAfter *chess.Position
		if ply < len(bestMoves) && bestMoves[ply] != nil {
			bestMove = bestMoves[ply]
			if uciOf(bestMove) == uciOf(moves[ply]) {
				bestAfter = positions[ply+1]
			} else {
				bestAfter = positions[ply].Update(bestMove)
			}
		}
		// did the mover move this piece type before this ply?
		ptMovedBefore := false
		if p := positions[ply].Board().Piece(moves[ply].S1()); p != chess.NoPiece {
			ptMovedBefore = seenPieceTypeBefore(moves, positions, mover, ply, p.Type())
		}

		tc := &TagContext{
			Before: positions[ply], After: positions[ply+1], PlayedMove: moves[ply],
			Mover: mover, BestMove: bestMove, BestAfter: bestAfter,
			Phase: cp.Phase, Clock: cp.ClockSeconds, MissedMate: cp.MissedMate, MateInN: cp.MateInN,
			PieceTypeMovedBefore: ptMovedBefore,
		}
		decision := ClassifyEvent(tc, cp.CpLoss)
		underTP := cp.ClockSeconds != nil && *cp.ClockSeconds < TimePressureSeconds
		mtype := ClassifyMoment([]string{decision.Tag}, cp.Phase, underTP)

		playedSAN := sanOf(positions[ply], moves[ply])
		bestSAN := ""
		if bestMove != nil {
			bestSAN = sanOf(positions[ply], bestMove)
		}
		m := model.Moment{
			Ply: ply, MoveNumber: ply/2 + 1, Side: sideOf(cp.MoverIsWhite),
			PlayedMoveUCI: uciOf(moves[ply]), PlayedMoveSAN: playedSAN,
			CpLoss: cp.CpLoss, MomentType: mtype,
			Tag: decision.Tag, EventType: decision.EventType, ResponsiblePlayer: ResponsibleUser,
			EvalImpact: decision.EvalImpact, Severity: decision.Severity,
			UnderTimePressure: underTP, ClockSeconds: cp.ClockSeconds, Phase: cp.Phase,
			Title:       MomentTitle(mtype, decision.Tag, decision.EventType, playedSAN, bestSAN, ply/2+1, cp.MateInN),
			Explanation: MomentExplanation(playedSAN, bestSAN, decision.Tag, decision.EventType, cp.CpLoss),
		}
		if bestMove != nil {
			u := uciOf(bestMove)
			m.BestMoveUCI, m.BestMoveSAN = &u, &bestSAN
		}
		moments = append(moments, m)
	}

	// Positive events are stored separately from mistakes so executed
	// tactics feed the strengths profile without ever inflating weaknesses.
	// A clean move can only be a strength; a move already selected as a
	// critical mistake is never counted as a success too.
	var successes []model.Moment
	for _, cp := range userPlies {
		if negativePlies[cp.Ply] || cp.MissedMate || cp.CpLoss >= CriticalCPThreshold {
			continue
		}
		mover := chess.White
		if !cp.MoverIsWhite {
			mover = chess.Black
		}
		tc := &TagContext{
			Before: positions[cp.Ply], After: positions[cp.Ply+1], PlayedMove: moves[cp.Ply],
			Mover: mover, Phase: cp.Phase, Clock: cp.ClockSeconds,
		}
		tag := SuccessTag(tc)
		if tag == "" {
			continue
		}
		underTP := cp.ClockSeconds != nil && *cp.ClockSeconds < TimePressureSeconds
		mtype := ClassifyMoment([]string{tag}, cp.Phase, underTP)
		playedSAN := sanOf(positions[cp.Ply], moves[cp.Ply])
		gain := maxInt(cp.EvalAfterMover-cp.EvalBeforeMover, 0)
		if gain < CriticalCPThreshold {
			continue
		}
		decision := SuccessDecision(tag, gain)
		successes = append(successes, model.Moment{
			Ply: cp.Ply, MoveNumber: cp.Ply/2 + 1, Side: sideOf(cp.MoverIsWhite),
			PlayedMoveUCI: uciOf(moves[cp.Ply]), PlayedMoveSAN: playedSAN,
			CpLoss: 0, MomentType: mtype,
			Tag: decision.Tag, EventType: decision.EventType, ResponsiblePlayer: ResponsibleUser,
			EvalImpact: decision.EvalImpact, Severity: decision.Severity,
			UnderTimePressure: underTP, ClockSeconds: cp.ClockSeconds, Phase: cp.Phase,
			Title:       MomentTitle(mtype, decision.Tag, decision.EventType, playedSAN, "", cp.Ply/2+1, 0),
			Explanation: MomentExplanation(playedSAN, "", decision.Tag, decision.EventType, 0),
		})
	}
	if len(successes) > MaxSuccessMomentsStored {
		sort.SliceStable(successes, func(i, j int) bool {
			return successes[i].EvalImpact > successes[j].EvalImpact
		})
		successes = successes[:MaxSuccessMomentsStored]
	}
	sort.SliceStable(successes, func(i, j int) bool { return successes[i].Ply < successes[j].Ply })
	moments = append(moments, successes...)
	sort.SliceStable(moments, func(i, j int) bool { return moments[i].Ply < moments[j].Ply })

	// ---- Accuracy aggregates for the requesting user ----
	// Lichess's method: weigh each of the user's moves by how volatile the
	// position was, then mix the weighted mean with the harmonic mean so a
	// single disaster in a sharp position drags the score down properly.
	// winSeq[0] is the win% before move 1; winSeq[i+1] the win% after ply i.
	winSeq := make([]float64, 0, len(evals)+1)
	winSeq = append(winSeq, winPct(W[0]))
	for i := range evals {
		winSeq = append(winSeq, winPct(wAfter(i)))
	}
	res := &Result{Evals: evals, Moments: moments, NumMoves: (n + 1) / 2}
	res.Accuracy, res.AccOpening, res.AccMiddlegame, res.AccEndgame =
		AggregateAccuracies(evals, phases, winSeq, userColor)

	// ---- Game-level pattern flags ----
	openIdx := minInt(OpeningMaxPly, n)
	userColorC := chess.Black
	if userIsWhite {
		userColorC = chess.White
	}
	bp := countBishops(positions[openIdx].Board(), userColorC) >= 2
	res.BishopPairUser = &bp

	endIdx := minInt(EndgameStart(positions), n)
	ocb := oppositeColorBishops(positions[endIdx].Board())
	res.OCB = &ocb

	return res, nil
}

func sideOf(white bool) string {
	if white {
		return "white"
	}
	return "black"
}

// seenPieceTypeBefore reports whether the mover moved a piece of the given
// type at any earlier ply.
func seenPieceTypeBefore(moves []*chess.Move, positions []*chess.Position, mover chess.Color, upto int, t chess.PieceType) bool {
	for i := 0; i < upto; i++ {
		if positions[i].Turn() != mover {
			continue
		}
		if p := positions[i].Board().Piece(moves[i].S1()); p != chess.NoPiece && p.Type() == t {
			return true
		}
	}
	return false
}

// matchMove finds the legal move at pos matching a UCI string like "e2e4" or
// "e7e8q". Returns nil when no match.
func matchMove(pos *chess.Position, uci string) *chess.Move {
	uci = strings.ToLower(strings.TrimSpace(uci))
	if uci == "" || len(uci) < 4 {
		return nil
	}
	for _, m := range pos.ValidMoves() {
		if uciOf(m) == uci {
			return m
		}
	}
	return nil
}

func sanOf(pos *chess.Position, m *chess.Move) string {
	if m == nil {
		return ""
	}
	return chess.AlgebraicNotation{}.Encode(pos, m)
}

// terminalEval gives the White-perspective eval of the final position.
// Checkmate is ±MateBase; draws are 0; resignation/timeouts keep the last eval.
func terminalEval(g *chess.Game, W []int) int {
	method, outcome := g.Method(), g.Outcome()
	switch {
	case method == chess.Checkmate && outcome == chess.WhiteWon:
		return MateBase
	case method == chess.Checkmate && outcome == chess.BlackWon:
		return -MateBase
	case outcome == chess.Draw:
		return 0
	default:
		if len(W) == 0 {
			return 0
		}
		return W[len(W)-1]
	}
}

var clkRe = regexp.MustCompile(`\[%clk\s+(\d+):(\d{1,2}):(\d{1,2})\]`)

// ParseClocks extracts per-ply clock annotations ([%clk H:MM:SS]) from the raw
// PGN movetext, in order. Missing annotations leave nil holes at the end only;
// we index align to plies and tolerate short results.
func ParseClocks(pgn string) []*int {
	ms := clkRe.FindAllStringSubmatch(pgn, -1)
	out := make([]*int, 0, len(ms))
	for _, m := range ms {
		h, _ := strconv.Atoi(m[1])
		mm, _ := strconv.Atoi(m[2])
		ss, _ := strconv.Atoi(m[3])
		v := h*3600 + mm*60 + ss
		out = append(out, &v)
	}
	return out
}

func countBishops(b *chess.Board, c chess.Color) int {
	n := 0
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p != chess.NoPiece && p.Type() == chess.Bishop && p.Color() == c {
			n++
		}
	}
	return n
}

// oppositeColorBishops: exactly two bishops on the board, one per side, on
// different colored squares.
func oppositeColorBishops(b *chess.Board) bool {
	type bs struct {
		color  chess.Color
		square chess.Square
	}
	var bishops []bs
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p != chess.NoPiece && p.Type() == chess.Bishop {
			bishops = append(bishops, bs{p.Color(), sq})
		}
	}
	if len(bishops) != 2 {
		return false
	}
	return bishops[0].color != bishops[1].color && squareColor(bishops[0].square) != squareColor(bishops[1].square)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
