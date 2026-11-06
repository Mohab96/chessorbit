// Package ingest fetches games from Lichess / chess.com / manual upload and
// normalizes them into model.Game rows.
package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/notnil/chess"

	"chessorbit/internal/model"
)

// ErrUnsupportedVariant marks games we intentionally skip (Chess960, etc.).
var ErrUnsupportedVariant = errors.New("unsupported chess variant")

// RawGame is a fetched game before normalization.
type RawGame struct {
	PGN         string
	ExternalID  string
	Source      string // lichess | chess_com | manual
	PlayerColor string // optional hint (ignored when PGN headers identify the user)
	TimeClass   string // optional hint from the API
	EndTime     time.Time
}

// SplitPGN splits a multi-game PGN stream into individual PGN documents.
func SplitPGN(raw string) []string {
	lines := strings.Split(raw, "\n")
	var games []string
	var cur []string
	inMoves := false
	for _, line := range lines {
		if strings.HasPrefix(line, "[Event ") && inMoves {
			games = append(games, strings.Join(cur, "\n"))
			cur = nil
			inMoves = false
		}
		cur = append(cur, line)
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "[") {
			inMoves = true
		}
	}
	if len(cur) > 0 {
		games = append(games, strings.Join(cur, "\n"))
	}
	var out []string
	for _, g := range games {
		g = strings.TrimSpace(g)
		if g != "" {
			out = append(out, g)
		}
	}
	return out
}

// ParseGame normalizes one raw PGN into a model.Game (user_id and status are
// set by the caller). usernames is the list of known account names of the
// reviewing user, matched case-insensitively against the PGN headers.
func ParseGame(rg RawGame, usernames []string) (*model.Game, error) {
	// Reject exotic variants from the raw headers first: their FENs (e.g.
	// Chess960 castling notation like "HAha") may not even decode, and we
	// want a clean skip, not a generic parse error.
	if unsupportedVariant(rg.PGN) {
		return nil, ErrUnsupportedVariant
	}
	opt, err := chess.PGN(strings.NewReader(rg.PGN))
	if err != nil {
		return nil, fmt.Errorf("pgn parse: %w", err)
	}
	g := chess.NewGame(opt)

	if variant := tag(g, "Variant"); variant != "" && !strings.EqualFold(variant, "standard") {
		return nil, ErrUnsupportedVariant
	}

	white, black := tag(g, "White"), tag(g, "Black")
	color := ""
	for _, u := range usernames {
		if u == "" {
			continue
		}
		if strings.EqualFold(u, white) {
			color = "white"
			break
		}
		if strings.EqualFold(u, black) {
			color = "black"
			break
		}
	}
	if color == "" {
		if rg.PlayerColor == "white" || rg.PlayerColor == "black" {
			color = rg.PlayerColor
		} else {
			color = "white" // documented fallback for anonymous manual PGNs
		}
	}

	opp := black
	userElo, oppElo := tag(g, "WhiteElo"), tag(g, "BlackElo")
	if color == "black" {
		opp = white
		userElo, oppElo = oppElo, userElo
	}

	m := &model.Game{Source: rg.Source, PGN: rg.PGN}
	if rg.ExternalID != "" {
		id := rg.ExternalID
		m.ExternalID = &id
	}
	m.PlayerColor = &color
	if opp != "" {
		m.OpponentUsername = &opp
	}
	m.UserRating = atoiPtr(userElo)
	m.OpponentRating = atoiPtr(oppElo)

	if res := tag(g, "Result"); res != "" && res != "*" {
		var r string
		switch {
		case res == "1/2-1/2":
			r = "draw"
		case (res == "1-0" && color == "white") || (res == "0-1" && color == "black"):
			r = "win"
		case res == "1-0" || res == "0-1":
			r = "loss"
		}
		if r != "" {
			m.Result = &r
		}
	}

	if v := tag(g, "TimeControl"); v != "" {
		m.TimeControl = &v
	}
	tc := rg.TimeClass
	if tc == "" {
		tc = ClassifyTimeControl(tag(g, "TimeControl"))
	}
	if tc != "" && tc != "unknown" {
		m.TimeClass = &tc
	}
	if v := tag(g, "Opening"); v != "" {
		m.OpeningName = &v
	}
	if v := tag(g, "ECO"); v != "" {
		m.ECOCode = &v
	}
	// chess.com PGNs carry no [Opening] header — resolve a real name from the
	// book/ECOUrl/ECO code so the app never shows "Unknown opening (C50)".
	sanMoves := sanMovesOf(g)
	eco, openingName := ResolveOpening(tag(g, "Opening"), tag(g, "ECO"), tag(g, "ECOUrl"), sanMoves)
	if openingName != "" {
		m.OpeningName = &openingName
	}
	if eco != "" {
		m.ECOCode = &eco
	}
	// num_moves is the count of full moves (chess.com pairs), not plies.
	num := (len(g.Moves()) + 1) / 2
	m.NumMoves = &num

	if !rg.EndTime.IsZero() {
		t := rg.EndTime
		m.PlayedAt = &t
	} else if t := parsePGNDate(g); t != nil {
		m.PlayedAt = t
	}

	if m.ExternalID == nil {
		h := manualHash(g)
		m.ExternalID = &h
	}
	return m, nil
}

// ClassifyTimeControl turns a PGN TimeControl value ("600+5", "300", "-")
// into bullet|blitz|rapid|daily|unknown.
func ClassifyTimeControl(tc string) string {
	if tc == "" {
		return "unknown"
	}
	if tc == "-" {
		return "daily"
	}
	base := tc
	if i := strings.IndexByte(tc, '+'); i > 0 {
		base = tc[:i]
	}
	sec, err := strconv.Atoi(base)
	if err != nil {
		return "unknown"
	}
	switch {
	case sec < 180:
		return "bullet"
	case sec < 600:
		return "blitz"
	case sec < 1800:
		return "rapid"
	default:
		return "daily"
	}
}

// unsupportedVariant reports whether the raw PGN declares a non-standard
// variant. It runs on the raw text so games whose FENs would not even decode
// (e.g. Chess960 with file-letter castling rights) are skipped cleanly.
func unsupportedVariant(pgn string) bool {
	for _, line := range strings.Split(pgn, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[Variant ") {
			continue
		}
		v := strings.Trim(strings.TrimSuffix(strings.TrimPrefix(line, "[Variant "), "]"), `" `)
		return v != "" && !strings.EqualFold(v, "standard")
	}
	return false
}

func tag(g *chess.Game, key string) string {
	if tp := g.GetTagPair(key); tp != nil {
		return strings.TrimSpace(tp.Value)
	}
	return ""
}

func atoiPtr(s string) *int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return &v
}

func parsePGNDate(g *chess.Game) *time.Time {
	d := tag(g, "UTCDate")
	if d == "" || strings.Contains(d, "?") {
		d = tag(g, "Date")
	}
	if strings.Contains(d, "?") || len(d) != 10 {
		return nil
	}
	t, err := time.Parse("2006.01.02", d)
	if err != nil {
		return nil
	}
	if ts := tag(g, "UTCTime"); ts != "" {
		if tt, err := time.Parse("15:04:05", ts); err == nil {
			t = time.Date(t.Year(), t.Month(), t.Day(), tt.Hour(), tt.Minute(), tt.Second(), 0, time.UTC)
		}
	}
	return &t
}

// manualHash builds a deterministic pseudo external id for manual uploads
// without a platform game id.
func manualHash(g *chess.Game) string {
	var sb strings.Builder
	for _, tp := range g.TagPairs() {
		sb.WriteString(tp.Key)
		sb.WriteByte('=')
		sb.WriteString(tp.Value)
		sb.WriteByte(';')
	}
	for _, m := range g.Moves() {
		sb.WriteString(m.String())
		sb.WriteByte(' ')
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return "manual:" + hex.EncodeToString(sum[:8])
}
