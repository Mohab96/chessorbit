package ingest

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/notnil/chess"
)

// Opening identification.
//
// Sources are tried from most to least specific:
//
//  1. the PGN [Opening] header (lichess writes excellent names),
//  2. the embedded Lichess opening book matched on the longest move prefix
//     (this is what gives chess.com imports a real name — their PGNs carry
//     only an ECO code and an ECOUrl slug),
//  3. the chess.com ECOUrl slug, prettified,
//  4. the base family name of the ECO code.
//
// The goal: a game with any recognizable opening information never displays
// as "Unknown opening" while its ECO code sits right there.

// maxOpeningPlies bounds how deep a book line can match (the book itself is
// capped at the same depth during generation).
const maxOpeningPlies = 24

// openingIndex maps a normalized SAN move prefix to its book line.
var openingIndex = func() map[string]openingLine {
	idx := make(map[string]openingLine, len(openingBook))
	for _, line := range openingBook {
		if _, exists := idx[line.Moves]; !exists {
			idx[line.Moves] = line
		}
	}
	return idx
}()

// NormalizeSAN strips decorations so SAN from different producers compares
// equal: castling zeros become letter Os and check/mate/annotation suffixes
// are dropped. Must stay in sync with the generator script.
func NormalizeSAN(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "0-0-0"):
		s = "O-O-O" + s[len("0-0-0"):]
	case strings.HasPrefix(s, "0-0"):
		s = "O-O" + s[len("0-0"):]
	}
	return strings.TrimRight(s, "+#!?")
}

// IdentifyOpening matches a game's SAN move list against the embedded book
// and returns the most specific line found (longest prefix wins).
func IdentifyOpening(moves []string) (eco, name string, ok bool) {
	limit := len(moves)
	if limit > maxOpeningPlies {
		limit = maxOpeningPlies
	}
	var sb strings.Builder
	for l := 1; l <= limit; l++ {
		if l > 1 {
			sb.WriteByte(' ')
		}
		sb.WriteString(NormalizeSAN(moves[l-1]))
	}
	key := sb.String()
	for l := limit; l >= 1; l-- {
		if l < limit {
			key = key[:strings.LastIndexByte(key, ' ')]
		}
		if line, found := openingIndex[key]; found {
			return line.ECO, line.Name, true
		}
	}
	return "", "", false
}

// sanMovesOf returns a parsed game's moves in SAN.
func sanMovesOf(g *chess.Game) []string {
	an := chess.AlgebraicNotation{}
	positions := g.Positions()
	out := make([]string, 0, len(g.Moves()))
	for i, mv := range g.Moves() {
		if i < len(positions) {
			out = append(out, an.Encode(positions[i], mv))
		}
	}
	return out
}

// SANMoves parses a stored PGN into its SAN move list. Backfills use it to
// re-identify an opening without re-running the full ingest.
func SANMoves(pgn string) ([]string, error) {
	opt, err := chess.PGN(strings.NewReader(pgn))
	if err != nil {
		return nil, err
	}
	return sanMovesOf(chess.NewGame(opt)), nil
}

// OpeningFromPGN re-resolves the opening (eco, name) for a stored PGN. It is
// what backfills call so games imported before the book existed pick up a
// real name without re-running the full ingest.
func OpeningFromPGN(pgn string) (eco, name string, err error) {
	opt, err := chess.PGN(strings.NewReader(pgn))
	if err != nil {
		return "", "", err
	}
	g := chess.NewGame(opt)
	eco, name = ResolveOpening(tag(g, "Opening"), tag(g, "ECO"), tag(g, "ECOUrl"), sanMovesOf(g))
	return eco, name, nil
}

// ResolveOpening combines the header fields, the book and the chess.com
// ECOUrl into a final (eco, name) pair. Either may come back empty when the
// game carries no opening information at all.
//
// When the book line is the most specific source it also supplies the ECO:
// chess.com's header codes follow a different edition of the ECO tables, so
// pairing their code with the book's name would produce combinations like
// "Scandinavian Defense (C02)".
func ResolveOpening(headerOpening, headerECO, ecoURL string, moves []string) (eco, name string) {
	eco = strings.TrimSpace(headerECO)
	name = strings.TrimSpace(headerOpening)
	if bookECO, bookName, ok := IdentifyOpening(moves); ok {
		if name == "" || len(bookName) > len(name) {
			name = bookName
			eco = bookECO
		} else if eco == "" {
			eco = bookECO
		}
	}
	if name == "" {
		name = prettifyECOURL(ecoURL)
	}
	if name == "" {
		if base, ok := ecoBaseNames[eco]; ok {
			name = base
		}
	}
	return eco, name
}

// prettifyECOURL turns a chess.com opening URL like
// "https://www.chess.com/openings/Italian-Game-Giuoco-Pianissimo-4.d3"
// into "Italian Game Giuoco Pianissimo" (dropping trailing move notation).
func prettifyECOURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	slug := raw
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		slug = u.Path
	}
	if i := strings.LastIndexByte(slug, '/'); i >= 0 {
		slug = slug[i+1:]
	}
	if decoded, err := url.PathUnescape(slug); err == nil {
		slug = decoded
	}
	slug = strings.ReplaceAll(slug, "-", " ")
	slug = strings.TrimSpace(slug)
	// Drop a trailing move sequence ("4.d3", "3.Nc3", "5 O-O").
	if i := strings.LastIndexByte(slug, ' '); i >= 0 {
		last := slug[i+1:]
		if last != "" && unicode.IsDigit(rune(last[0])) {
			slug = slug[:i]
		}
	} else if slug != "" && unicode.IsDigit(rune(slug[0])) {
		slug = ""
	}
	return strings.TrimSpace(slug)
}
