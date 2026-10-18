import { useRef, useState, type FormEvent } from "react";
import { useNavigate } from "react-router-dom";
import { useGames, useImportGames, useUploadPgn, type GamesParams } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { GameTable } from "../components/GameTable";
import { ImportProgress } from "../components/ImportProgress";
import { Card, CardTitle, ErrorNotice, PageHeader } from "../components/ui";
import { useToast } from "../components/Toast";
import { Spinner } from "../components/ui";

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

  const games = useGames({ page, per_page: 20, sort, result: result || undefined });

  const importGames = useImportGames();
  const uploadPgn = useUploadPgn();

  const [source, setSource] = useState<"lichess" | "chess_com">("lichess");
  const [username, setUsername] = useState("");

  const [pgnText, setPgnText] = useState("");
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const onImport = (e: FormEvent) => {
    e.preventDefault();
    if (!username.trim()) {
      push("Enter a username to import from.", "error");
      return;
    }
    importGames.mutate(
      { source, username: username.trim() },
      {
        onSuccess: () =>
          push(
            `Import queued for ${username.trim()}. Analysis runs in the background — usually done within an hour. You can close this page.`,
            "success",
          ),
        onError: (err) => push(`Import failed: ${errorMessage(err)}`, "error"),
      },
    );
  };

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
      <PageHeader title="Games" subtitle="Import, browse and review your analyzed games" />

      <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        {/* Import from a platform */}
        <Card>
          <CardTitle>Import games</CardTitle>
          <form className="mt-3 flex flex-col gap-3" onSubmit={onImport}>
            <div className="grid grid-cols-2 gap-2">
              {(["lichess", "chess_com"] as const).map((value) => (
                <label
                  key={value}
                  className={`flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-lg border text-sm font-medium transition-colors ${
                    source === value
                      ? "border-emerald-500/50 bg-emerald-500/10 text-emerald-300"
                      : "border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800"
                  }`}
                >
                  <input
                    type="radio"
                    name="source"
                    className="sr-only"
                    checked={source === value}
                    onChange={() => setSource(value)}
                  />
                  {value === "lichess" ? "Lichess" : "chess.com"}
                </label>
              ))}
            </div>
            <div>
              <label className="label" htmlFor="import-username">
                {source === "lichess" ? "Lichess" : "chess.com"} username
              </label>
              <input
                id="import-username"
                className="input"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="e.g. DrNykterstein"
                autoComplete="off"
              />
            </div>
            <button type="submit" className="btn btn-primary" disabled={importGames.isPending}>
              {importGames.isPending ? <Spinner className="border-slate-900 border-t-slate-900/40" /> : "Import last 50 games"}
            </button>
            <p className="text-sm leading-relaxed text-slate-500">
              We fetch your public games and analyze them in the background. Re-importing is safe —
              duplicates are skipped.
            </p>
          </form>
        </Card>

        {/* Manual PGN */}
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
      </div>

      <ImportProgress games={games.data?.items ?? []} />

      <section aria-label="Game history">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <CardTitle>History</CardTitle>
          <div className="flex items-center gap-1" role="group" aria-label="Filter by result">
            {RESULT_FILTERS.map((f) => (
              <button
                key={f.value}
                type="button"
                onClick={() => {
                  setResult(f.value);
                  setPage(1);
                }}
                className={`min-h-9 rounded-lg px-3 text-sm font-medium ${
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
