import { useToday } from "../api/hooks";
import type { Movement, MovementKind } from "../api/types";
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
      <div className="m-4 rounded-2xl border-2 border-danger bg-danger-bg p-4" role="alert">
        <p className="font-semibold text-danger">{ui.loadFailed}</p>
        <button
          type="button"
          onClick={() => today.refetch()}
          className="mt-3 min-h-14 w-full rounded-xl border-2 border-danger bg-paper font-semibold text-danger"
        >
          {ui.retry}
        </button>
      </div>
    );
  }

  const d = today.data;
  return (
    <div className="flex-1 overflow-y-auto px-4 py-4">
      <section className="grid grid-cols-2 gap-3">
        <Stat label={ui.moneyIn} value={rupees(d.revenue_paise)} sub={ui.salesCount(d.sales)} />
        {d.profit_paise !== undefined && (
          <Stat label={ui.profit} value={rupees(d.profit_paise)} sub={ui.receivedCount(d.received)} />
        )}
        {d.loss_paise !== undefined && d.discarded > 0 && (
          <Stat label={ui.loss} value={rupees(d.loss_paise)} sub={ui.discardedCount(d.discarded)} danger />
        )}
      </section>

      {d.movements.length === 0 ? (
        <p className="mt-4 text-muted">{ui.noMovements}</p>
      ) : (
        <ul className="mt-4 divide-y divide-line rounded-2xl border-2 border-line bg-paper">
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
    <div className={`rounded-2xl border-2 bg-paper p-3 ${danger ? "border-danger" : "border-line"}`}>
      <p className="text-muted">{label}</p>
      <p className={`text-2xl font-bold tabular-nums ${danger ? "text-danger" : ""}`}>{value}</p>
      <p className="text-muted">{sub}</p>
    </div>
  );
}

function MovementRow({ m }: { m: Movement }) {
  const amount = `${m.qty > 0 ? "+" : ""}${qty(m.qty)} ${unitLabel[m.unit]}`;
  const role = m.role === "owner" ? ui.owner : ui.helper;
  return (
    <li className="flex items-center justify-between gap-3 px-3 py-2">
      <div className="min-w-0">
        <p className="font-medium">
          <span className={`font-bold ${kindColor[m.kind]}`}>{movementLabel[m.kind]}</span> {m.product}
        </p>
        <p className="text-muted">
          {time(m.at)} · {ui.by(role)}
          {m.kind === "sale" && m.price_paise !== undefined && ` · ${rupees(m.price_paise)} / ${unitLabel[m.unit]}`}
        </p>
      </div>
      <span className="shrink-0 text-lg font-bold tabular-nums">{amount}</span>
    </li>
  );
}
