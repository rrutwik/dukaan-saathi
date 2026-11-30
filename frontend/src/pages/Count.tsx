import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { useCount, useRecount } from "../api/hooks";
import type { Product } from "../api/types";
import { ArrowLeftIcon, CheckIcon } from "../components/Icons";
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
    <div>
      <div className="mx-auto max-w-3xl px-4 py-5 lg:px-8">
        <Link
          to="/inventory"
          className="-ml-2 inline-flex min-h-11 items-center gap-1.5 rounded-xl px-2 font-semibold text-brand hover:bg-brand-soft"
        >
          <ArrowLeftIcon className="size-5" />
          {ui.back}
        </Link>
        <h1 className="mt-1 font-display text-3xl leading-tight font-bold">{ui.countTitle}</h1>
        <p className="mt-1 max-w-prose text-muted">{ui.countIntro}</p>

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
    <li className={`p-4 ${done ? "rounded-2xl bg-ok-bg" : "surface"}`}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="font-semibold">{p.name}</h2>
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
          <label className="flex min-w-36 flex-1 flex-col gap-1 font-semibold">
            {ui.countLabel(unit)}
            <span className="relative block">
              <input
                type="number"
                inputMode={isLoose(p.unit) ? "decimal" : "numeric"}
                min="0"
                step={isLoose(p.unit) ? "0.001" : "1"}
                value={value}
                onChange={(e) => setValue(e.target.value)}
                className="num field min-h-14 pr-14 text-2xl"
              />
              <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 font-normal text-muted">
                {unit}
              </span>
            </span>
          </label>
          <button type="submit" disabled={count.isPending || value.trim() === ""} className="btn-primary bg-brand">
            {ui.countSave}
          </button>
          <button type="button" disabled={count.isPending} onClick={() => save(p.stock)} className="btn-tonal">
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
