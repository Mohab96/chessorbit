import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useGames, useUploadPgn, type GamesParams } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { GameTable } from "../components/GameTable";
import { Card, CardTitle, ErrorNotice, PageHeader } from "../components/ui";
import { useToast } from "../components/Toast";
import { Spinner } from "../components/ui";
import { formatOpeningName } from "../lib/format";

const RESULT_FILTERS = [
  { value: "", label: "All" },
  { value: "win", label: "Wins" },
  { value: "loss", label: "Losses" },
  { value: "draw", label: "Draws" },
];

export function GamesPage() {
  const navigate = useNavigate();
  const { push } = useToast();
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState<NonNullable<GamesParams["sort"]>>("date_desc");
  const [result, setResult] = useState("");
  const [opponent, setOpponent] = useState("");
  const [opening, setOpening] = useState("");
  const [color, setColor] = useState<"" | "white" | "black">("");
  const [searchOpponent, setSearchOpponent] = useState("");
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearchOpponent(opponent.trim());
      setPage(1);
    }, 250);
    return () => window.clearTimeout(timer);
  }, [opponent]);

  const games = useGames({ page, per_page: 20, sort, result: result || undefined, opponent: searchOpponent || undefined, opening: opening || undefined, color: color || undefined });
  const uploadPgn = useUploadPgn();

  const [pgnText, setPgnText] = useState("");
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const submitPgn = (pgn: string) => {
    const text = pgn.trim();
    if (!text) {
      push("Paste a PGN or choose a file first.", "error");
      return;
    }
    uploadPgn.mutate(text, {
      onSuccess: (res) => {
        push(`Imported ${res.imported} game${res.imported === 1 ? "" : "s"}. Analysis is queued.`, "success");
        setPgnText("");
        if (fileInputRef.current) fileInputRef.current.value = "";
      },
      onError: (err) => push(`Upload failed: ${errorMessage(err)}`, "error"),
    });
  };

  const onFileChange = (file: File | undefined) => {
    if (!file) return;
    if (file.size > 1024 * 1024) {
      push("PGN files must be 1 MB or smaller.", "error");
      return;
    }
    const reader = new FileReader();
    reader.onload = () => setPgnText(String(reader.result ?? ""));
    reader.onerror = () => push("Could not read that file.", "error");
    reader.readAsText(file);
  };

  const trainConcept = (tag: string) => navigate(`/train?concept=${encodeURIComponent(tag)}`);

  return (
    <div className="flex flex-col gap-5">
      <PageHeader title="Games" subtitle="Browse and review your analyzed games" />

      <Card>
          <CardTitle>Upload a PGN</CardTitle>
          <div className="mt-3 flex flex-col gap-3">
            <div>
              <label className="label" htmlFor="pgn-file">
                PGN file (≤ 1 MB)
              </label>
              <input
                id="pgn-file"
                ref={fileInputRef}
                type="file"
                accept=".pgn,text/plain"
                className="block w-full cursor-pointer rounded-lg border border-slate-700 bg-slate-900 text-sm text-slate-400 file:mr-3 file:cursor-pointer file:rounded-l-lg file:border-0 file:bg-slate-800 file:px-3 file:py-2.5 file:text-sm file:text-slate-200 hover:file:bg-slate-700"
                onChange={(e) => onFileChange(e.target.files?.[0])}
              />
            </div>
            <div>
              <label className="label" htmlFor="pgn-text">
                …or paste movetext / PGN
              </label>
              <textarea
                id="pgn-text"
                className="input min-h-28 font-mono text-sm leading-relaxed"
                value={pgnText}
                onChange={(e) => setPgnText(e.target.value)}
                placeholder={'1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 …'}
              />
            </div>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => submitPgn(pgnText)}
              disabled={uploadPgn.isPending}
            >
              {uploadPgn.isPending ? <Spinner className="border-slate-500 border-t-slate-100" /> : "Upload PGN"}
            </button>
          </div>
        </Card>

      <section className="grid grid-cols-1 gap-3 rounded-xl border border-slate-800 bg-slate-900/70 p-3 sm:grid-cols-3" aria-label="Search and filter games">
        <label className="min-w-0">
          <span className="label">Opponent</span>
          <input className="input" value={opponent} onChange={(e) => setOpponent(e.target.value)} placeholder="Search opponents" />
        </label>
        <div>
          <span className="label">Your color</span>
          <div className="flex gap-2" role="group" aria-label="Filter by your color">
            {(["white", "black"] as const).map((value) => (
              <button
                key={value}
                type="button"
                aria-pressed={color === value}
                onClick={() => { setColor((current) => current === value ? "" : value); setPage(1); }}
                className={`btn min-h-11 flex-1 capitalize ${color === value ? "border-emerald-400/60 bg-emerald-400/10 text-emerald-200" : "btn-secondary"}`}
              >
                <span aria-hidden="true" className="mr-2 text-lg leading-none">{value === "white" ? "♔" : "♚"}</span>
                <span className="capitalize">{value}</span>
              </button>
            ))}
          </div>
          <span className="mt-1 block text-xs text-slate-500">Neither selected shows both colors.</span>
        </div>
        <label className="min-w-0">
          <span className="label">Opening</span>
          <select className="input" value={opening} onChange={(e) => { setOpening(e.target.value); setPage(1); }}>
            <option value="">All openings</option>
            {(games.data?.openings ?? []).map((name) => (
              <option key={name} value={name}>{formatOpeningName(name)}</option>
            ))}
          </select>
        </label>
      </section>

      <section aria-label="Game history">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <CardTitle>History</CardTitle>
          <div className="flex max-w-full flex-wrap items-center gap-1" role="group" aria-label="Filter by result">
            {RESULT_FILTERS.map((f) => (
              <button
                key={f.value}
                type="button"
                onClick={() => {
                  setResult(f.value);
                  setPage(1);
                }}
                className={`min-h-11 rounded-lg px-3 text-sm font-medium ${
                  result === f.value
                    ? "bg-slate-800 text-emerald-300"
                    : "text-slate-400 hover:bg-slate-800/60 hover:text-slate-200"
                }`}
              >
                {f.label}
              </button>
            ))}
          </div>
        </div>

        {games.isError ? (
          <ErrorNotice
            message={`Could not load games: ${errorMessage(games.error)}`}
            onRetry={() => games.refetch()}
          />
        ) : (
          <GameTable
            items={games.data?.items ?? []}
            total={games.data?.total ?? 0}
            page={games.data?.page ?? page}
            perPage={games.data?.per_page ?? 20}
            sort={sort}
            loading={games.isFetching}
            onSortChange={(s) => {
              setSort(s);
              setPage(1);
            }}
            onPageChange={setPage}
            onTagClick={trainConcept}
          />
        )}
      </section>
    </div>
  );
}
