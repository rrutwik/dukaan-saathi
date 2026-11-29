import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { useCount, useRecount } from "../api/hooks";
import type { Product } from "../api/types";
import { CheckIcon } from "../components/Icons";
import { useRole } from "../role";
import { isLoose, qty, ui, unitLabel } from "../strings";

/**
 * The weekly shelf count of fast sellers. The list is kept as it was when
 * the page opened, so a counted row stays (with a tick) instead of jumping away.
 */
export function Count() {
  const due = useRecount();
  const role = useRole();
  const [list, setList] = useState<Product[] | null>(null);
  const [counted, setCounted] = useState<Record<number, number>>({}); // product id → difference, display units

  useEffect(() => {
    if (due.data && list === null) setList(due.data);
  }, [due.data, list]);

  const allDone = list !== null && list.length > 0 && list.every((p) => p.id in counted);

  return (
    <div className="flex-1 overflow-y-auto">
      <div className="mx-auto max-w-3xl px-4 py-5 lg:px-8">
        <Link to="/inventory" className="inline-flex min-h-11 items-center font-semibold text-brand hover:underline">
          ← {ui.back}
        </Link>
        <h1 className="mt-1 font-display text-3xl font-bold">{ui.countTitle}</h1>
        <p className="mt-1 max-w-prose text-lg text-muted">{ui.countIntro}</p>

        {role !== "owner" && <p className="mt-4 font-semibold">{ui.ownerOnly}</p>}
        {role === "owner" && (
          <>
            {list === null && <p className="mt-4 text-muted">{ui.loading}</p>}
            {list?.length === 0 && <p className="mt-4 text-lg">{ui.countNone}</p>}
            <ul className="mt-5 flex flex-col gap-3">
              {list?.map((p) => (
                <CountRow
                  key={p.id}
                  product={p}
                  diff={counted[p.id]}
                  onCounted={(d) => setCounted((c) => ({ ...c, [p.id]: d }))}
                />
              ))}
            </ul>
            {allDone && (
              <p className="mt-5 flex items-center gap-2 text-lg font-bold text-ok" role="status">
                <CheckIcon />
                {ui.countAllDone}
              </p>
            )}
          </>
        )}
      </div>
    </div>
  );
}

interface RowProps {
  product: Product;
  diff?: number;
  onCounted: (diff: number) => void;
}

function CountRow({ product: p, diff, onCounted }: RowProps) {
  const [value, setValue] = useState("");
  const count = useCount();
  const unit = unitLabel[p.unit];
  const done = diff !== undefined;

  const save = (n: number) =>
    count.mutate({ id: p.id, qty: n }, { onSuccess: (after) => onCounted(after.stock - p.stock) });

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (value.trim() !== "") save(Number(value));
  };

  return (
    <li className={`rounded-2xl border bg-paper p-4 ${done ? "border-l-4 border-line border-l-ok" : "border-line"}`}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="text-lg font-bold">{p.name}</h2>
        <p className="text-muted">
          {ui.countExpected}{" "}
          <span className="num text-2xl font-bold text-ink">
            {qty(p.stock)} {unit}
          </span>
        </p>
      </div>

      {done ? (
        <p className="mt-2 flex items-center gap-2 font-semibold text-ok">
          <CheckIcon className="size-5" />
          {diff === 0 ? ui.countDone : ui.countDiff(`${diff > 0 ? "+" : ""}${qty(diff)} ${unit}`)}
        </p>
      ) : (
        <form onSubmit={onSubmit} className="mt-3 flex flex-wrap items-end gap-3">
          <label className="flex min-w-36 flex-1 flex-col gap-1 font-medium">
            {ui.countLabel(unit)}
            <input
              type="number"
              inputMode={isLoose(p.unit) ? "decimal" : "numeric"}
              min="0"
              step={isLoose(p.unit) ? "0.001" : "1"}
              value={value}
              onChange={(e) => setValue(e.target.value)}
              className="num min-h-14 w-full rounded-xl border-2 border-line-strong bg-paper px-3 text-2xl focus:border-ink focus:outline-none"
            />
          </label>
          <button
            type="submit"
            disabled={count.isPending || value.trim() === ""}
            className="min-h-14 rounded-xl bg-brand px-5 font-bold text-brand-ink disabled:opacity-50"
          >
            {ui.countSave}
          </button>
          <button
            type="button"
            disabled={count.isPending}
            onClick={() => save(p.stock)}
            className="min-h-14 rounded-xl border-2 border-line-strong px-5 font-bold hover:bg-canvas disabled:opacity-50"
          >
            {ui.countMatches}
          </button>
          {count.isError && (
            <p className="w-full font-semibold text-danger" role="alert">
              {ui.saveFailed}
            </p>
          )}
        </form>
      )}
    </li>
  );
}
