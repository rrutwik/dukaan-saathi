import type { ComponentType } from "react";
import { ApiError } from "../api/client";
import { useToday, useUndo } from "../api/hooks";
import type { Movement, MovementKind } from "../api/types";
import { BagIcon, ClipboardIcon, TrashIcon, TruckIcon, UndoIcon } from "../components/Icons";
import { movementLabel, qty, rupees, ui, unitLabel, unitText } from "../strings";

/** Each kind gets an icon; only thrown-away stock is red (red means a problem). */
const kindIcon: Record<MovementKind, ComponentType<{ className?: string }>> = {
  sale: BagIcon,
  received: TruckIcon,
  discard: TrashIcon,
  edit: ClipboardIcon,
  undo: UndoIcon,
};

function time(iso: string): string {
  return new Date(iso).toLocaleTimeString("en-IN", { hour: "numeric", minute: "2-digit" });
}

function longDate(iso: string): string {
  return new Date(`${iso}T00:00:00`).toLocaleDateString("en-IN", { weekday: "long", day: "numeric", month: "long" });
}

export function Today() {
  const today = useToday();

  if (today.isPending) return <p className="p-4 text-muted">{ui.loading}</p>;
  if (today.isError) {
    return (
      <div className="surface m-4 p-4" role="alert">
        <p className="font-semibold text-danger">{ui.loadFailed}</p>
        <button type="button" onClick={() => today.refetch()} className="btn-tonal mt-3 min-h-12">
          {ui.retry}
        </button>
      </div>
    );
  }

  const d = today.data;
  const negative = d.profit_paise !== undefined && d.profit_paise < 0;
  const thrown = d.loss_paise !== undefined && d.discarded > 0;
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-4 px-4 py-5 lg:px-8">
      <div>
        <h1 className="font-display text-3xl leading-tight font-bold">{ui.todayTitle}</h1>
        <p className="text-sm text-muted">{longDate(d.date)}</p>
      </div>

      <section className={`grid gap-2.5 ${d.profit_paise !== undefined ? "grid-cols-2" : "grid-cols-1"}`}>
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
        {thrown && (
          <div className="surface col-span-full flex items-baseline justify-between gap-3 px-4 py-3">
            <p>
              <span className="text-muted">{ui.loss}</span>{" "}
              <span className="text-sm text-muted">· {ui.discardedCount(d.discarded)}</span>
            </p>
            <p className="num text-2xl font-extrabold text-danger">{rupees(d.loss_paise ?? 0)}</p>
          </div>
        )}
      </section>

      {d.below_cost && d.below_cost.length > 0 && (
        <p className="rounded-2xl bg-warn-bg px-4 py-3 text-warn" role="note">
          {ui.belowCost(d.below_cost.join(", "))}
        </p>
      )}

      {d.movements.length === 0 ? (
        <p className="max-w-prose text-muted">{ui.noMovements}</p>
      ) : (
        <ul className="surface divide-y divide-line overflow-hidden">
          {d.movements.map((m) => (
            <MovementRow key={m.id} m={m} />
          ))}
        </ul>
      )}
    </div>
  );
}

function Stat({ label, value, sub, danger }: { label: string; value: string; sub: string; danger?: boolean }) {
  return (
    <div className="surface min-w-0 px-4 py-3">
      <p className="text-muted">{label}</p>
      <p className={`num truncate text-3xl font-extrabold ${danger ? "text-danger" : ""}`}>{value}</p>
      <p className="text-sm text-muted">{sub}</p>
    </div>
  );
}

function MovementRow({ m }: { m: Movement }) {
  const undo = useUndo();
  const Icon = kindIcon[m.kind];
  const amount = `${m.qty > 0 ? "+" : "−"}${qty(Math.abs(m.qty))} ${unitText(Math.abs(m.qty), m.unit)}`;
  const role = m.role === "owner" ? ui.owner : ui.helper;
  const price = m.kind === "sale" && m.price_paise !== undefined ? ui.perUnit(rupees(m.price_paise), unitLabel[m.unit]) : null;
  // The server's reply explains a refused undo (too late, stock already sold).
  const refused = undo.data && undo.data.kind !== "answer" ? undo.data.display : null;
  const failed = undo.error ? (undo.error instanceof ApiError && undo.error.status === 0 ? ui.networkError : ui.serverError) : null;
  const discard = m.kind === "discard";

  return (
    <li className={`flex items-center gap-3 py-3 pr-3 pl-3.5 ${m.undone ? "bg-canvas/50" : ""}`}>
      <span
        className={`flex size-10 shrink-0 items-center justify-center rounded-xl ${
          discard && !m.undone ? "bg-danger-bg text-danger" : `bg-tint ${m.undone ? "text-muted" : "text-ink"}`
        }`}
      >
        <Icon className="size-5" />
      </span>
      <div className="min-w-0 flex-1">
        <p className={`font-semibold ${m.undone ? "text-muted" : ""}`}>
          {movementLabel[m.kind]} {m.product}
        </p>
        <p className="text-sm text-muted">
          {time(m.at)} · {ui.by(role)}
          {price && ` · ${price}`}
          {m.undone && ` · ${ui.undoneTag}`}
        </p>
        {(refused || failed) && (
          <p className="font-semibold text-danger" role="alert">
            {refused ?? failed}
          </p>
        )}
      </div>
      <div className="flex shrink-0 flex-col items-end gap-1">
        <span className={`num text-xl font-bold ${m.undone ? "text-muted line-through" : ""}`}>{amount}</span>
        {m.undo_id !== undefined && (
          <button
            type="button"
            disabled={undo.isPending}
            onClick={() => m.undo_id !== undefined && undo.mutate(m.undo_id)}
            className="btn-tonal min-h-11 gap-1.5 rounded-xl px-3 text-sm font-semibold"
          >
            <UndoIcon className="size-4.5" />
            {undo.isPending ? ui.undoing : ui.undo}
          </button>
        )}
      </div>
    </li>
  );
}
