package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"postmortem/internal/analysis"
	"postmortem/internal/auth"
	"postmortem/internal/config"
	"postmortem/internal/fixtures"
	"postmortem/internal/ingest"
	"postmortem/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	cfg := config.Load()
	ctx := context.Background()
	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer st.Close()

	switch cmd {
	case "migrate":
		fs := flag.NewFlagSet("migrate", flag.ExitOnError)
		dir := fs.String("dir", "migrations", "migrations directory")
		_ = fs.Parse(args)
		if err := st.Migrate(ctx, *dir); err != nil {
			log.Fatalf("migrate: %v", err)
		}
		log.Println("migrations up to date")

	case "create-user":
		fs := flag.NewFlagSet("create-user", flag.ExitOnError)
		email := fs.String("email", "", "user email")
		password := fs.String("password", "", "password (min 8 chars)")
		lichess := fs.String("lichess", "", "lichess username")
		chesscom := fs.String("chesscom", "", "chess.com username")
		_ = fs.Parse(args)
		if *email == "" || len(*password) < 8 {
			log.Fatal("usage: create-user -email E -password P (min 8 chars) [-lichess U] [-chesscom U]")
		}
		if u, _ := st.GetUserByEmail(ctx, *email); u != nil {
			log.Fatalf("user %s already exists (%s)", *email, u.ID)
		}
		hash, err := auth.HashPassword(*password)
		if err != nil {
			log.Fatalf("hash: %v", err)
		}
		u, err := st.CreateUser(ctx, *email, hash)
		if err != nil {
			log.Fatalf("create user: %v", err)
		}
		var l, c *string
		if *lichess != "" {
			l = lichess
		}
		if *chesscom != "" {
			c = chesscom
		}
		if err := st.UpdateUserProfile(ctx, u.ID, l, c, []string{"blitz", "rapid", "daily"}); err != nil {
			log.Fatalf("profile: %v", err)
		}
		fmt.Printf("created user %s (%s)\n", u.ID, *email)
		if l != nil {
			_ = st.EnqueueJob(ctx, "ingest_lichess", map[string]string{"user_id": u.ID}, time.Now())
			fmt.Println("queued initial lichess sync")
		}
		if c != nil {
			_ = st.EnqueueJob(ctx, "ingest_chesscom", map[string]string{"user_id": u.ID}, time.Now())
			fmt.Println("queued initial chess.com sync")
		}

	case "set-password":
		fs := flag.NewFlagSet("set-password", flag.ExitOnError)
		email := fs.String("email", "", "user email")
		password := fs.String("password", "", "new password (min 8 chars)")
		_ = fs.Parse(args)
		if *email == "" || len(*password) < 8 {
			log.Fatal("usage: set-password -email E -password P (min 8 chars)")
		}
		u, err := st.GetUserByEmail(ctx, *email)
		if err != nil || u == nil {
			log.Fatalf("user not found: %s", *email)
		}
		hash, err := auth.HashPassword(*password)
		if err != nil {
			log.Fatalf("hash: %v", err)
		}
		if err := st.SetPassword(ctx, u.ID, hash); err != nil {
			log.Fatalf("set password: %v", err)
		}
		fmt.Println("password updated")

	case "promote":
		fs := flag.NewFlagSet("promote", flag.ExitOnError)
		email := fs.String("email", "", "user email")
		_ = fs.Parse(args)
		if *email == "" {
			log.Fatal("usage: promote -email E")
		}
		u, err := st.GetUserByEmail(ctx, *email)
		if err != nil || u == nil {
			log.Fatalf("user not found: %s", *email)
		}
		if err := st.SetAdmin(ctx, u.ID, true); err != nil {
			log.Fatalf("promote: %v", err)
		}
		fmt.Printf("promoted %s (%s) to admin\n", *email, u.ID)

	case "seed":
		fs := flag.NewFlagSet("seed", flag.ExitOnError)
		dir := fs.String("dir", "testdata/fixtures", "fixture directory (JSON files)")
		_ = fs.Parse(args)
		seed(ctx, st, *dir)

	case "export-fixtures":
		fs := flag.NewFlagSet("export-fixtures", flag.ExitOnError)
		email := fs.String("email", "demo@postmortem.local", "whose analyzed games to export")
		dir := fs.String("dir", "testdata/fixtures", "output directory")
		_ = fs.Parse(args)
		u, err := st.GetUserByEmail(ctx, *email)
		if err != nil || u == nil {
			log.Fatalf("user not found: %s", *email)
		}
		n, err := fixtures.Export(ctx, st, u.ID, *dir)
		if err != nil {
			log.Fatalf("export fixtures: %v", err)
		}
		fmt.Printf("exported %d fixture game(s) to %s\n", n, *dir)

	case "reanalyze-all":
		fs := flag.NewFlagSet("reanalyze-all", flag.ExitOnError)
		email := fs.String("email", "", "only this user's games (default: all users)")
		_ = fs.Parse(args)
		userID := ""
		if *email != "" {
			u, err := st.GetUserByEmail(ctx, *email)
			if err != nil || u == nil {
				log.Fatalf("user not found: %s", *email)
			}
			userID = u.ID
		}
		ids, err := st.ResetGamesForReanalysis(ctx, userID)
		if err != nil {
			log.Fatalf("reset games: %v", err)
		}
		for _, id := range ids {
			if err := st.EnqueueJob(ctx, "analyze_game", map[string]string{"game_id": id}, time.Now()); err != nil {
				log.Fatalf("enqueue: %v", err)
			}
		}
		fmt.Printf("requeued %d game(s) for analysis\n", len(ids))

	case "recompute":
		fs := flag.NewFlagSet("recompute", flag.ExitOnError)
		email := fs.String("email", "", "only this user's games (default: all users)")
		dry := fs.Bool("dry", false, "report changes without writing")
		_ = fs.Parse(args)
		userID := ""
		if *email != "" {
			u, err := st.GetUserByEmail(ctx, *email)
			if err != nil || u == nil {
				log.Fatalf("user not found: %s", *email)
			}
			userID = u.ID
		}
		recompute(ctx, st, userID, *dry)

	case "backfill-narratives":
		fs := flag.NewFlagSet("backfill-narratives", flag.ExitOnError)
		email := fs.String("email", "", "only this user's games (default: all users)")
		_ = fs.Parse(args)
		userID := ""
		if *email != "" {
			u, err := st.GetUserByEmail(ctx, *email)
			if err != nil || u == nil {
				log.Fatalf("user not found: %s", *email)
			}
			userID = u.ID
		}
		ids, err := st.GamesMissingNarrative(ctx, userID)
		if err != nil {
			log.Fatalf("find games: %v", err)
		}
		for _, id := range ids {
			if err := st.EnqueueJob(ctx, "narrative_game", map[string]string{"game_id": id}, time.Now()); err != nil {
				log.Fatalf("enqueue: %v", err)
			}
		}
		fmt.Printf("queued %d narrative job(s)\n", len(ids))

	case "import-puzzles":
		fs := flag.NewFlagSet("import-puzzles", flag.ExitOnError)
		csvPath := fs.String("csv", "", "path to lichess puzzle CSV (decompressed)")
		limit := fs.Int("limit", 20000, "max rows to import (0 = all)")
		_ = fs.Parse(args)
		if *csvPath == "" {
			log.Fatal("usage: import-puzzles -csv file.csv [-limit N]")
		}
		n, err := st.ImportPuzzlesCSV(ctx, *csvPath, *limit)
		if err != nil {
			log.Fatalf("import: %v", err)
		}
		fmt.Printf("imported %d puzzle(s)\n", n)

	case "job-stats":
		stats, err := st.JobStats(ctx)
		if err != nil {
			log.Fatalf("job stats: %v", err)
		}
		for status, n := range stats {
			fmt.Printf("%-10s %d\n", status, n)
		}

	default:
		usage()
	}
}

func usage() {
	fmt.Print(`usage: admin <command> [flags]

commands:
  migrate         [-dir migrations]                apply SQL migrations
  create-user     -email E -password P [-lichess U] [-chesscom U]
  set-password    -email E -password P             change a password
  promote         -email E                         grant admin access
  seed            [-dir testdata/fixtures]         demo user + pre-analyzed games
  export-fixtures [-email E] [-dir D]              snapshot analyzed games as fixtures
  reanalyze-all   [-email E]                       requeue analysis for games
  recompute       [-email E] [-dry]                rebuild phases/accuracy/openings from stored data
  backfill-narratives [-email E]                   queue narratives for games without one
  import-puzzles  -csv file.csv [-limit N]         import Lichess puzzle CSV
  job-stats                                        print job queue counts
`)
	os.Exit(2)
}

// seed creates the demo user and loads pre-analyzed fixture games from
// committed JSON — no engine required. Safe to re-run: existing games are
// skipped by external id. With no fixtures available it falls back to
// inserting one sample game pending analysis (which needs the worker).
func seed(ctx context.Context, st *store.Store, fixturesDir string) {
	const (
		email    = "demo@postmortem.local"
		password = "postmortem123"
	)
	u, err := st.GetUserByEmail(ctx, email)
	if err != nil {
		log.Fatalf("lookup demo user: %v", err)
	}
	if u == nil {
		hash, err := auth.HashPassword(password)
		if err != nil {
			log.Fatalf("hash: %v", err)
		}
		u, err = st.CreateUser(ctx, email, hash)
		if err != nil {
			log.Fatalf("create user: %v", err)
		}
		if err := st.UpdateUserProfile(ctx, u.ID, nil, nil, []string{"blitz", "rapid", "daily"}); err != nil {
			log.Fatalf("profile: %v", err)
		}
		fmt.Printf("created demo user: %s / %s\n", email, password)
	} else {
		fmt.Printf("demo user exists: %s / %s\n", email, password)
	}
	// The demo is always verified and read-only. The API's demo middleware
	// rejects mutations for this account.
	if err := st.SetDemo(ctx, u.ID, true); err != nil {
		log.Fatalf("mark demo: %v", err)
	}
	_ = st.MarkEmailVerified(ctx, u.ID)

	games, err := fixtures.LoadDir(fixturesDir)
	if err != nil || len(games) == 0 {
		fmt.Printf("no fixtures in %q; inserting a sample game awaiting analysis instead\n", fixturesDir)
		seedPendingSample(ctx, st, u.ID)
		return
	}
	inserted, skipped, err := fixtures.Seed(ctx, st, u.ID, games)
	if err != nil {
		log.Fatalf("seed fixtures: %v", err)
	}
	fmt.Printf("seeded %d fixture game(s) from %s (%d already present)\n", inserted, fixturesDir, skipped)
}

// seedPendingSample is the fixture-less fallback: one famous game queued for
// analysis by the worker (requires Stockfish).
func seedPendingSample(ctx context.Context, st *store.Store, userID string) {
	pg := operaGamePGN(time.Now())
	g, err := ingest.ParseGame(ingest.RawGame{PGN: pg, Source: "manual"}, nil)
	if err != nil {
		log.Fatalf("parse sample game: %v", err)
	}
	g.UserID = userID
	id, inserted, err := st.InsertGameIfNew(ctx, g)
	if err != nil {
		log.Fatalf("insert sample game: %v", err)
	}
	if !inserted {
		fmt.Println("sample game already present")
		return
	}
	if err := st.EnqueueJob(ctx, "analyze_game", map[string]string{"game_id": id}, time.Now()); err != nil {
		log.Fatalf("enqueue: %v", err)
	}
	fmt.Printf("sample game %s queued for analysis (start the worker with Stockfish)\n", id)
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// recompute refreshes phases, accuracies, num_moves and opening names for
// already-analyzed games straight from the stored evals and PGNs — the engine
// is never needed, so analysis fixes reach old games for free.
func recompute(ctx context.Context, st *store.Store, userID string, dry bool) {
	games, err := st.RecomputableGames(ctx, userID)
	if err != nil {
		log.Fatalf("list games: %v", err)
	}
	var updated, skipped int
	for _, g := range games {
		evals, err := st.GetMoveEvals(ctx, g.ID)
		if err != nil {
			log.Printf("game %s: evals: %v", g.ID, err)
			skipped++
			continue
		}
		color := "white"
		if g.PlayerColor != nil {
			color = *g.PlayerColor
		}
		d, err := analysis.RecomputeDerived(g.PGN, evals, color)
		if err != nil {
			log.Printf("game %s: %v", g.ID, err)
			skipped++
			continue
		}
		eco, name, err := ingest.OpeningFromPGN(g.PGN)
		if err != nil {
			log.Printf("game %s: opening: %v", g.ID, err)
		}
		if dry {
			acc := "-"
			if d.GameAccuracy != nil {
				acc = fmt.Sprintf("%.1f", *d.GameAccuracy)
			}
			fmt.Printf("%s opening=%q eco=%q num_moves=%d accuracy=%s\n", g.ID[:8], name, eco, d.NumMoves, acc)
			updated++
			continue
		}
		if err := st.UpdateGameMeta(ctx, g.ID, d.NumMoves, strPtr(name), strPtr(eco)); err != nil {
			log.Printf("game %s: meta: %v", g.ID, err)
			skipped++
			continue
		}
		if d.GameAccuracy != nil {
			if err := st.UpdateGameAccuracies(ctx, g.ID, d.GameAccuracy, d.AccOpening, d.AccMiddlegame, d.AccEndgame); err != nil {
				log.Printf("game %s: accuracy: %v", g.ID, err)
				skipped++
				continue
			}
		}
		if len(evals) > 0 {
			plies := make([]int, len(evals))
			phases := make([]string, len(evals))
			accs := make([]float64, len(evals))
			for i, e := range evals {
				plies[i] = e.Ply
				accs[i] = d.Accuracies[i]
				if e.Ply < len(d.Phases) {
					phases[i] = d.Phases[e.Ply]
				} else {
					phases[i] = "middlegame"
				}
			}
			if err := st.UpdateMoveEvalDerived(ctx, g.ID, plies, phases, accs); err != nil {
				log.Printf("game %s: move evals: %v", g.ID, err)
			}
		}
		if moments, err := st.GetMoments(ctx, g.ID); err == nil && len(moments) > 0 {
			plies := make([]int, 0, len(moments))
			phases := make([]string, 0, len(moments))
			for _, m := range moments {
				if m.Ply < len(d.Phases) {
					plies = append(plies, m.Ply)
					phases = append(phases, d.Phases[m.Ply])
				}
			}
			if err := st.UpdateMomentPhases(ctx, g.ID, plies, phases); err != nil {
				log.Printf("game %s: moment phases: %v", g.ID, err)
			}
		}
		updated++
	}
	fmt.Printf("recomputed %d game(s), skipped %d\n", updated, skipped)
}

func operaGamePGN(now time.Time) string {
	date := now.Format("2006.01.02")
	return `[Event "Casual Game"]
[Site "Paris FRA"]
[Date "` + date + `"]
[Round "-"]
[White "demo"]
[Black "DukeKarl"]
[Result "1-0"]
[WhiteElo "1240"]
[BlackElo "1265"]
[TimeControl "600+5"]
[Opening "Philidor Defense"]
[ECO "C41"]

1. e4 e5 2. Nf3 d6 3. d4 Bg4 4. dxe5 Bxf3 5. Qxf3 dxe5 6. Bc4 Nf6 7. Qb3 Qe7
8. Nc3 c6 9. Bg5 b5 10. Nxb5 cxb5 11. Bxb5+ Nbd7 12. O-O-O Rd8 13. Rxd7 Rxd7
14. Rd1 Qe6 15. Bxd7+ Nxd7 16. Qb8+ Nxb8 17. Rd8# 1-0`
}
