// Package fixtures exports analyzed demo games to committed JSON files so
// `make seed` can populate a demo account without running Stockfish.
package fixtures

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"chessorbit/internal/analysis"
	"chessorbit/internal/model"
	"chessorbit/internal/store"
)

// Game is the on-disk fixture format: everything needed to rebuild one game
// (rows + analysis result) without the engine.
type Game struct {
	Slug             string     `json:"slug"`
	PGN              string     `json:"pgn"`
	Source           string     `json:"source"`
	ExternalID       string     `json:"external_id"`
	Result           *string    `json:"result"`
	PlayerColor      string     `json:"player_color"`
	OpponentUsername *string    `json:"opponent_username"`
	UserRating       *int       `json:"user_rating"`
	OpponentRating   *int       `json:"opponent_rating"`
	TimeClass        *string    `json:"time_class"`
	TimeControl      *string    `json:"time_control"`
	OpeningName      *string    `json:"opening_name"`
	ECOCode          *string    `json:"eco_code"`
	NumMoves         int        `json:"num_moves"`
	PlayedDaysAgo    int        `json:"played_days_ago"`
	Accuracy         *float64   `json:"accuracy"`
	AccOpening       *float64   `json:"acc_opening"`
	AccMiddlegame    *float64   `json:"acc_middlegame"`
	AccEndgame       *float64   `json:"acc_endgame"`
	BishopPairUser   *bool      `json:"bishop_pair_user"`
	OCB              *bool      `json:"ocb"`
	Narrative        *Narrative `json:"narrative,omitempty"`
	Evals            []Eval     `json:"evals"`
	Moments          []Moment   `json:"moments"`
}

type Eval struct {
	Ply             int     `json:"ply"`
	MoveNumber      int     `json:"move_number"`
	Side            string  `json:"side"`
	FenBefore       string  `json:"fen_before"`
	MoveUCI         string  `json:"move_uci"`
	MoveSAN         string  `json:"move_san"`
	BestMoveUCI     *string `json:"best_move_uci,omitempty"`
	BestMoveSAN     *string `json:"best_move_san,omitempty"`
	EvalWhiteBefore int     `json:"eval_white"`
	EvalWhiteAfter  int     `json:"eval_white_after"`
	CpLoss          int     `json:"cp_loss"`
	Phase           string  `json:"phase"`
	ClockSeconds    *int    `json:"clock_seconds,omitempty"`
	Accuracy        float64 `json:"accuracy"`
}

type Moment struct {
	Ply               int     `json:"ply"`
	MoveNumber        int     `json:"move_number"`
	Side              string  `json:"side"`
	PlayedMoveUCI     string  `json:"played_move_uci"`
	PlayedMoveSAN     string  `json:"played_move_san"`
	BestMoveUCI       *string `json:"best_move_uci,omitempty"`
	BestMoveSAN       *string `json:"best_move_san,omitempty"`
	CpLoss            int     `json:"cp_loss"`
	MomentType        string  `json:"moment_type"`
	Tag               string  `json:"tag"`
	EventType         string  `json:"event_type"`
	ResponsiblePlayer string  `json:"responsible_player"`
	EvalImpact        int     `json:"eval_impact"`
	Severity          string  `json:"severity"`
	UnderTimePressure bool    `json:"under_time_pressure"`
	ClockSeconds      *int    `json:"clock_seconds,omitempty"`
	Phase             string  `json:"phase"`
	Title             string  `json:"title"`
	Explanation       string  `json:"explanation"`
	// Legacy fields accepted from fixtures exported before the single-tag
	// model. New exports never write them.
	PrimaryTag  *string  `json:"primary_tag,omitempty"`
	ConceptTags []string `json:"concept_tags,omitempty"`
}

type Narrative struct {
	Text          string  `json:"text"`
	Model         *string `json:"model,omitempty"`
	PromptVersion int     `json:"prompt_version"`
}

// ---- export ----

// Export writes every analyzed game of the user to dir as one JSON file each.
// PlayedAt is stored as days-ago so fixtures always land inside the dashboard
// window no matter when they are seeded.
func Export(ctx context.Context, st *store.Store, userID, dir string) (int, error) {
	games, _, err := st.ListGames(ctx, store.ListGamesParams{UserID: userID, PerPage: 100})
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	now := time.Now()
	n := 0
	for _, g := range games {
		if g.AnalysisStatus != "done" {
			continue
		}
		evals, err := st.GetMoveEvals(ctx, g.ID)
		if err != nil {
			return n, fmt.Errorf("evals for %s: %w", g.ID, err)
		}
		moments, err := st.GetMoments(ctx, g.ID)
		if err != nil {
			return n, fmt.Errorf("moments for %s: %w", g.ID, err)
		}
		nar, err := st.GetNarrative(ctx, g.ID)
		if err != nil {
			return n, fmt.Errorf("narrative for %s: %w", g.ID, err)
		}
		// The full PGN lives on the game row; fetch it via GetGame.
		full, err := st.GetGameAnyUser(ctx, g.ID)
		if err != nil || full == nil {
			return n, fmt.Errorf("reload game %s: %w", g.ID, err)
		}
		fg := Game{
			Slug:             slugify(full),
			PGN:              full.PGN,
			Source:           full.Source,
			Result:           full.Result,
			PlayerColor:      derefStr(full.PlayerColor, "white"),
			OpponentUsername: full.OpponentUsername,
			UserRating:       full.UserRating,
			OpponentRating:   full.OpponentRating,
			TimeClass:        full.TimeClass,
			TimeControl:      full.TimeControl,
			OpeningName:      full.OpeningName,
			ECOCode:          full.ECOCode,
			NumMoves:         derefInt(full.NumMoves, len(evals)),
			Accuracy:         full.UserAccuracy,
			AccOpening:       full.AccOpening,
			AccMiddlegame:    full.AccMiddlegame,
			AccEndgame:       full.AccEndgame,
			BishopPairUser:   full.BishopPairUser,
			OCB:              full.OCB,
			Evals:            make([]Eval, 0, len(evals)),
			Moments:          make([]Moment, 0, len(moments)),
		}
		if full.ExternalID != nil {
			fg.ExternalID = *full.ExternalID
		}
		if full.PlayedAt != nil {
			days := int(now.Sub(*full.PlayedAt).Hours() / 24)
			if days < 0 {
				days = 0
			}
			if days > 25 {
				days = 25 // keep fixtures inside the 30-day dashboard window
			}
			fg.PlayedDaysAgo = days
		}
		for _, e := range evals {
			fg.Evals = append(fg.Evals, Eval{
				Ply: e.Ply, MoveNumber: e.MoveNumber, Side: e.Side,
				FenBefore: e.FenBefore, MoveUCI: e.MoveUCI, MoveSAN: e.MoveSAN,
				BestMoveUCI: e.BestMoveUCI, BestMoveSAN: e.BestMoveSAN,
				EvalWhiteBefore: e.EvalWhiteBefore, EvalWhiteAfter: e.EvalWhiteAfter,
				CpLoss: e.CpLoss, Phase: e.Phase, ClockSeconds: e.ClockSeconds, Accuracy: e.Accuracy,
			})
		}
		for _, m := range moments {
			fg.Moments = append(fg.Moments, Moment{
				Ply: m.Ply, MoveNumber: m.MoveNumber, Side: m.Side,
				PlayedMoveUCI: m.PlayedMoveUCI, PlayedMoveSAN: m.PlayedMoveSAN,
				BestMoveUCI: m.BestMoveUCI, BestMoveSAN: m.BestMoveSAN,
				CpLoss: m.CpLoss, MomentType: m.MomentType,
				Tag: m.Tag, EventType: m.EventType, ResponsiblePlayer: m.ResponsiblePlayer,
				EvalImpact: m.EvalImpact, Severity: m.Severity,
				UnderTimePressure: m.UnderTimePressure,
				ClockSeconds:      m.ClockSeconds, Phase: m.Phase, Title: m.Title, Explanation: m.Explanation,
			})
		}
		if nar != nil {
			fg.Narrative = &Narrative{
				Text: nar.Narrative, Model: nar.Model, PromptVersion: nar.PromptVersion,
			}
		}

		path := filepath.Join(dir, fg.Slug+".json")
		buf, err := json.MarshalIndent(fg, "", "  ")
		if err != nil {
			return n, err
		}
		if err := os.WriteFile(path, append(buf, '\n'), 0o644); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func slugify(g *model.Game) string {
	base := strings.ToLower(derefStr(g.Result, "game"))
	// include a short external-id suffix to keep slugs unique
	id := derefStr(g.ExternalID, g.ID)
	if len(id) > 8 {
		id = id[len(id)-8:]
	}
	return base + "-" + strings.NewReplacer(":", "-", "/", "-").Replace(id)
}

// ---- load ----

// LoadDir reads every *.json fixture in dir, sorted by file name.
func LoadDir(dir string) ([]Game, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []Game
	for _, name := range names {
		buf, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var g Game
		if err := json.Unmarshal(buf, &g); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out = append(out, g)
	}
	return out, nil
}

// ---- seed ----

// Seed inserts the fixtures for a user. It is idempotent: games whose
// external_id already exists are skipped. Returns (inserted, skipped).
func Seed(ctx context.Context, st *store.Store, userID string, games []Game) (int, int, error) {
	inserted, skipped := 0, 0
	for _, fg := range games {
		playedAt := time.Now().AddDate(0, 0, -fg.PlayedDaysAgo)
		numMoves := fg.NumMoves
		g := &model.Game{
			UserID:           userID,
			Source:           fg.Source,
			PGN:              fg.PGN,
			Result:           fg.Result,
			OpponentUsername: fg.OpponentUsername,
			UserRating:       fg.UserRating,
			OpponentRating:   fg.OpponentRating,
			TimeClass:        fg.TimeClass,
			TimeControl:      fg.TimeControl,
			OpeningName:      fg.OpeningName,
			ECOCode:          fg.ECOCode,
			NumMoves:         &numMoves,
			PlayedAt:         &playedAt,
		}
		color := fg.PlayerColor
		g.PlayerColor = &color
		if fg.ExternalID != "" {
			ext := fg.ExternalID
			g.ExternalID = &ext
		}

		id, isNew, err := st.InsertGameIfNew(ctx, g)
		if err != nil {
			return inserted, skipped, err
		}
		if !isNew {
			skipped++
			continue
		}
		if err := st.InsertMoveEvals(ctx, id, toEvals(fg.Evals)); err != nil {
			return inserted, skipped, fmt.Errorf("insert evals for %s: %w", fg.Slug, err)
		}
		if err := st.InsertMoments(ctx, id, toMoments(fg.Moments)); err != nil {
			return inserted, skipped, fmt.Errorf("insert moments for %s: %w", fg.Slug, err)
		}
		if err := st.FinishAnalysis(ctx, id, store.AnalysisColumns{
			Accuracy:      fg.Accuracy,
			AccOpening:    fg.AccOpening,
			AccMiddlegame: fg.AccMiddlegame,
			AccEndgame:    fg.AccEndgame,
			BishopPair:    fg.BishopPairUser,
			OCB:           fg.OCB,
			OpeningName:   fg.OpeningName,
			ECOCode:       fg.ECOCode,
			NumMoves:      &numMoves,
		}); err != nil {
			return inserted, skipped, fmt.Errorf("finish analysis for %s: %w", fg.Slug, err)
		}
		if fg.Narrative != nil {
			if err := st.UpsertNarrative(ctx, id, &model.Narrative{
				Narrative:     fg.Narrative.Text,
				Model:         fg.Narrative.Model,
				PromptVersion: fg.Narrative.PromptVersion,
			}); err != nil {
				return inserted, skipped, fmt.Errorf("narrative for %s: %w", fg.Slug, err)
			}
		}
		inserted++
	}
	return inserted, skipped, nil
}

func toEvals(in []Eval) []model.MoveEval {
	out := make([]model.MoveEval, 0, len(in))
	for _, e := range in {
		out = append(out, model.MoveEval{
			Ply: e.Ply, MoveNumber: e.MoveNumber, Side: e.Side,
			FenBefore: e.FenBefore, MoveUCI: e.MoveUCI, MoveSAN: e.MoveSAN,
			BestMoveUCI: e.BestMoveUCI, BestMoveSAN: e.BestMoveSAN,
			EvalWhiteBefore: e.EvalWhiteBefore, EvalWhiteAfter: e.EvalWhiteAfter,
			CpLoss: e.CpLoss, Phase: e.Phase, ClockSeconds: e.ClockSeconds, Accuracy: e.Accuracy,
		})
	}
	return out
}

func toMoments(in []Moment) []model.Moment {
	out := make([]model.Moment, 0, len(in))
	for _, m := range in {
		tag := m.Tag
		if tag == "" {
			legacyTags := append([]string(nil), m.ConceptTags...)
			if m.PrimaryTag != nil {
				legacyTags = append(legacyTags, *m.PrimaryTag)
			}
			if primary := analysis.PrimaryTag(legacyTags); primary != nil {
				tag = *primary
			}
		}
		if tag == "" {
			continue
		}
		eventType := m.EventType
		if eventType == "" {
			eventType = analysis.EventMistake
		}
		responsible := m.ResponsiblePlayer
		if responsible == "" {
			responsible = analysis.ResponsibleUser
		}
		severity := m.Severity
		if severity == "" {
			if eventType == analysis.EventSuccess {
				severity = analysis.SeveritySuccess
			} else {
				severity = analysis.SeverityFor(m.CpLoss)
			}
		}
		impact := m.EvalImpact
		if impact == 0 && m.CpLoss > 0 {
			impact = min(m.CpLoss, analysis.CpLossCap)
		}
		out = append(out, model.Moment{
			Ply: m.Ply, MoveNumber: m.MoveNumber, Side: m.Side,
			PlayedMoveUCI: m.PlayedMoveUCI, PlayedMoveSAN: m.PlayedMoveSAN,
			BestMoveUCI: m.BestMoveUCI, BestMoveSAN: m.BestMoveSAN,
			CpLoss: m.CpLoss, MomentType: m.MomentType,
			Tag: tag, EventType: eventType, ResponsiblePlayer: responsible, EvalImpact: impact, Severity: severity,
			UnderTimePressure: m.UnderTimePressure,
			ClockSeconds:      m.ClockSeconds, Phase: m.Phase, Title: m.Title, Explanation: m.Explanation,
		})
	}
	return out
}

func derefStr(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}

func derefInt(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}
