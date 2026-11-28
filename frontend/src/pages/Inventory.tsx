import { useEffect, useState, type FormEvent } from "react";
import { useProducts, useUpdateProduct } from "../api/hooks";
import type { Product } from "../api/types";
import { useRole } from "../role";
import { rupees, ui, unitLabel } from "../strings";

// searchDelayMs waits for typing to pause before searching.
const searchDelayMs = 250;

function useDebounced(value: string, delayMs: number): string {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setDebounced(value), delayMs);
    return () => clearTimeout(t);
  }, [value, delayMs]);
  return debounced;
}

export function Inventory() {
  const [query, setQuery] = useState("");
  const q = useDebounced(query.trim(), searchDelayMs);
  const products = useProducts(q);
  const role = useRole();
  const [editingId, setEditingId] = useState<number | null>(null);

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
            <ProductRow
              key={p.id}
              product={p}
              canEdit={role === "owner"}
              editing={editingId === p.id}
              onEdit={() => setEditingId(p.id)}
              onDone={() => setEditingId(null)}
            />
          ))}
        </ul>
      </div>
    </div>
  );
}

interface RowProps {
  product: Product;
  canEdit: boolean;
  editing: boolean;
  onEdit: () => void;
  onDone: () => void;
}

function ProductRow({ product: p, canEdit, editing, onEdit, onDone }: RowProps) {
  const unit = unitLabel[p.unit];
  return (
    <li className={`rounded-2xl border-2 bg-paper p-4 ${p.low ? "border-low" : "border-line"}`}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-lg font-semibold">{p.name}</p>
          {p.name_hi && <p className="text-muted">{p.name_hi}</p>}
        </div>
        <div className="text-right">
          <p className={`text-2xl font-bold tabular-nums ${p.low ? "text-low" : ""}`}>
            {p.stock} <span className="text-lg">{unit}</span>
          </p>
          {p.low && <p className="font-bold text-low">{ui.low}</p>}
        </div>
      </div>
      <p className="mt-1 text-muted">
        {rupees(p.price_paise)} / {unit}
      </p>

      {editing ? (
        <EditForm product={p} onDone={onDone} />
      ) : (
        canEdit && (
          <button
            type="button"
            onClick={onEdit}
            className="mt-3 min-h-14 w-full rounded-xl border-2 border-brand font-semibold text-brand"
          >
            {ui.edit}
          </button>
        )
      )}
    </li>
  );
}

function EditForm({ product: p, onDone }: { product: Product; onDone: () => void }) {
  const [stock, setStock] = useState(String(p.stock));
  const [price, setPrice] = useState(String(p.price_paise / 100));
  const [lowAt, setLowAt] = useState(String(p.low_stock_at));
  const update = useUpdateProduct();
  const counted = p.unit === "packet" || p.unit === "piece";
  const step = counted ? "1" : "0.001";

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    update.mutate(
      {
        id: p.id,
        update: {
          stock: Number(stock),
          price_paise: Math.round(Number(price) * 100),
          low_stock_at: Number(lowAt),
        },
      },
      { onSuccess: onDone },
    );
  };

  const field = "min-h-14 w-full rounded-xl border-2 border-ink bg-paper px-3 text-lg tabular-nums";
  return (
    <form onSubmit={onSubmit} className="mt-3 flex flex-col gap-3">
      <label className="flex flex-col gap-1 font-medium">
        {ui.stock} ({unitLabel[p.unit]})
        <input
          type="number"
          inputMode="decimal"
          min="0"
          step={step}
          required
          value={stock}
          onChange={(e) => setStock(e.target.value)}
          className={field}
        />
      </label>
      <label className="flex flex-col gap-1 font-medium">
        {ui.price}
        <input
          type="number"
          inputMode="decimal"
          min="0"
          step="0.01"
          required
          value={price}
          onChange={(e) => setPrice(e.target.value)}
          className={field}
        />
      </label>
      <label className="flex flex-col gap-1 font-medium">
        {ui.lowAt} ({unitLabel[p.unit]})
        <input
          type="number"
          inputMode="decimal"
          min="0"
          step={step}
          required
          value={lowAt}
          onChange={(e) => setLowAt(e.target.value)}
          className={field}
        />
      </label>
      {update.isError && (
        <p className="font-semibold text-danger" role="alert">
          {ui.saveFailed}
        </p>
      )}
      <div className="grid grid-cols-2 gap-3">
        <button
          type="submit"
          disabled={update.isPending}
          className="min-h-14 rounded-xl bg-brand font-bold text-brand-ink disabled:opacity-60"
        >
          {ui.save}
        </button>
        <button type="button" onClick={onDone} className="min-h-14 rounded-xl border-2 border-ink font-bold">
          {ui.cancel}
        </button>
      </div>
    </form>
  );
}
