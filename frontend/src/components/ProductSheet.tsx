import { useState, type FormEvent, type ReactNode } from "react";
import { useUpdateBatch, useUpdateProduct } from "../api/hooks";
import type { Batch, Product, Unit } from "../api/types";
import { amountText, isLoose, qty, rupees, ui, unitLabel, unitText } from "../strings";
import { Sheet } from "./Sheet";

// soonDays: a batch expiring within this many days gets an amber badge.
export const soonDays = 7;
// paisePerRupee converts form rupees to API paise.
const paisePerRupee = 100;

/** Which form is open in the sheet: the product's defaults or one batch. */
type Editing = { kind: "product" } | { kind: "batch"; id: number } | null;

interface Props {
  product: Product;
  isOwner: boolean;
  onClose: () => void;
}

/** One product: stock, prices, speed and its batches; the owner edits them here. */
export function ProductSheet({ product: p, isOwner, onClose }: Props) {
  const [editing, setEditing] = useState<Editing>(null);
  const expired = p.stock - p.sellable;
  const loose = isLoose(p.unit);
  const done = () => setEditing(null);

  return (
    <Sheet
      label={p.name}
      onClose={onClose}
      title={
        <>
          <h2 className="font-display text-2xl leading-tight font-bold">{p.name}</h2>
          {p.name_hi && <p className="text-muted">{p.name_hi}</p>}
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
          <span className={`num text-4xl font-extrabold ${p.low ? "text-low" : ""}`}>{qty(p.sellable)}</span>
          <span className="text-muted">
            {unitText(p.sellable, p.unit)} {ui.canSell}
          </span>
          {p.low && <span className="pill bg-danger text-white">{ui.low}</span>}
          {expired > 0 && <span className="pill bg-danger-bg text-danger">{ui.expiredExtra(qty(expired))}</span>}
        </p>

        {/* The helper doesn't see cost, so two columns then. */}
        <dl className={`grid gap-2 ${isOwner ? "grid-cols-3" : "grid-cols-2"}`}>
          <Fact label={loose ? ui.rateShort : ui.mrpShort} value={`${rupees(p.mrp_paise)}${loose ? `/${unitLabel[p.unit]}` : ""}`} />
          {isOwner && <Fact label={ui.costShort} value={rupees(p.cost_paise)} />}
          <Fact
            label={ui.sells}
            value={p.per_day > 0 ? ui.perDayShort(qty(p.per_day), loose ? unitLabel[p.unit] : undefined) : "—"}
          />
        </dl>
        {p.per_day === 0 && <p className="-mt-2 text-muted">{ui.notSelling}</p>}

        <section>
          <h3 className="text-sm font-semibold text-muted">{ui.batches}</h3>
          {p.batches.length === 0 ? (
            <p className="py-2 text-muted">{ui.noBatches}</p>
          ) : (
            <ul className="divide-y divide-line">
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
        </section>

        {!isOwner && <p className="text-muted">{ui.ownerOnlyShort}</p>}
        {isOwner &&
          (editing?.kind === "product" ? (
            <DefaultsForm product={p} onDone={done} />
          ) : (
            <button type="button" onClick={() => setEditing({ kind: "product" })} className="btn-tonal w-full">
              {ui.editDefaults}
            </button>
          ))}
      </div>
    </Sheet>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 rounded-xl bg-canvas px-3 py-2">
      <dt className="text-sm text-muted">{label}</dt>
      <dd className="truncate font-semibold">{value}</dd>
    </div>
  );
}

function formatDate(iso: string): string {
  return new Date(`${iso}T00:00:00`).toLocaleDateString("en-IN", { day: "numeric", month: "short", year: "numeric" });
}

export function ExpiryBadge({ batch: b }: { batch: Batch }) {
  if (!b.expires_on || b.days_to_expiry === undefined) {
    return <span className="text-muted">{ui.noExpiry}</span>;
  }
  const days = b.days_to_expiry;
  if (b.expired) return <span className="pill bg-danger text-white">{ui.expiredAgo(-days)}</span>;
  if (days <= soonDays) return <span className="pill bg-warn-bg text-warn">{ui.expiresIn(days)}</span>;
  return <span className="text-muted">{formatDate(b.expires_on)}</span>;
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
    <li className="py-2.5">
      <div className="flex items-center justify-between gap-3">
        <div className="min-w-0">
          <p className={`font-semibold tabular-nums ${b.expired ? "text-muted" : ""}`}>
            {amountText(b.qty, unit)}
            {!isLoose(unit) && ` · ${ui.mrpShort} ${rupees(b.mrp_paise)}`}
          </p>
          <ExpiryBadge batch={b} />
        </div>
        {isOwner && !editing && (
          <button
            type="button"
            onClick={onEdit}
            aria-label={ui.editBatch}
            className="min-h-11 shrink-0 rounded-xl px-3 font-semibold text-brand hover:bg-brand-soft"
          >
            {ui.edit}
          </button>
        )}
      </div>
      {editing && <BatchForm batch={b} unit={unit} onDone={onDone} />}
    </li>
  );
}

function NumberField(props: { label: string; value: string; onChange: (v: string) => void; step: string; suffix?: string }) {
  return (
    <label className="flex flex-col gap-1 font-semibold">
      {props.label}
      <span className="relative block">
        <input
          type="number"
          inputMode="decimal"
          min="0"
          step={props.step}
          required
          value={props.value}
          onChange={(e) => props.onChange(e.target.value)}
          className={`field font-normal tabular-nums ${props.suffix ? "pr-14" : ""}`}
        />
        {props.suffix && (
          <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 font-normal text-muted">
            {props.suffix}
          </span>
        )}
      </span>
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
        <button type="submit" disabled={pending} className="btn-primary bg-brand">
          {ui.save}
        </button>
        <button type="button" onClick={onDone} className="btn-tonal">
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
    <form onSubmit={submit} className="mt-3 grid gap-3 rounded-2xl bg-canvas p-3 sm:grid-cols-2">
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
      <NumberField label={ui.lowAt} value={lowAt} onChange={setLowAt} step={qtyStep(p.unit)} suffix={unitLabel[p.unit]} />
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
      <NumberField label={ui.stock} value={count} onChange={setCount} step={qtyStep(unit)} suffix={unitLabel[unit]} />
      {!loose && <NumberField label={ui.mrp} value={mrp} onChange={setMrp} step="0.01" />}
      <NumberField label={ui.cost} value={cost} onChange={setCost} step="0.01" />
      <label className="flex flex-col gap-1 font-semibold">
        {ui.expiry}
        <input type="date" value={expiry} onChange={(e) => setExpiry(e.target.value)} className="field font-normal" />
      </label>
      <FormButtons pending={update.isPending} failed={update.isError} onDone={onDone} />
    </Form>
  );
}
