/**
 * EvalCurve — x = ply (labelled as move number), y = eval in PAWNS from the
 * USER's perspective (positive = good for the user), clamped to ±10.
 * Phase bands tinted, dashed zero line, critical-moment dots colored by type,
 * click anywhere (or a dot) to seek `onSeek(ply)`.
 */
import {
  Line,
  LineChart,
  ReferenceArea,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { Moment, MoveEval, PlayerColor } from "../api/types";
import { clampPawns, evalToUserPawns, scoreLabel } from "../lib/chess";
import { momentTypeDotColor, momentTypeLabel } from "../lib/concepts";
import { moveNumberForPly, phaseRange } from "../lib/format";

export interface EvalCurveProps {
  evals: MoveEval[];
  moments: Moment[];
  /** plies played (0 = start position) — drawn as a vertical cursor */
  currentPly: number;
  userColor: PlayerColor | null;
  onSeek: (ply: number) => void;
  height?: number;
}

interface CurveDatum {
  ply: number;
  eval: number;
  moment?: Moment;
}

function CurveTooltip({
  active,
  payload,
  userColor,
}: {
  active?: boolean;
  payload?: Array<{ payload: CurveDatum }>;
  userColor: PlayerColor | null;
}) {
  if (!active || !payload || payload.length === 0) return null;
  const datum = payload[0].payload;
  return (
    <div className="rounded-lg border border-slate-700 bg-slate-900/95 px-3 py-2 text-xs shadow-lg">
      <div className="font-medium text-slate-200">
        Move {moveNumberForPly(datum.ply)} {datum.ply % 2 === 1 ? "(Black)" : "(White)"}
      </div>
      <div className="mt-0.5 text-slate-300">
        {datum.eval > 0 ? "+" : ""}
        {datum.eval.toFixed(1)} pawns
      </div>
      {datum.moment && (
        <div className="mt-1 max-w-56 text-slate-400">
          <span style={{ color: momentTypeDotColor(datum.moment.moment_type) }}>
            ● {momentTypeLabel(datum.moment.moment_type)}
          </span>{" "}
          — {datum.moment.title}
        </div>
      )}
      <div className="sr-only">{scoreLabel(0, userColor)}</div>
    </div>
  );
}

export function EvalCurve({
  evals,
  moments,
  currentPly,
  userColor,
  onSeek,
  height = 200,
}: EvalCurveProps) {
  if (evals.length === 0) {
    return (
      <div className="flex h-40 items-center justify-center rounded-lg border border-dashed border-slate-700 text-sm text-slate-500">
        No evaluations yet
      </div>
    );
  }

  const momentByPly = new Map<number, Moment>();
  for (const m of moments) momentByPly.set(m.ply, m);

  const data: CurveDatum[] = evals.map((e) => ({
    ply: e.ply,
    eval: clampPawns(evalToUserPawns(e.eval_white, userColor)),
    moment: momentByPly.get(e.ply),
  }));

  const { openingEnd, endgameStart, lastPly } = phaseRange(
    evals.map((e) => ({ ply: e.ply, phase: e.phase })),
  );
  const maxPly = Math.max(lastPly - 1, 1);
  // The cursor marks the move about to be played at the current position.
  const cursorPly = Math.min(Math.max(currentPly, 0), maxPly);

  const handleChartClick = (state: unknown) => {
    const s = state as
      | { activeLabel?: unknown; activePayload?: Array<{ payload?: CurveDatum }> }
      | null;
    if (!s) return;
    const fromPayload = s.activePayload?.[0]?.payload?.ply;
    if (typeof fromPayload === "number") {
      onSeek(fromPayload);
      return;
    }
    if (typeof s.activeLabel === "number") onSeek(s.activeLabel);
  };

  return (
    <div className="w-full">
      <div style={{ width: "100%", height }} className="cursor-pointer select-none">
        <ResponsiveContainer width="100%" height="100%">
          <LineChart
            data={data}
            margin={{ top: 8, right: 6, bottom: 0, left: 0 }}
            onClick={handleChartClick}
          >
            <ReferenceArea
              x1={0}
              x2={openingEnd - 1}
              fill="#22c55e"
              fillOpacity={0.07}
              ifOverflow="extendDomain"
            />
            <ReferenceArea
              x1={openingEnd - 1}
              x2={endgameStart - 1}
              fill="#f59e0b"
              fillOpacity={0.07}
              ifOverflow="extendDomain"
            />
            <ReferenceArea
              x1={endgameStart - 1}
              x2={maxPly}
              fill="#ef4444"
              fillOpacity={0.07}
              ifOverflow="extendDomain"
            />
            <XAxis
              dataKey="ply"
              type="number"
              domain={[0, maxPly]}
              allowDecimals={false}
              tickFormatter={(v: number) => String(moveNumberForPly(v))}
              tick={{ fill: "#64748b", fontSize: 10 }}
              axisLine={false}
              tickLine={false}
              minTickGap={26}
              height={18}
            />
            <YAxis
              domain={[-10, 10]}
              ticks={[-10, -5, 0, 5, 10]}
              width={34}
              tickFormatter={(v: number) => (v > 0 ? `+${v}` : String(v))}
              tick={{ fill: "#64748b", fontSize: 10 }}
              axisLine={false}
              tickLine={false}
            />
            <ReferenceLine y={0} stroke="#475569" strokeDasharray="4 4" />
            <ReferenceLine x={cursorPly} stroke="#34d399" strokeWidth={1.5} />
            <Tooltip content={<CurveTooltip userColor={userColor} />} />
            <Line
              type="linear"
              dataKey="eval"
              stroke="#34d399"
              strokeWidth={2}
              isAnimationActive={false}
              activeDot={{ r: 3, fill: "#34d399" }}
              dot={(props: { key?: string; cx?: number; cy?: number; payload?: CurveDatum }) => {
                const { key, cx, cy, payload } = props;
                if (cx === undefined || cy === undefined || !payload) {
                  return <g key={key} />;
                }
                const moment = payload.moment;
                return (
                  <circle
                    key={key}
                    cx={cx}
                    cy={cy}
                    r={moment ? 4.5 : 1.6}
                    fill={moment ? momentTypeDotColor(moment.moment_type) : "#34d399"}
                    stroke={moment ? "#020617" : "none"}
                    strokeWidth={moment ? 1.5 : 0}
                    style={{ cursor: "pointer" }}
                    onClick={(event) => {
                      event.stopPropagation();
                      onSeek(payload.ply);
                    }}
                  />
                );
              }}
            />
          </LineChart>
        </ResponsiveContainer>
      </div>

      <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 px-1 text-[11px] text-slate-500">
        <span className="inline-flex items-center gap-1">
          <span className="h-2 w-2 rounded-sm bg-emerald-500/40" /> Opening
        </span>
        <span className="inline-flex items-center gap-1">
          <span className="h-2 w-2 rounded-sm bg-amber-500/40" /> Middlegame
        </span>
        <span className="inline-flex items-center gap-1">
          <span className="h-2 w-2 rounded-sm bg-red-500/40" /> Endgame
        </span>
        <span className="ml-auto inline-flex items-center gap-1">
          <span className="h-2 w-2 rounded-full bg-red-500" /> Tactical ·
          <span className="h-2 w-2 rounded-full bg-orange-500" /> Strategic ·
          <span className="h-2 w-2 rounded-full bg-blue-500" /> Time
        </span>
      </div>
    </div>
  );
}
