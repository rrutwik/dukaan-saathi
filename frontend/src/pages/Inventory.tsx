import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useProducts, useUpdateBatch, useUpdateProduct } from "../api/hooks";
import type { Batch, Product, Unit } from "../api/types";
import { useRole } from "../role";
import { isLoose, qty, rupees, ui, unitLabel } from "../strings";

// searchDelayMs waits for typing to pause before searching.
const searchDelayMs = 250;
// soonDays: a batch expiring within this many days gets an amber badge.
const soonDays = 7;
// paisePerRupee converts form rupees to API paise.
const paisePerRupee = 100;

function useDebounced(value: string, delayMs: number): string {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setDebounced(value), delayMs);
    return () => clearTimeout(t);
  }, [value, delayMs]);
  return debounced;
}

/** Which form is open: a product's defaults or one batch. */
type Editing = { kind: "product" | "batch"; id: number } | null;

export function Inventory() {
  const [query, setQuery] = useState("");
  const q = useDebounced(query.trim(), searchDelayMs);
  const products = useProducts(q);
  const role = useRole();
  const [editing, setEditing] = useState<Editing>(null);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="border-b-2 border-line bg-paper p-3">
        <label htmlFor="search" className="sr-only">
          {ui.searchLabel}
        </label>
        <input
          id="search"
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={ui.searchPlaceholder}
          autoComplete="off"
          className="min-h-14 w-full rounded-xl border-2 border-ink bg-paper px-4 text-lg placeholder:text-muted"
        />
        {role !== "owner" && <p className="mt-2 text-muted">{ui.ownerOnly}</p>}
      </div>

      <div className="flex-1 overflow-y-auto px-4 py-3">
        {products.isPending && <p className="text-muted">{ui.loading}</p>}
        {products.isError && (
          <div className="rounded-2xl border-2 border-danger bg-danger-bg p-4" role="alert">
            <p className="font-semibold text-danger">{ui.loadFailed}</p>
            <button
              type="button"
              onClick={() => products.refetch()}
              className="mt-3 min-h-14 w-full rounded-xl border-2 border-danger bg-paper font-semibold text-danger"
            >
              {ui.retry}
            </button>
          </div>
        )}
        {products.data?.length === 0 && <p className="text-muted">{ui.noResults}</p>}
        <ul className="flex flex-col gap-3">
          {products.data?.map((p) => (
            <ProductCard
              key={p.id}
              product={p}
              isOwner={role === "owner"}
              editing={editing}
              setEditing={setEditing}
            />
          ))}
        </ul>
      </div>
    </div>
  );
}

interface CardProps {
  product: Product;
  isOwner: boolean;
  editing: Editing;
  setEditing: (e: Editing) => void;
}

function ProductCard({ product: p, isOwner, editing, setEditing }: CardProps) {
  const unit = unitLabel[p.unit];
  const expired = p.stock - p.sellable;
  const editingDefaults = editing?.kind === "product" && editing.id === p.id;
  const done = () => setEditing(null);

  return (
    <li className={`rounded-2xl border-2 bg-paper p-4 ${p.low ? "border-low" : "border-line"}`}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-lg font-semibold">{p.name}</p>
          {p.name_hi && <p className="text-muted">{p.name_hi}</p>}
        </div>
        <div className="text-right">
          <p className={`text-2xl font-bold tabular-nums ${p.low ? "text-low" : ""}`}>
            {qty(p.sellable)} <span className="text-lg">{unit}</span>
          </p>
          {p.low && <p className="font-bold text-low">{ui.low}</p>}
          {expired > 0 && (
            <p className="font-semibold text-danger">
              +{qty(expired)} {ui.expired}
            </p>
          )}
        </div>
      </div>

      <p className="mt-1 text-muted">
        {isLoose(p.unit) ? ui.rateShort : ui.mrpShort} {rupees(p.mrp_paise)} / {unit}
        {isOwner && ` · ${ui.costShort} ${rupees(p.cost_paise)}`}
      </p>
      <p className="text-muted">{p.per_day > 0 ? ui.perDay(qty(p.per_day), unit) : ui.notSelling}</p>

      <h3 className="mt-3 font-semibold">{ui.batches}</h3>
      {p.batches.length === 0 ? (
        <p className="text-muted">{ui.noBatches}</p>
      ) : (
        <ul className="mt-1 flex flex-col gap-2">
          {p.batches.map((b) => (
            <BatchRow
              key={b.id}
              batch={b}
              unit={p.unit}
              isOwner={isOwner}
              editing={editing?.kind === "batch" && editing.id === b.id}
              onEdit={() => setEditing({ kind: "batch", id: b.id })}
              onDone={done}
            />
          ))}
        </ul>
      )}

      {editingDefaults ? (
        <DefaultsForm product={p} onDone={done} />
      ) : (
        isOwner && (
          <button
            type="button"
            onClick={() => setEditing({ kind: "product", id: p.id })}
            className="mt-3 min-h-14 w-full rounded-xl border-2 border-brand font-semibold text-brand"
          >
            {ui.editDefaults}
          </button>
        )
      )}
    </li>
  );
}

function formatDate(iso: string): string {
  return new Date(`${iso}T00:00:00`).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" });
}

function ExpiryBadge({ batch: b }: { batch: Batch }) {
  if (!b.expires_on || b.days_to_expiry === undefined) {
    return <span className="text-muted">{ui.noExpiry}</span>;
  }
  const days = b.days_to_expiry;
  if (b.expired) {
    return (
      <span className="rounded-lg bg-danger px-2 font-bold text-white">
        {ui.expired} · {ui.expiredAgo(-days)}
      </span>
    );
  }
  const soon = days <= soonDays;
  return (
    <span className={soon ? "rounded-lg bg-warn-bg px-2 font-semibold text-warn" : "text-muted"}>
      {soon ? ui.expiresIn(days) : formatDate(b.expires_on)}
    </span>
  );
}

interface BatchRowProps {
  batch: Batch;
  unit: Unit;
  isOwner: boolean;
  editing: boolean;
  onEdit: () => void;
  onDone: () => void;
}

function BatchRow({ batch: b, unit, isOwner, editing, onEdit, onDone }: BatchRowProps) {
  return (
    <li className={`rounded-xl border-2 p-3 ${b.expired ? "border-danger" : "border-line"}`}>
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <span className="font-bold tabular-nums">
          {qty(b.qty)} {unitLabel[unit]}
          {!isLoose(unit) && (
            <span className="font-normal text-muted">
              {" "}
              · {ui.mrpShort} {rupees(b.mrp_paise)}
            </span>
          )}
        </span>
        <ExpiryBadge batch={b} />
      </div>
      {editing ? (
        <BatchForm batch={b} unit={unit} onDone={onDone} />
      ) : (
        isOwner && (
          <button
            type="button"
            onClick={onEdit}
            className="mt-2 min-h-14 w-full rounded-xl border-2 border-line font-semibold text-brand"
          >
            {ui.editBatch}
          </button>
        )
      )}
    </li>
  );
}

const field = "min-h-14 w-full rounded-xl border-2 border-ink bg-paper px-3 text-lg tabular-nums";

function NumberField(props: { label: string; value: string; onChange: (v: string) => void; step: string }) {
  return (
    <label className="flex flex-col gap-1 font-medium">
      {props.label}
      <input
        type="number"
        inputMode="decimal"
        min="0"
        step={props.step}
        required
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        className={field}
      />
    </label>
  );
}

function FormButtons({ pending, failed, onDone }: { pending: boolean; failed: boolean; onDone: () => void }) {
  return (
    <>
      {failed && (
        <p className="font-semibold text-danger" role="alert">
          {ui.saveFailed}
        </p>
      )}
      <div className="grid grid-cols-2 gap-3">
        <button
          type="submit"
          disabled={pending}
          className="min-h-14 rounded-xl bg-brand font-bold text-brand-ink disabled:opacity-60"
        >
          {ui.save}
        </button>
        <button type="button" onClick={onDone} className="min-h-14 rounded-xl border-2 border-ink font-bold">
          {ui.cancel}
        </button>
      </div>
    </>
  );
}

function Form({ onSubmit, children }: { onSubmit: () => void; children: ReactNode }) {
  const submit = (e: FormEvent) => {
    e.preventDefault();
    onSubmit();
  };
  return (
    <form onSubmit={submit} className="mt-3 flex flex-col gap-3">
      {children}
    </form>
  );
}

const toPaise = (rupeesText: string) => Math.round(Number(rupeesText) * paisePerRupee);
const qtyStep = (u: Unit) => (isLoose(u) ? "0.001" : "1");

function DefaultsForm({ product: p, onDone }: { product: Product; onDone: () => void }) {
  const [mrp, setMrp] = useState(String(p.mrp_paise / paisePerRupee));
  const [cost, setCost] = useState(String(p.cost_paise / paisePerRupee));
  const [lowAt, setLowAt] = useState(String(p.low_stock_at));
  const update = useUpdateProduct();

  const save = () =>
    update.mutate(
      {
        id: p.id,
        update: { mrp_paise: toPaise(mrp), cost_paise: toPaise(cost), low_stock_at: Number(lowAt) },
      },
      { onSuccess: onDone },
    );

  return (
    <Form onSubmit={save}>
      <NumberField label={isLoose(p.unit) ? ui.rate : ui.mrp} value={mrp} onChange={setMrp} step="0.01" />
      <NumberField label={ui.cost} value={cost} onChange={setCost} step="0.01" />
      <NumberField
        label={`${ui.lowAt} (${unitLabel[p.unit]})`}
        value={lowAt}
        onChange={setLowAt}
        step={qtyStep(p.unit)}
      />
      <FormButtons pending={update.isPending} failed={update.isError} onDone={onDone} />
    </Form>
  );
}

function BatchForm({ batch: b, unit, onDone }: { batch: Batch; unit: Unit; onDone: () => void }) {
  const [count, setCount] = useState(String(b.qty));
  const [mrp, setMrp] = useState(String(b.mrp_paise / paisePerRupee));
  const [cost, setCost] = useState(String(b.cost_paise / paisePerRupee));
  const [expiry, setExpiry] = useState(b.expires_on);
  const update = useUpdateBatch();
  const loose = isLoose(unit);

  const save = () =>
    update.mutate(
      {
        id: b.id,
        update: {
          qty: Number(count),
          // Loose goods share one rate, edited on the product.
          ...(loose ? {} : { mrp_paise: toPaise(mrp) }),
          cost_paise: toPaise(cost),
          expires_on: expiry,
        },
      },
      { onSuccess: onDone },
    );

  return (
    <Form onSubmit={save}>
      <NumberField label={`${ui.stock} (${unitLabel[unit]})`} value={count} onChange={setCount} step={qtyStep(unit)} />
      {!loose && <NumberField label={ui.mrp} value={mrp} onChange={setMrp} step="0.01" />}
      <NumberField label={ui.cost} value={cost} onChange={setCost} step="0.01" />
      <label className="flex flex-col gap-1 font-medium">
        {ui.expiry}
        <input type="date" value={expiry} onChange={(e) => setExpiry(e.target.value)} className={field} />
      </label>
      <FormButtons pending={update.isPending} failed={update.isError} onDone={onDone} />
    </Form>
  );
}
