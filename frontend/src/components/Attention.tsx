import { useEffect, useRef, useState } from "react";
import { useInsights } from "../api/hooks";
import type { Severity, Suggestion } from "../api/types";
import { actionLabel, ui } from "../strings";

const severityOrder: Record<Severity, number> = { high: 0, medium: 1, low: 2 };

const pillStyle: Record<Severity, string> = {
  high: "bg-danger text-white",
  medium: "bg-warn-bg text-warn border-2 border-warn",
  low: "bg-canvas text-ink border-2 border-line",
};

function bySeverity(list: Suggestion[]): Suggestion[] {
  return [...list].sort((a, b) => severityOrder[a.severity] - severityOrder[b.severity]);
}

/**
 * The header bell: its badge shows how many things need attention (red
 * when any is urgent). Tapping it opens the full list with every reason.
 */
export function AttentionButton() {
  const insights = useInsights();
  const [open, setOpen] = useState(false);
  const data = insights.data;
  const all = data ? [...data.expiring, ...data.reorder, ...data.dead] : [];
  const urgent = all.some((s) => s.severity === "high");

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-label={ui.attentionLabel(all.length)}
        className="relative flex size-14 shrink-0 items-center justify-center rounded-xl bg-white/15"
      >
        <BellIcon />
        {all.length > 0 && (
          <span
            className={`absolute -top-1 -right-1 min-w-7 rounded-full px-1.5 text-center text-base font-bold ${
              urgent ? "bg-low text-white" : "bg-paper text-brand"
            }`}
          >
            {all.length}
          </span>
        )}
      </button>
      {open && data && (
        <AttentionSheet
          sections={[
            { title: ui.sectionExpiring, items: bySeverity(data.expiring) },
            { title: ui.sectionOrder, items: bySeverity(data.reorder) },
            { title: ui.sectionDead, items: data.dead },
          ]}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function AttentionSheet({
  sections,
  onClose,
}: {
  sections: { title: string; items: Suggestion[] }[];
  onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);

  // A modal <dialog> traps focus and closes on Escape or the back gesture.
  useEffect(() => {
    ref.current?.showModal();
  }, []);

  const shown = sections.filter((s) => s.items.length > 0);
  return (
    <dialog
      ref={ref}
      onClose={onClose}
      className="m-0 h-dvh max-h-none w-full max-w-none bg-canvas p-0 text-ink backdrop:bg-ink/40 sm:mx-auto sm:max-w-xl"
    >
      <div className="flex h-full flex-col">
        <header className="flex items-center justify-between gap-3 bg-brand px-4 py-2 text-brand-ink">
          <h2 className="text-xl font-bold">{ui.attentionTitle}</h2>
          <button
            type="button"
            onClick={() => ref.current?.close()}
            className="min-h-14 rounded-xl bg-white/15 px-4 font-semibold"
          >
            {ui.close}
          </button>
        </header>
        <div className="flex-1 overflow-y-auto px-4 py-4">
          {shown.length === 0 && <p className="text-muted">{ui.insightsNone}</p>}
          {shown.map((section) => (
            <section key={section.title} className="mb-5">
              <h3 className="mb-2 font-bold">
                {section.title} <span className="font-normal text-muted">({section.items.length})</span>
              </h3>
              <ul className="flex flex-col gap-2">
                {section.items.map((s) => (
                  <li key={`${s.action}-${s.product_id}`} className="rounded-2xl border-2 border-line bg-paper p-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className={`rounded-lg px-2 font-bold ${pillStyle[s.severity]}`}>
                        {actionLabel[s.action]}
                      </span>
                      <span className="text-lg font-semibold">{s.product}</span>
                    </div>
                    <p className="mt-1 leading-snug">{s.reason}</p>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      </div>
    </dialog>
  );
}

function BellIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      className="size-7"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
      <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
    </svg>
  );
}
