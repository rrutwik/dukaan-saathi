import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { useProducts, useRecount } from "../api/hooks";
import type { Product } from "../api/types";
import { ClipboardIcon, SearchIcon } from "../components/Icons";
import { ProductSheet, soonDays } from "../components/ProductSheet";
import { useRole } from "../role";
import { isLoose, qty, rupees, ui, unitLabel, unitText } from "../strings";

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

/** The filter chips. The choice and the search live in the URL (?filter=, ?q=), so links can open them. */
type Filter = "all" | "low" | "expiring" | "dead";

const filters: { id: Filter; label: string; tone: string }[] = [
  { id: "all", label: ui.filterAll, tone: "" },
  { id: "low", label: ui.filterLow, tone: "text-low" },
  { id: "expiring", label: ui.filterExpiring, tone: "text-warn" },
  { id: "dead", label: ui.filterDead, tone: "" },
];

function asFilter(v: string | null): Filter {
  return filters.some((f) => f.id === v) ? (v as Filter) : "all";
}

/** A batch has expired, or one expires within soonDays. */
function expiring(p: Product): boolean {
  return p.batches.some((b) => b.expired || (b.days_to_expiry !== undefined && b.days_to_expiry <= soonDays));
}

function matches(p: Product, f: Filter): boolean {
  switch (f) {
    case "low":
      return p.low;
    case "expiring":
      return expiring(p);
    case "dead":
      return p.per_day === 0;
    default:
      return true;
  }
}

export function Inventory() {
  const [params, setParams] = useSearchParams();
  const query = params.get("q") ?? "";
  const filter = asFilter(params.get("filter"));
  const q = useDebounced(query.trim(), searchDelayMs);
  const products = useProducts(q);
  const role = useRole();
  const isOwner = role === "owner";
  const [openId, setOpenId] = useState<number | null>(null);

  const set = (key: "q" | "filter", value: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (value === "" || (key === "filter" && value === "all")) next.delete(key);
        else next.set(key, value);
        return next;
      },
      { replace: true },
    );

  const all = products.data ?? [];
  const shown = all.filter((p) => matches(p, filter));
  const open = all.find((p) => p.id === openId);

  return (
    <div>
      {/* The search and filters stay under the header while the list scrolls. */}
      <div className="sticky top-(--header-h) z-20 bg-paper/95 shadow-[0_1px_0_var(--color-line)] backdrop-blur">
        <div className="mx-auto flex max-w-3xl flex-col gap-2.5 px-4 py-3 lg:px-8">
          <label htmlFor="search" className="relative block">
            <span className="sr-only">{ui.searchLabel}</span>
            <SearchIcon className="pointer-events-none absolute top-1/2 left-3.5 size-5.5 -translate-y-1/2 text-muted" />
            <input
              id="search"
              type="search"
              value={query}
              onChange={(e) => set("q", e.target.value)}
              placeholder={ui.searchPlaceholder}
              autoComplete="off"
              className="field min-h-14 rounded-2xl pl-11"
            />
          </label>
          <div role="group" aria-label={ui.filterLabel} className="flex flex-wrap gap-2">
            {filters.map((f) => {
              const on = filter === f.id;
              const n = all.filter((p) => matches(p, f.id)).length;
              return (
                <button
                  key={f.id}
                  type="button"
                  aria-pressed={on}
                  onClick={() => set("filter", f.id)}
                  className={`min-h-11 rounded-full px-3.5 font-semibold ${on ? "bg-ink text-white" : "bg-tint text-ink"}`}
                >
                  {f.label}{" "}
                  <span className={on ? "font-normal opacity-80" : `font-bold ${n > 0 ? f.tone || "text-muted" : "text-muted"}`}>
                    {n}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      </div>

      <div className="mx-auto flex max-w-3xl flex-col gap-3 px-4 py-4 lg:px-8">
        {isOwner && q === "" && filter === "all" && <CountBanner />}
        {products.isPending && <p className="text-muted">{ui.loading}</p>}
        {products.isError && (
          <div className="surface p-4" role="alert">
            <p className="font-semibold text-danger">{ui.loadFailed}</p>
            <button type="button" onClick={() => products.refetch()} className="btn-tonal mt-3 min-h-12">
              {ui.retry}
            </button>
          </div>
        )}
        {products.data && shown.length === 0 && <p className="text-muted">{ui.noResults}</p>}
        {shown.length > 0 && (
          <ul className="surface divide-y divide-line overflow-hidden">
            {shown.map((p) => (
              <ProductRow key={p.id} product={p} onOpen={() => setOpenId(p.id)} />
            ))}
          </ul>
        )}
      </div>

      {open && <ProductSheet product={open} isOwner={isOwner} onClose={() => setOpenId(null)} />}
    </div>
  );
}

/** The weekly count reminder, shown to the owner while fast sellers are due. */
function CountBanner() {
  const due = useRecount();
  const n = due.data?.length ?? 0;
  if (n === 0) return null;
  return (
    <section className="flex items-center gap-3 rounded-2xl bg-warn-bg py-2.5 pr-2.5 pl-3.5">
      <ClipboardIcon className="size-6 shrink-0 text-warn" />
      <p className="min-w-0 flex-1 leading-tight">
        <span className="block font-semibold">{ui.countBannerTitle}</span>
        <span className="block text-muted">{ui.countBannerText(n)}</span>
      </p>
      <Link to="/inventory/count" className="btn-primary min-h-12 shrink-0 px-4">
        {ui.countStart}
      </Link>
    </section>
  );
}

/** The one status a row shows, most important first: low, expired stock, expiring soon. */
function Status({ product: p }: { product: Product }) {
  if (p.low) return <span className="pill bg-danger text-white">{ui.low}</span>;
  const expired = p.stock - p.sellable;
  if (expired > 0) return <span className="pill bg-danger-bg text-danger">{ui.expiredExtra(qty(expired))}</span>;
  const soonest = p.batches.find((b) => !b.expired && b.days_to_expiry !== undefined && b.days_to_expiry <= soonDays);
  if (soonest?.days_to_expiry !== undefined) {
    return <span className="pill bg-warn-bg text-warn">{ui.expiresIn(soonest.days_to_expiry)}</span>;
  }
  return null;
}

function ProductRow({ product: p, onOpen }: { product: Product; onOpen: () => void }) {
  const loose = isLoose(p.unit);
  const unit = unitLabel[p.unit];
  const price = loose ? ui.ratePer(rupees(p.mrp_paise), unit) : `${ui.mrpShort} ${rupees(p.mrp_paise)}`;
  const speed = p.per_day > 0 ? ui.perDayShort(qty(p.per_day), loose ? unit : undefined) : ui.notSellingShort;
  return (
    <li>
      <button
        type="button"
        onClick={onOpen}
        className="flex min-h-17 w-full items-center gap-3 py-2.5 pr-3.5 pl-4 text-left hover:bg-canvas/60"
      >
        <span className="min-w-0 flex-1">
          <span className="block font-semibold">{p.name}</span>
          <span className="block text-muted">
            {price} · {speed}
          </span>
        </span>
        <span className="flex shrink-0 flex-col items-end gap-0.5">
          <span>
            <span className={`num text-2xl font-extrabold ${p.low ? "text-low" : ""}`}>{qty(p.sellable)}</span>{" "}
            <span className="text-muted">{unitText(p.sellable, p.unit)}</span>
          </span>
          <Status product={p} />
        </span>
      </button>
    </li>
  );
}
