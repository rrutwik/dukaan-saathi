import { ApiError } from "../api/client";
import { useToday, useUndo } from "../api/hooks";
import type { Movement, MovementKind } from "../api/types";
import { UndoIcon } from "../components/Icons";
import { movementLabel, qty, rupees, ui, unitLabel } from "../strings";

const kindColor: Record<MovementKind, string> = {
  sale: "text-ok",
  received: "text-brand",
  discard: "text-danger",
  edit: "text-muted",
  undo: "text-muted",
};

function time(iso: string): string {
  return new Date(iso).toLocaleTimeString("en-IN", { hour: "numeric", minute: "2-digit" });
}

export function Today() {
  const today = useToday();

  if (today.isPending) return <p className="p-4 text-muted">{ui.loading}</p>;
  if (today.isError) {
    return (
      <div className="m-4 rounded-2xl border border-danger bg-danger-bg p-4" role="alert">
        <p className="font-semibold text-danger">{ui.loadFailed}</p>
        <button
          type="button"
          onClick={() => today.refetch()}
          className="mt-3 min-h-12 rounded-xl border-2 border-danger bg-paper px-5 font-semibold text-danger"
        >
          {ui.retry}
        </button>
      </div>
    );
  }

  const d = today.data;
  const negative = d.profit_paise !== undefined && d.profit_paise < 0;
  return (
    <div className="flex-1 overflow-y-auto">
      <div className="mx-auto max-w-4xl px-4 py-5 lg:px-8">
        <h1 className="font-display text-3xl font-bold">{ui.todayTitle}</h1>
        <section className="mt-3 grid grid-cols-2 gap-3 md:grid-cols-3">
          <Stat
            label={ui.moneyIn}
            value={rupees(d.revenue_paise)}
            sub={d.received > 0 ? ui.salesAndDeliveries(d.sales, d.received) : ui.salesCount(d.sales)}
          />
          {d.profit_paise !== undefined && (
            <Stat
              label={negative ? ui.lossOnSales : ui.profit}
              value={rupees(Math.abs(d.profit_paise))}
              sub={ui.profitSub}
              danger={negative}
            />
          )}
          {d.loss_paise !== undefined && d.discarded > 0 && (
            <Stat label={ui.loss} value={rupees(d.loss_paise)} sub={ui.discardedCount(d.discarded)} danger />
          )}
        </section>
        {d.below_cost && d.below_cost.length > 0 && (
          <p className="mt-3 rounded-xl bg-warn-bg p-3 font-semibold text-warn" role="note">
            {ui.belowCost(d.below_cost.join(", "))}
          </p>
        )}

        {d.movements.length === 0 ? (
          <p className="mt-6 max-w-prose text-lg text-muted">{ui.noMovements}</p>
        ) : (
          <ul className="mt-5 divide-y divide-line overflow-hidden rounded-2xl border border-line bg-paper">
            {d.movements.map((m) => (
              <MovementRow key={m.id} m={m} />
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function Stat({ label, value, sub, danger }: { label: string; value: string; sub: string; danger?: boolean }) {
  return (
    <div className={`rounded-2xl border bg-paper p-4 ${danger ? "border-l-4 border-line border-l-danger" : "border-line"}`}>
      <p className="text-muted">{label}</p>
      <p className={`num mt-1 text-3xl font-bold ${danger ? "text-danger" : ""}`}>{value}</p>
      <p className="mt-1 text-muted">{sub}</p>
    </div>
  );
}

function MovementRow({ m }: { m: Movement }) {
  const undo = useUndo();
  const amount = `${m.qty > 0 ? "+" : ""}${qty(m.qty)} ${unitLabel[m.unit]}`;
  const role = m.role === "owner" ? ui.owner : ui.helper;
  // The server's reply explains a refused undo (too late, stock already sold).
  const refused = undo.data && undo.data.kind !== "answer" ? undo.data.display : null;
  const failed = undo.error ? (undo.error instanceof ApiError && undo.error.status === 0 ? ui.networkError : ui.serverError) : null;

  return (
    <li className={`flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-4 py-3 ${m.undone ? "bg-canvas/60" : ""}`}>
      <div className="min-w-0">
        <p className={`text-lg ${m.undone ? "text-muted line-through" : ""}`}>
          <span className={`font-bold ${m.undone ? "" : kindColor[m.kind]}`}>{movementLabel[m.kind]}</span>{" "}
          <span className="font-semibold">{m.product}</span>
        </p>
        <p className="text-muted">
          {time(m.at)} {ui.by(role)}
          {m.kind === "sale" && m.price_paise !== undefined && `, ${ui.perUnit(rupees(m.price_paise), unitLabel[m.unit])}`}
        </p>
        {(refused || failed) && (
          <p className="font-semibold text-danger" role="alert">
            {refused ?? failed}
          </p>
        )}
      </div>
      <div className="flex items-center gap-3">
        {m.undone && <span className="rounded-full bg-canvas px-2.5 font-semibold text-muted">{ui.undone}</span>}
        <span className={`num text-2xl font-bold ${m.undone ? "text-muted line-through" : ""}`}>{amount}</span>
        {m.undo_id !== undefined && (
          <button
            type="button"
            disabled={undo.isPending}
            onClick={() => m.undo_id !== undefined && undo.mutate(m.undo_id)}
            className="flex min-h-11 items-center gap-1.5 rounded-xl border-2 border-line-strong px-3 font-semibold hover:bg-canvas disabled:opacity-50"
          >
            <UndoIcon className="size-5" />
            {undo.isPending ? ui.undoing : ui.undo}
          </button>
        )}
      </div>
    </li>
  );
}
