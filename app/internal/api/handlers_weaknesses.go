package api

import (
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"chessorbit/internal/analysis"
	"chessorbit/internal/auth"
	"chessorbit/internal/store"
)

type weaknessConcept struct {
	Slug        string
	Label       string
	Category    string
	Description string
	Tags        []string
}

var weaknessCatalog = []weaknessConcept{
	{Slug: "missed_mate", Label: "Missed mate", Category: "tactical", Description: analysis.TagDescription(analysis.TagMissedMate), Tags: []string{analysis.TagMissedMate}},
	{Slug: "hanging_piece", Label: "Hanging piece", Category: "tactical", Description: analysis.TagDescription(analysis.TagHangingPiece), Tags: []string{analysis.TagHangingPiece}},
	{Slug: "fork", Label: "Fork", Category: "tactical", Description: analysis.TagDescription(analysis.TagFork), Tags: []string{analysis.TagFork}},
	{Slug: "pin", Label: "Pin", Category: "tactical", Description: analysis.TagDescription(analysis.TagPin), Tags: []string{analysis.TagPin}},
	{Slug: "skewer", Label: "Skewer", Category: "tactical", Description: analysis.TagDescription(analysis.TagSkewer), Tags: []string{analysis.TagSkewer}},
	{Slug: "discovered_attack", Label: "Discovered attack", Category: "tactical", Description: analysis.TagDescription(analysis.TagDiscoveredAttack), Tags: []string{analysis.TagDiscoveredAttack}},
	{Slug: "back_rank_weakness", Label: "Back rank weakness", Category: "tactical", Description: analysis.TagDescription(analysis.TagBackRank), Tags: []string{analysis.TagBackRank}},
	{Slug: "king_safety", Label: "King safety", Category: "positional", Description: analysis.TagDescription(analysis.TagKingSafety), Tags: []string{analysis.TagKingSafety}},
	{Slug: "pawn_structure", Label: "Pawn structure", Category: "positional", Description: "Your pawn structure creates isolated, doubled, or backward pawns.", Tags: []string{analysis.TagIsolatedPawns, analysis.TagDoubledPawns, analysis.TagBackwardPawns}},
	{Slug: "piece_activity", Label: "Piece activity", Category: "positional", Description: analysis.TagDescription(analysis.TagTrappedPiece), Tags: []string{analysis.TagTrappedPiece}},
	{Slug: "rook_activation", Label: "Rook activation", Category: "positional", Description: analysis.TagDescription(analysis.TagRookActivation), Tags: []string{analysis.TagRookActivation}},
	{Slug: "outpost", Label: "Outpost", Category: "positional", Description: analysis.TagDescription(analysis.TagOutpost), Tags: []string{analysis.TagOutpost}},
	{Slug: "time_pressure", Label: "Time pressure", Category: "positional", Description: analysis.TagDescription(analysis.TagTimePressure), Tags: []string{analysis.TagTimePressure}},
	{Slug: "calculation", Label: "Calculation", Category: "tactical", Description: analysis.TagDescription(analysis.TagCalculation), Tags: []string{analysis.TagCalculation}},
	{Slug: "tempo_loss", Label: "Tempo loss", Category: "opening", Description: analysis.TagDescription(analysis.TagTempoLoss), Tags: []string{analysis.TagTempoLoss}},
	{Slug: "development_lag", Label: "Development lag", Category: "opening", Description: analysis.TagDescription(analysis.TagDevelopmentLag), Tags: []string{analysis.TagDevelopmentLag}},
}

type weaknessWindowDTO struct {
	Key           string  `json:"key"`
	From          *string `json:"from"`
	To            string  `json:"to"`
	GamesAnalyzed int     `json:"gamesAnalyzed"`
}

type weaknessesResponseDTO struct {
	Window     weaknessWindowDTO         `json:"window"`
	Weaknesses []weaknessProfileEntryDTO `json:"weaknesses"`
	Strengths  []strengthEntryDTO        `json:"strengths"`
}

type strengthEntryDTO struct {
	Tag           string            `json:"tag"`
	Label         string            `json:"label"`
	Description   string            `json:"description"`
	Count         int               `json:"count"`
	GamesAffected int               `json:"gamesAffected"`
	Trend         *weaknessTrendDTO `json:"trend"`
}

type weaknessTrendDTO struct {
	Direction string  `json:"direction"`
	DeltaPct  float64 `json:"deltaPct"`
}

type weaknessSolveDTO struct {
	Rate     float64 `json:"rate"`
	Attempts int     `json:"attempts"`
}

type weaknessSwingDTO struct {
	Kind        string   `json:"kind"`
	Pawns       *float64 `json:"pawns,omitempty"`
	MovesToMate *int     `json:"movesToMate,omitempty"`
}

type weaknessOpponentDTO struct {
	Name   *string `json:"name"`
	Rating *int    `json:"rating"`
}

type weaknessMomentDTO struct {
	ID                string              `json:"id"`
	Headline          string              `json:"headline"`
	GameID            string              `json:"gameId"`
	Ply               int                 `json:"ply"`
	MoveNumber        int                 `json:"moveNumber"`
	UserColor         string              `json:"userColor"`
	Opponent          weaknessOpponentDTO `json:"opponent"`
	Result            string              `json:"result"`
	PlayedAt          time.Time           `json:"playedAt"`
	Phase             string              `json:"phase"`
	FENBefore         string              `json:"fenBefore"`
	PlayedSAN         string              `json:"playedSan"`
	PlayedUCI         string              `json:"playedUci"`
	BestSAN           string              `json:"bestSan"`
	BestUCI           string              `json:"bestUci"`
	Explanation       string              `json:"explanation"`
	Swing             weaknessSwingDTO    `json:"swing"`
	Tag               string              `json:"tag"`
	EventType         string              `json:"eventType"`
	ResponsiblePlayer string              `json:"responsiblePlayer"`
	Severity          string              `json:"severity"`
	EvalImpact        int                 `json:"evalImpact"`
}

type weaknessProfileEntryDTO struct {
	Concept        string             `json:"concept"`
	Label          string             `json:"label"`
	Category       string             `json:"category"`
	Description    string             `json:"description"`
	Rank           int                `json:"rank"`
	EstEloCost     int                `json:"estEloCost"`
	ImpactRelative float64            `json:"impactRelative"`
	MomentCount    int                `json:"momentCount"`
	MistakeCount   int                `json:"mistakeCount"`
	MissedCount    int                `json:"missedCount"`
	GamesAffected  int                `json:"gamesAffected"`
	Trend          *weaknessTrendDTO  `json:"trend"`
	Solve          *weaknessSolveDTO  `json:"solve"`
	WorstMoment    *weaknessMomentDTO `json:"worstMoment"`
	weightedLoss   int
}

// weaknesses returns a primary-tag-only profile. The dashboard and concept
// drill-down retain their existing response shape and behavior.
func (h *Handler) weaknesses(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	q := r.URL.Query()
	windowKey := q.Get("window")
	if windowKey == "" {
		windowKey = "90d"
	}
	category := q.Get("category")
	if category == "" {
		category = "all"
	}
	days := 0
	switch windowKey {
	case "30d":
		days = 30
	case "90d":
		days = 90
	case "all":
	default:
		writeErr(w, http.StatusBadRequest, "window must be 30d, 90d, or all")
		return
	}
	if category != "all" && category != "tactical" && category != "positional" && category != "opening" {
		writeErr(w, http.StatusBadRequest, "category must be all, tactical, positional, or opening")
		return
	}

	to := time.Now().UTC()
	var from, previousFrom *time.Time
	if days > 0 {
		current := to.AddDate(0, 0, -days)
		previous := current.AddDate(0, 0, -days)
		from, previousFrom = &current, &previous
	}
	sources := weaknessStoreSources(weaknessCatalog)
	ctx := r.Context()
	aggregates, err := h.Store.WeaknessProfileAggregates(ctx, u.ID, from, previousFrom, to, sources)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	games, err := h.Store.WeaknessProfileGames(ctx, u.ID, from, previousFrom, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	worstRows, err := h.Store.WeaknessProfileMoments(ctx, u.ID, from, to, sources)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	solveRows, err := h.Store.WeaknessPuzzleSolves(ctx, u.ID, sources)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	strengthRows, err := h.Store.StrengthProfileAggregates(ctx, u.ID, from, previousFrom, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}

	items := buildWeaknesses(aggregates, worstRows, solveRows, games, days == 0, category)
	strengths := buildStrengths(strengthRows, games, days == 0)
	window := weaknessWindowDTO{Key: windowKey, To: to.Format(time.RFC3339), GamesAnalyzed: games.Current}
	if from != nil {
		f := from.Format(time.RFC3339)
		window.From = &f
	}
	writeJSON(w, http.StatusOK, weaknessesResponseDTO{Window: window, Weaknesses: items, Strengths: strengths})
}

func weaknessStoreSources(catalog []weaknessConcept) []store.WeaknessConceptSource {
	out := make([]store.WeaknessConceptSource, 0, len(catalog))
	for _, concept := range catalog {
		out = append(out, store.WeaknessConceptSource{Slug: concept.Slug, Tags: conceptAliases(concept)})
	}
	return out
}

func weaknessConceptBySlug(slug string) (weaknessConcept, bool) {
	for _, concept := range weaknessCatalog {
		if concept.Slug == slug {
			return concept, true
		}
	}
	return weaknessConcept{}, false
}

func conceptAliases(concept weaknessConcept) []string {
	aliases := append([]string{concept.Slug}, concept.Tags...)
	seen := make(map[string]bool, len(aliases))
	out := aliases[:0]
	for _, alias := range aliases {
		if alias != "" && !seen[alias] {
			seen[alias] = true
			out = append(out, alias)
		}
	}
	return out
}

func parseWeaknessConceptSlugs(raw string) ([]string, error) {
	seen := map[string]bool{}
	var slugs []string
	for _, part := range strings.Split(raw, ",") {
		slug := strings.TrimSpace(part)
		if slug == "" || seen[slug] {
			continue
		}
		if _, ok := weaknessConceptBySlug(slug); !ok {
			return nil, strconv.ErrSyntax
		}
		seen[slug] = true
		slugs = append(slugs, slug)
	}
	if len(slugs) == 0 {
		return nil, strconv.ErrSyntax
	}
	return slugs, nil
}

func buildWeaknesses(aggregates []store.WeaknessProfileAggregate, worstRows []store.WeaknessProfileMoment, solveRows []store.WeaknessSolveAggregate, games store.WeaknessWindowGames, allTime bool, category string) []weaknessProfileEntryDTO {
	aggBySlug := make(map[string]store.WeaknessProfileAggregate, len(aggregates))
	for _, row := range aggregates {
		aggBySlug[row.Concept] = row
	}
	worstBySlug := make(map[string]store.WeaknessProfileMoment)
	for _, moment := range worstRows {
		slug := weaknessSlugForTag(moment.Tag)
		current, ok := worstBySlug[slug]
		if !ok || moment.CpLoss > current.CpLoss || (moment.CpLoss == current.CpLoss && moment.PlayedAt.After(current.PlayedAt)) {
			worstBySlug[slug] = moment
		}
	}
	solveBySlug := make(map[string]store.WeaknessSolveAggregate, len(solveRows))
	for _, row := range solveRows {
		solveBySlug[row.Concept] = row
	}

	items := make([]weaknessProfileEntryDTO, 0, len(aggregates))
	for _, concept := range weaknessCatalog {
		if category != "all" && concept.Category != category {
			continue
		}
		agg, ok := aggBySlug[concept.Slug]
		if !ok || agg.MomentCount == 0 {
			continue
		}
		item := weaknessProfileEntryDTO{
			Concept: concept.Slug, Label: concept.Label, Category: concept.Category,
			Description: concept.Description, MomentCount: agg.MomentCount,
			MistakeCount: agg.MistakeCount, MissedCount: agg.MissedCount,
			GamesAffected: agg.GamesAffected, weightedLoss: agg.WeightedLoss,
			Trend: weaknessTrend(agg.MomentCount, agg.PreviousMomentCount, games.Current, games.Previous, allTime),
		}
		if agg.WeightedLoss > 0 && games.Current > 0 {
			item.EstEloCost = eloCost(agg.WeightedLoss, games.Current)
		}
		if solve, exists := solveBySlug[concept.Slug]; exists && solve.Attempts >= 5 {
			item.Solve = &weaknessSolveDTO{Rate: float64(solve.Solved) / float64(solve.Attempts), Attempts: solve.Attempts}
		}
		if moment, exists := worstBySlug[concept.Slug]; exists {
			item.WorstMoment = weaknessMoment(moment)
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].EstEloCost != items[j].EstEloCost {
			return items[i].EstEloCost > items[j].EstEloCost
		}
		if items[i].weightedLoss != items[j].weightedLoss {
			return items[i].weightedLoss > items[j].weightedLoss
		}
		return items[i].Concept < items[j].Concept
	})
	topCost := 0
	if len(items) > 0 {
		topCost = items[0].EstEloCost
	}
	for i := range items {
		items[i].Rank = i + 1
		if topCost > 0 {
			items[i].ImpactRelative = math.Min(1, float64(items[i].EstEloCost)/float64(topCost))
		}
	}
	return items
}

func buildStrengths(rows []store.StrengthProfileAggregate, games store.WeaknessWindowGames, allTime bool) []strengthEntryDTO {
	out := make([]strengthEntryDTO, 0, len(rows))
	for _, row := range rows {
		if row.Count == 0 || analysis.TagDescription(row.Tag) == "" {
			continue
		}
		out = append(out, strengthEntryDTO{
			Tag: row.Tag, Label: analysis.TagLabel(row.Tag),
			Description: analysis.EventDescription(row.Tag, analysis.EventSuccess),
			Count:       row.Count, GamesAffected: row.GamesAffected,
			Trend: weaknessTrend(row.Count, row.PreviousCount, games.Current, games.Previous, allTime),
		})
	}
	return out
}

func weaknessTrend(currentMoments, previousMoments, currentGames, previousGames int, allTime bool) *weaknessTrendDTO {
	if allTime || currentGames < 5 || previousGames < 5 || previousMoments == 0 {
		return nil
	}
	rateNow := float64(currentMoments) / float64(currentGames)
	ratePrevious := float64(previousMoments) / float64(previousGames)
	if ratePrevious == 0 {
		return nil
	}
	delta := (rateNow - ratePrevious) / ratePrevious * 100
	delta = math.Max(-99, math.Min(99, delta))
	direction := "flat"
	if delta > 10 {
		direction = "worse"
	} else if delta < -10 {
		direction = "better"
	}
	return &weaknessTrendDTO{Direction: direction, DeltaPct: math.Round(delta*10) / 10}
}

func weaknessMoment(row store.WeaknessProfileMoment) *weaknessMomentDTO {
	name := normalizeWeaknessOpponent(row.OpponentName)
	return &weaknessMomentDTO{
		ID: row.ID, Headline: analysis.EventHeadline(row.Tag, row.EventType),
		GameID: row.GameID, Ply: row.Ply, MoveNumber: row.MoveNumber,
		UserColor: row.UserColor,
		Opponent:  weaknessOpponentDTO{Name: name, Rating: row.OpponentRating},
		Result:    row.Result, PlayedAt: row.PlayedAt, Phase: row.Phase,
		FENBefore: row.FENBefore, PlayedSAN: row.PlayedSAN, PlayedUCI: row.PlayedUCI,
		BestSAN: row.BestSAN, BestUCI: row.BestUCI, Explanation: row.Explanation,
		Swing: weaknessSwing(row.EvalWhiteBefore, row.EvalWhiteAfter, row.UserColor, row.CpLoss),
		Tag:   row.Tag, EventType: row.EventType, ResponsiblePlayer: row.ResponsiblePlayer,
		Severity: row.Severity, EvalImpact: row.EvalImpact,
	}
}

var anonymousOpponent = regexp.MustCompile(`^x-[0-9]+$`)

func normalizeWeaknessOpponent(name *string) *string {
	if name == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*name)
	if trimmed == "" || anonymousOpponent.MatchString(trimmed) {
		return nil
	}
	return &trimmed
}

func weaknessSlugForTag(tag string) string {
	for _, concept := range weaknessCatalog {
		for _, raw := range concept.Tags {
			if tag == raw || tag == concept.Slug {
				return concept.Slug
			}
		}
	}
	return ""
}

func weaknessSwing(bestWhite, playedWhite int, userColor string, cpLoss int) weaknessSwingDTO {
	viewSign := 1
	if userColor == "black" {
		viewSign = -1
	}
	best := bestWhite * viewSign
	played := playedWhite * viewSign
	if isMateScore(best) && best > 0 && !(isMateScore(played) && played > 0) {
		moves := (analysis.MateBase - absInt(best)) / 10
		if moves < 1 {
			moves = 1
		}
		return weaknessSwingDTO{Kind: "mate", MovesToMate: &moves}
	}
	var delta int
	if isMateScore(best) || isMateScore(played) {
		// cp_loss is capped for engine mate scores. Keep that internal ceiling
		// below the sentinel's 10.0-pawn display value.
		loss := min(max(cpLoss, 0), 990)
		delta = -loss
	} else {
		delta = played - best
	}
	// 10.0 is reserved for the engine's mate sentinel throughout the API.
	// Keep a large centipawn difference below that display value as well.
	delta = min(max(delta, -990), 990)
	pawns := math.Round(float64(delta)/10) / 10
	if pawns == 0 {
		pawns = 0
	}
	return weaknessSwingDTO{Kind: "cp", Pawns: &pawns}
}

func isMateScore(score int) bool { return absInt(score) >= analysis.MateThreshold }

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// weaknessMoments is the existing concept drill-down endpoint; its response
// and tag-based filtering remain unchanged for that page.
func (h *Handler) weaknessMoments(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	tag := chi.URLParam(r, "tag")
	limit, offset := 50, 0
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 200 {
		limit = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && v >= 0 {
		offset = v
	}
	var items []store.MomentItem
	var total int
	var err error
	label, description := analysis.TagLabel(tag), analysis.TagDescription(tag)
	if concept, ok := weaknessConceptBySlug(tag); ok {
		items, total, err = h.Store.WeaknessMomentsByPrimaryTags(r.Context(), u.ID, concept.Tags, h.Cfg.WeaknessWindowDays, limit, offset)
		label, description = concept.Label, concept.Description
	} else {
		items, total, err = h.Store.WeaknessMoments(r.Context(), u.ID, tag, h.Cfg.WeaknessWindowDays, limit, offset)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if items == nil {
		items = []store.MomentItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tag": tag, "label": label, "description": description,
		"total": total, "items": items,
	})
}
