/** Settings (spec §5.1): usernames, time-class filters, logout, delete account. */
import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  useDeleteAccount,
  useImportGames,
  useLogout,
  useMe,
  useUpdateMe,
} from "../api/hooks";
import { errorMessage } from "../api/errors";
import { Card, CardTitle, ErrorNotice, LoadingBlock } from "../components/ui";
import { useToast } from "../components/Toast";
import { BRAND_FOOTER_NOTE, BRAND_NAME } from "../brand";

const TIME_CLASSES = ["bullet", "blitz", "rapid", "daily"] as const;

export function SettingsPage() {
  const me = useMe();
  const navigate = useNavigate();
  const { push } = useToast();
  const updateMe = useUpdateMe();
  const importGames = useImportGames();
  const logout = useLogout();
  const deleteAccount = useDeleteAccount();

  const [lichess, setLichess] = useState("");
  const [chessCom, setChessCom] = useState("");
  const [timeClasses, setTimeClasses] = useState<string[]>([]);
  const [confirmText, setConfirmText] = useState("");

  useEffect(() => {
    if (!me.data) return;
    setLichess(me.data.lichess_username ?? "");
    setChessCom(me.data.chess_com_username ?? "");
    setTimeClasses(me.data.time_classes ?? []);
  }, [me.data]);

  if (me.isLoading) return <LoadingBlock label="Loading settings…" />;
  if (me.isError) {
    return (
      <ErrorNotice
        message={`Could not load your profile: ${errorMessage(me.error)}`}
        onRetry={() => me.refetch()}
      />
    );
  }

  const user = me.data!;

  const toggleTimeClass = (tc: string) => {
    setTimeClasses((prev) =>
      prev.includes(tc) ? prev.filter((x) => x !== tc) : [...prev, tc],
    );
  };

  const saveProfile = () => {
    updateMe.mutate(
      {
        lichess_username: lichess.trim() || null,
        chess_com_username: chessCom.trim() || null,
        time_classes: timeClasses,
      },
      {
        onSuccess: () => push("Settings saved.", "success"),
        onError: (err) => push(`Could not save: ${errorMessage(err)}`, "error"),
      },
    );
  };

  const resync = (source: "lichess" | "chess_com", username: string) => {
    if (!username.trim()) {
      push("Add a username first.", "error");
      return;
    }
    importGames.mutate(
      { source, username: username.trim() },
      {
        onSuccess: () => push(`Sync queued for ${username.trim()}.`, "success"),
        onError: (err) => push(`Sync failed: ${errorMessage(err)}`, "error"),
      },
    );
  };

  const handleLogout = () => {
    logout.mutate(undefined, {
      onSuccess: () => navigate("/login", { replace: true }),
      onError: (err) => push(`Logout failed: ${errorMessage(err)}`, "error"),
    });
  };

  const handleDelete = () => {
    deleteAccount.mutate("DELETE", {
      onSuccess: () => navigate("/login", { replace: true }),
      onError: (err) => push(`Delete failed: ${errorMessage(err)}`, "error"),
    });
  };

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-xl font-semibold text-slate-50 sm:text-2xl">Settings</h1>
        <p className="mt-1 text-sm text-slate-400">Signed in as {user.email}</p>
      </header>

      <Card>
        <CardTitle>Chess accounts</CardTitle>
        <div className="mt-3 flex flex-col gap-4">
          <div>
            <label className="label" htmlFor="lichess-username">
              Lichess username
            </label>
            <div className="flex gap-2">
              <input
                id="lichess-username"
                className="input"
                value={lichess}
                onChange={(e) => setLichess(e.target.value)}
                placeholder="e.g. DrNykterstein"
                autoComplete="off"
              />
              <button
                type="button"
                className="btn btn-secondary shrink-0 text-xs"
                onClick={() => resync("lichess", lichess)}
                disabled={importGames.isPending}
              >
                Re-sync
              </button>
            </div>
          </div>
          <div>
            <label className="label" htmlFor="chesscom-username">
              chess.com username
            </label>
            <div className="flex gap-2">
              <input
                id="chesscom-username"
                className="input"
                value={chessCom}
                onChange={(e) => setChessCom(e.target.value)}
                placeholder="e.g. MagnusCarlsen"
                autoComplete="off"
              />
              <button
                type="button"
                className="btn btn-secondary shrink-0 text-xs"
                onClick={() => resync("chess_com", chessCom)}
                disabled={importGames.isPending}
              >
                Re-sync
              </button>
            </div>
          </div>
        </div>
      </Card>

      <Card>
        <CardTitle>Time classes to import</CardTitle>
        <p className="mt-1 text-xs text-slate-500">
          Only games from the selected time classes are imported and analyzed. Bullet is excluded by
          default because it pollutes your weakness profile.
        </p>
        <div className="mt-3 flex flex-wrap gap-2">
          {TIME_CLASSES.map((tc) => {
            const checked = timeClasses.includes(tc);
            return (
              <label
                key={tc}
                className={`flex min-h-11 cursor-pointer items-center gap-2 rounded-lg border px-3 text-sm ${
                  checked
                    ? "border-emerald-500/50 bg-emerald-500/10 text-emerald-200"
                    : "border-slate-700 bg-slate-900 text-slate-300"
                }`}
              >
                <input
                  type="checkbox"
                  className="h-4 w-4 accent-emerald-500"
                  checked={checked}
                  onChange={() => toggleTimeClass(tc)}
                />
                <span className="capitalize">{tc}</span>
              </label>
            );
          })}
        </div>
      </Card>

      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          onClick={saveProfile}
          disabled={updateMe.isPending}
        >
          {updateMe.isPending ? "Saving…" : "Save settings"}
        </button>
        <button type="button" className="btn btn-secondary" onClick={handleLogout}>
          Log out
        </button>
      </div>

      <Card className="border-red-500/30">
        <CardTitle className="text-red-300">Danger zone</CardTitle>
        <p className="mt-2 text-sm text-slate-300">
          Deleting your account removes every game, analysis, narrative and puzzle attempt. This
          cannot be undone.
        </p>
        <label className="label mt-3" htmlFor="confirm-delete">
          Type DELETE to confirm
        </label>
        <div className="flex flex-col gap-2 sm:flex-row">
          <input
            id="confirm-delete"
            className="input sm:max-w-56"
            value={confirmText}
            onChange={(e) => setConfirmText(e.target.value)}
            placeholder="DELETE"
            autoComplete="off"
          />
          <button
            type="button"
            className="btn btn-danger"
            disabled={confirmText !== "DELETE" || deleteAccount.isPending}
            onClick={handleDelete}
          >
            {deleteAccount.isPending ? "Deleting…" : "Delete my account"}
          </button>
        </div>
      </Card>

      <footer className="pt-2 text-center text-xs text-slate-600">
        {BRAND_NAME} · {BRAND_FOOTER_NOTE} · <Link className="text-emerald-400 hover:underline" to="/feedback">Send feedback</Link>
      </footer>
    </div>
  );
}
