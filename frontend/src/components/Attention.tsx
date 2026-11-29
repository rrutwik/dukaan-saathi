import { useEffect, useRef, useState } from "react";
import { useInsights } from "../api/hooks";
import type { Insights, Severity, Suggestion } from "../api/types";
import { actionLabel, ui } from "../strings";
import { BellIcon, CloseIcon } from "./Icons";

const severityOrder: Record<Severity, number> = { high: 0, medium: 1, low: 2 };

const tagStyle: Record<Severity, string> = {
  high: "bg-danger text-white",
  medium: "bg-warn-bg text-warn",
  low: "bg-canvas text-muted",
};

const edgeStyle: Record<Severity, string> = {
  high: "border-l-danger",
  medium: "border-l-warn",
  low: "border-l-line-strong",
};

function bySeverity(list: Suggestion[]): Suggestion[] {
  return [...list].sort((a, b) => severityOrder[a.severity] - severityOrder[b.severity]);
}

function sections(data: Insights) {
  return [
    { title: ui.sectionExpiring, items: bySeverity(data.expiring) },
    { title: ui.sectionOrder, items: bySeverity(data.reorder) },
    { title: ui.sectionDead, items: data.dead },
  ].filter((s) => s.items.length > 0);
}

function count(data?: Insights): { total: number; urgent: boolean } {
  const all = data ? [...data.expiring, ...data.reorder, ...data.dead] : [];
  return { total: all.length, urgent: all.some((s) => s.severity === "high") };
}

/** Every suggestion with its reason, grouped: expiring, to order, not selling. */
function AttentionList({ data }: { data: Insights }) {
  const shown = sections(data);
  if (shown.length === 0) return <p className="text-muted">{ui.insightsNone}</p>;
  return (
    <div className="flex flex-col gap-6">
      {shown.map((section) => (
        <section key={section.title}>
          <h3 className="mb-2 flex items-baseline gap-2 text-lg font-bold">
            {section.title}
            <span className="num text-base font-semibold text-muted">{section.items.length}</span>
          </h3>
          <ul className="flex flex-col gap-2">
            {section.items.map((s) => (
              <li
                key={`${s.action}-${s.product_id}`}
                className={`rounded-xl border border-l-4 border-line bg-paper p-3 ${edgeStyle[s.severity]}`}
              >
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold">{s.product}</span>
                  <span className={`rounded-full px-2.5 text-[0.85rem] font-semibold ${tagStyle[s.severity]}`}>
                    {actionLabel[s.action]}
                  </span>
                </div>
                <p className="mt-1 leading-snug text-ink/90">{s.reason}</p>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

/**
 * The header bell on phones and tablets: its badge shows how many things
 * need attention (red when any is urgent). Tapping it opens the full list.
 */
export function AttentionButton({ className = "" }: { className?: string }) {
  const insights = useInsights();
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
            className={`num absolute -top-1.5 -right-1.5 min-w-7 rounded-full px-1.5 py-0.5 text-center text-base font-bold ring-2 ring-white/80 ${
              urgent ? "bg-danger text-white" : "bg-paper text-ink"
            }`}
          >
            {total}
          </span>
        )}
      </button>
      {open && insights.data && <AttentionSheet data={insights.data} onClose={() => setOpen(false)} />}
    </>
  );
}

function AttentionSheet({ data, onClose }: { data: Insights; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);

  // A modal <dialog> traps focus and closes on Escape or the back gesture.
  useEffect(() => {
    ref.current?.showModal();
  }, []);

  return (
    <dialog
      ref={ref}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && ref.current?.close()}
      className="m-0 ml-auto h-dvh max-h-none w-full max-w-none bg-canvas p-0 text-ink backdrop:bg-ink/50 sm:max-w-md sm:shadow-2xl"
    >
      <div className="flex h-full flex-col">
        <header className="flex items-center justify-between gap-3 border-b border-line bg-paper px-4 py-3">
          <h2 className="font-display text-2xl font-bold">{ui.attentionTitle}</h2>
          <button
            type="button"
            onClick={() => ref.current?.close()}
            aria-label={ui.close}
            className="flex size-12 items-center justify-center rounded-xl border border-line hover:bg-canvas"
          >
            <CloseIcon />
          </button>
        </header>
        <div className="flex-1 overflow-y-auto px-4 py-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
          <AttentionList data={data} />
        </div>
      </div>
    </dialog>
  );
}

/** The always-visible list beside the chat on wide screens. */
export function AttentionPanel() {
  const insights = useInsights();
  const { total } = count(insights.data);
  return (
    <aside aria-label={ui.attentionTitle} className="flex min-h-0 flex-col border-l border-line bg-paper/60">
      <h2 className="flex items-baseline gap-2 px-5 pt-5 pb-3 font-display text-2xl font-bold">
        {ui.attentionTitle}
        {total > 0 && <span className="num text-lg text-muted">{total}</span>}
      </h2>
      <div className="flex-1 overflow-y-auto px-5 pb-5">
        {insights.data ? <AttentionList data={insights.data} /> : <p className="text-muted">{ui.loading}</p>}
      </div>
    </aside>
  );
}
