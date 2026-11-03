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
        time_classes: timeClasses,
      },
      {
        onSuccess: () => push("Settings saved.", "success"),
        onError: (err) => push(`Could not save: ${errorMessage(err)}`, "error"),
      },
    );
  };

  const connect = (source: "lichess" | "chess_com") => {
    const username = (source === "lichess" ? lichess : chessCom).trim();
    if (!username) {
      push("Enter a username first.", "error");
      return;
    }
    const patch = source === "lichess" ? { lichess_username: username } : { chess_com_username: username };
    updateMe.mutate(patch, {
      onSuccess: () => push(`${source === "lichess" ? "Lichess" : "Chess.com"} connected. Your game history is syncing.`, "success"),
      onError: (err) => push(`Could not connect account: ${errorMessage(err)}`, "error"),
    });
  };

  const disconnect = (source: "lichess" | "chess_com") => {
    const label = source === "lichess" ? "Lichess" : "Chess.com";
    if (!window.confirm(`Disconnect ${label}? Games imported from this account will be removed.`)) return;
    const patch = source === "lichess" ? { lichess_username: "" } : { chess_com_username: "" };
    updateMe.mutate(patch, {
      onSuccess: () => push(`${label} disconnected. Its imported games were removed.`, "success"),
      onError: (err) => push(`Could not disconnect account: ${errorMessage(err)}`, "error"),
    });
  };

  const resync = (source: "lichess" | "chess_com") => {
    const username = source === "lichess" ? user.lichess_username : user.chess_com_username;
    if (!username) {
      push("Connect an account first.", "error");
      return;
    }
    importGames.mutate(
      { source, username },
      {
        onSuccess: () => push(`Sync queued for ${username}.`, "success"),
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
        <p className="mt-1 text-sm text-slate-400">Connect one username per platform. Disconnect it before connecting a different account; disconnecting removes that platform’s imported games.</p>
        <div className="mt-4 grid gap-3 lg:grid-cols-2">
          <AccountConnection
            label="Lichess"
            username={user.lichess_username}
            value={lichess}
            onChange={setLichess}
            onConnect={() => connect("lichess")}
            onDisconnect={() => disconnect("lichess")}
            onResync={() => resync("lichess")}
            busy={updateMe.isPending || importGames.isPending}
          />
          <AccountConnection
            label="Chess.com"
            username={user.chess_com_username}
            value={chessCom}
            onChange={setChessCom}
            onConnect={() => connect("chess_com")}
            onDisconnect={() => disconnect("chess_com")}
            onResync={() => resync("chess_com")}
            busy={updateMe.isPending || importGames.isPending}
          />
        </div>
      </Card>

      <Card>
        <CardTitle>Time classes to analyze</CardTitle>
        <p className="mt-1 text-xs text-slate-500">
          Your account history is imported; only selected time classes are analyzed. Bullet is excluded by
          default because it can add noise to your weakness profile.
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

function AccountConnection({
  label,
  username,
  value,
  onChange,
  onConnect,
  onDisconnect,
  onResync,
  busy,
}: {
  label: string;
  username: string | null;
  value: string;
  onChange: (value: string) => void;
  onConnect: () => void;
  onDisconnect: () => void;
  onResync: () => void;
  busy: boolean;
}) {
  return (
    <section className="min-w-0 rounded-xl border border-slate-800 bg-slate-950/60 p-4" aria-label={`${label} connection`}>
      <div className="flex items-center justify-between gap-3">
        <h3 className="font-semibold text-slate-100">{label}</h3>
        <span className={`pill ${username ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-300" : "border-slate-700 bg-slate-800 text-slate-400"}`}>
          {username ? "Connected" : "Not connected"}
        </span>
      </div>
      {username ? (
        <>
          <p className="mt-3 truncate text-sm text-slate-300">Account: <span className="font-medium text-white">{username}</span></p>
          <div className="mt-3 flex flex-wrap gap-2">
            <button type="button" className="btn btn-secondary min-h-10" onClick={onResync} disabled={busy}>
              {busy ? "Working…" : "Re-sync games"}
            </button>
            <button type="button" className="btn btn-danger min-h-10" onClick={onDisconnect} disabled={busy}>
              Disconnect
            </button>
          </div>
        </>
      ) : (
        <div className="mt-3 flex flex-col gap-2 sm:flex-row">
          <input className="input min-w-0 flex-1" value={value} onChange={(e) => onChange(e.target.value)} placeholder={`${label} username`} autoComplete="off" />
          <button type="button" className="btn btn-primary shrink-0" onClick={onConnect} disabled={busy || !value.trim()}>
            {busy ? "Connecting…" : "Connect"}
          </button>
        </div>
      )}
    </section>
  );
}
