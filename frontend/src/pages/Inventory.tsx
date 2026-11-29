import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Link } from "react-router";
import { useProducts, useRecount, useUpdateBatch, useUpdateProduct } from "../api/hooks";
import type { Batch, Product, Unit } from "../api/types";
import { ClipboardIcon } from "../components/Icons";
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
  const isOwner = role === "owner";
  const [editing, setEditing] = useState<Editing>(null);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="border-b border-line bg-paper">
        <div className="mx-auto max-w-6xl px-4 py-3 lg:px-8">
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
            className="min-h-14 w-full rounded-2xl border-2 border-line-strong bg-paper px-4 text-lg placeholder:text-muted focus:border-ink focus:outline-none"
          />
          {!isOwner && <p className="mt-2 text-muted">{ui.ownerOnly}</p>}
        </div>
      </div>

      <div className="flex-1 overflow-y-auto">
        <div className="mx-auto max-w-6xl px-4 py-4 lg:px-8">
          {isOwner && q === "" && <CountBanner />}
          {products.isPending && <p className="text-muted">{ui.loading}</p>}
          {products.isError && (
            <div className="rounded-2xl border border-danger bg-danger-bg p-4" role="alert">
              <p className="font-semibold text-danger">{ui.loadFailed}</p>
              <button
                type="button"
                onClick={() => products.refetch()}
                className="mt-3 min-h-12 rounded-xl border-2 border-danger bg-paper px-5 font-semibold text-danger"
              >
                {ui.retry}
              </button>
            </div>
          )}
          {products.data?.length === 0 && <p className="text-muted">{ui.noResults}</p>}
          <ul className="grid items-start gap-3 md:grid-cols-2 2xl:grid-cols-3">
            {products.data?.map((p) => (
              <ProductCard key={p.id} product={p} isOwner={isOwner} editing={editing} setEditing={setEditing} />
            ))}
          </ul>
        </div>
      </div>
    </div>
  );
}

/** The weekly count reminder, shown to the owner while fast sellers are due. */
function CountBanner() {
  const due = useRecount();
  const n = due.data?.length ?? 0;
  if (n === 0) return null;
  return (
    <section className="mb-4 flex flex-col gap-3 rounded-2xl border border-l-4 border-line border-l-warn bg-paper p-4 sm:flex-row sm:items-center">
      <ClipboardIcon className="hidden size-8 shrink-0 text-warn sm:block" />
      <div className="min-w-0 flex-1">
        <h2 className="text-lg font-bold">{ui.countBannerTitle(n)}</h2>
        <p className="text-muted">{ui.countBannerText}</p>
      </div>
      <Link
        to="/inventory/count"
        className="flex min-h-12 shrink-0 items-center justify-center rounded-xl bg-ink px-5 font-semibold text-white"
      >
        {ui.countStart}
      </Link>
    </section>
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
    <li className={`rounded-2xl border bg-paper p-4 ${p.low ? "border-l-4 border-line border-l-low" : "border-line"}`}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-lg leading-tight font-bold">{p.name}</h2>
          {p.name_hi && <p className="text-muted">{p.name_hi}</p>}
        </div>
        <div className="shrink-0 text-right">
          <p className={`num text-3xl font-bold ${p.low ? "text-low" : ""}`}>
            {qty(p.sellable)} <span className="font-sans text-lg font-semibold">{unit}</span>
          </p>
          <div className="mt-1 flex justify-end gap-1.5">
            {p.low && <span className="rounded-full bg-danger px-2.5 text-[0.85rem] font-semibold text-white">{ui.low}</span>}
            {expired > 0 && (
              <span className="rounded-full bg-danger-bg px-2.5 text-[0.85rem] font-semibold text-danger">
                {ui.expiredExtra(qty(expired))}
              </span>
            )}
          </div>
        </div>
      </div>

      <dl className="mt-2 flex flex-wrap gap-x-4 text-muted">
        <div className="flex gap-1">
          <dt>{isLoose(p.unit) ? ui.rateShort : ui.mrpShort}</dt>
          <dd className="font-semibold text-ink">
            {rupees(p.mrp_paise)}/{unit}
          </dd>
        </div>
        {isOwner && (
          <div className="flex gap-1">
            <dt>{ui.costShort}</dt>
            <dd className="font-semibold text-ink">{rupees(p.cost_paise)}</dd>
          </div>
        )}
      </dl>
      <p className="text-muted">{p.per_day > 0 ? ui.perDay(qty(p.per_day), unit) : ui.notSelling}</p>

      <h3 className="mt-3 mb-1 font-semibold">{ui.batches}</h3>
      {p.batches.length === 0 ? (
        <p className="text-muted">{ui.noBatches}</p>
      ) : (
        <ul className="divide-y divide-line rounded-xl border border-line">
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
            className="mt-3 min-h-12 w-full rounded-xl border-2 border-line-strong font-semibold hover:bg-canvas"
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
      <span className="rounded-full bg-danger px-2.5 font-semibold text-white">{ui.expiredAgo(-days)}</span>
    );
  }
  const soon = days <= soonDays;
  return (
    <span className={soon ? "rounded-full bg-warn-bg px-2.5 font-semibold text-warn" : "text-muted"}>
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
    <li className={`px-3 py-2 ${b.expired ? "bg-danger-bg/60" : ""}`}>
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <span className="font-semibold tabular-nums">
          {qty(b.qty)} {unitLabel[unit]}
          {!isLoose(unit) && (
            <span className="ml-2 font-normal text-muted">
              {ui.mrpShort} {rupees(b.mrp_paise)}
            </span>
          )}
        </span>
        <div className="flex items-center gap-2">
          <ExpiryBadge batch={b} />
          {isOwner && !editing && (
            <button
              type="button"
              onClick={onEdit}
              aria-label={ui.editBatch}
              className="min-h-11 rounded-lg px-3 font-semibold text-brand underline-offset-4 hover:underline"
            >
              {ui.edit}
            </button>
          )}
        </div>
      </div>
      {editing && <BatchForm batch={b} unit={unit} onDone={onDone} />}
    </li>
  );
}

const field =
  "min-h-14 w-full rounded-xl border-2 border-line-strong bg-paper px-3 text-lg tabular-nums focus:border-ink focus:outline-none";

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
        <p className="font-semibold text-danger sm:col-span-2" role="alert">
          {ui.saveFailed}
        </p>
      )}
      <div className="grid grid-cols-2 gap-3 sm:col-span-2">
        <button
          type="submit"
          disabled={pending}
          className="min-h-14 rounded-xl bg-brand font-bold text-brand-ink disabled:opacity-60"
        >
          {ui.save}
        </button>
        <button type="button" onClick={onDone} className="min-h-14 rounded-xl border-2 border-line-strong font-bold">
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
    <form onSubmit={submit} className="mt-3 grid gap-3 sm:grid-cols-2">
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
