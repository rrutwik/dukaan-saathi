import { useState } from "react";
import { useNavigate } from "react-router";
import { useInsights } from "../api/hooks";
import type { Insights, Severity, Suggestion } from "../api/types";
import { actionLabel, ui } from "../strings";
import { BellIcon, ChevronRightIcon } from "./Icons";
import { Sheet } from "./Sheet";

const severityOrder: Record<Severity, number> = { high: 0, medium: 1, low: 2 };

/** Severity shows once, as the pill colour. */
const tagStyle: Record<Severity, string> = {
  high: "bg-danger text-white",
  medium: "bg-warn-bg text-warn",
  low: "bg-tint text-muted",
};

function bySeverity(list: Suggestion[]): Suggestion[] {
  return [...list].sort((a, b) => severityOrder[a.severity] - severityOrder[b.severity]);
}

function sections(data: Insights) {
  return [
    { title: ui.sectionExpiring, items: bySeverity(data.expiring), onBell: true },
    { title: ui.sectionOrder, items: bySeverity(data.reorder), onBell: true },
    { title: ui.sectionDead, items: data.dead, onBell: false },
  ].filter((s) => s.items.length > 0);
}

/**
 * The bell counts what needs doing soon: expiring stock and what to order.
 * "Not selling" stays in the list but isn't counted, or the badge would
 * never go down and would stop meaning anything.
 */
function count(data?: Insights): { total: number; urgent: boolean } {
  const due = data ? [...data.expiring, ...data.reorder] : [];
  return { total: due.length, urgent: due.some((s) => s.severity === "high") };
}

/** The Inventory link for one product, so a tap shows its stock and batches. */
function productLink(name: string): string {
  return `/inventory?q=${encodeURIComponent(name)}`;
}

/** Every suggestion with its reason, grouped: expiring, to order, not selling. */
function AttentionList({ data, onPick }: { data: Insights; onPick: (s: Suggestion) => void }) {
  const shown = sections(data);
  if (shown.length === 0) return <p className="text-muted">{ui.insightsNone}</p>;
  return (
    <div className="flex flex-col gap-5">
      {shown.map((section) => (
        <section key={section.title}>
          <h3 className="text-sm font-semibold text-muted">
            {section.title} · {section.items.length}
            {!section.onBell && <span className="font-normal"> {ui.notOnBell}</span>}
          </h3>
          <ul className="divide-y divide-line">
            {section.items.map((s) => (
              <li key={`${s.action}-${s.product_id}`}>
                <button
                  type="button"
                  onClick={() => onPick(s)}
                  className="flex w-full items-center gap-3 py-2.5 text-left hover:bg-canvas/60"
                >
                  <span className="min-w-0 flex-1">
                    <span className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold">{s.product}</span>
                      <span className={`pill ${tagStyle[s.severity]}`}>{actionLabel[s.action]}</span>
                    </span>
                    <span className="block leading-snug">{s.reason}</span>
                  </span>
                  <ChevronRightIcon className="size-5 shrink-0 text-muted" />
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

/**
 * The bell in the header or sidebar: its badge shows how many things need
 * doing (red when any is urgent). Tapping it opens the full list.
 */
export function AttentionButton({ className = "" }: { className?: string }) {
  const insights = useInsights();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const { total, urgent } = count(insights.data);

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-label={ui.attentionLabel(total)}
        className={`relative flex size-12 shrink-0 items-center justify-center rounded-xl bg-black/20 hover:bg-black/30 ${className}`}
      >
        <BellIcon />
        {total > 0 && (
          <span
            className={`num absolute -top-1.5 -right-1.5 min-w-6 rounded-full px-1.5 text-center text-sm leading-6 font-bold ring-2 ring-white/80 ${
              urgent ? "bg-danger text-white" : "bg-paper text-ink"
            }`}
          >
            {total}
          </span>
        )}
      </button>
      {open && insights.data && (
        <Sheet
          label={ui.attentionTitle}
          onClose={() => setOpen(false)}
          title={
            <h2 className="flex items-baseline gap-2 font-display text-2xl leading-tight font-bold">
              {ui.attentionTitle}
              {total > 0 && <span className="num text-xl text-muted">{total}</span>}
            </h2>
          }
        >
          {(close) => (
            <AttentionList
              data={insights.data}
              onPick={(s) => {
                close();
                navigate(productLink(s.product));
              }}
            />
          )}
        </Sheet>
      )}
    </>
  );
}

/** The always-visible list beside the chat on wide screens. */
export function AttentionPanel() {
  const insights = useInsights();
  const navigate = useNavigate();
  const { total } = count(insights.data);
  return (
    <aside aria-label={ui.attentionTitle} className="flex min-h-0 flex-1 flex-col bg-paper shadow-[-1px_0_0_var(--color-line)]">
      <h2 className="flex items-baseline gap-2 px-5 pt-6 pb-3 font-display text-2xl font-bold">
        {ui.attentionTitle}
        {total > 0 && <span className="num text-lg text-muted">{total}</span>}
      </h2>
      <div className="flex-1 overflow-y-auto overscroll-contain px-5 pb-5">
        {insights.data ? (
          <AttentionList data={insights.data} onPick={(s) => navigate(productLink(s.product))} />
        ) : (
          <p className="text-muted">{ui.loading}</p>
        )}
      </div>
    </aside>
  );
}
