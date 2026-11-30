import { useEffect, useState } from "react";
import type { NumberCheck, Reply, ReplyItem, Role } from "../api/types";
import { ui } from "../strings";
import { AlertIcon, CheckIcon, SpeakerIcon, UndoIcon, WaveIcon } from "./Icons";
import { RetryButton } from "./RetryButton";

// msPerSecond and msPerMinute convert the undo window; undoTickMs refreshes "N min left".
const msPerSecond = 1000;
const msPerMinute = 60_000;
const undoTickMs = 15_000;

type Step = "loading" | "done" | "failed";

/** The result of Undo on a saved change, shown in the same card. */
export interface UndoState {
  state: Step;
  reply?: Reply;
  failure?: string;
}

/** The answer to a confirm card's Yes or No, shown inside the same card. */
export interface Resolution {
  yes: boolean;
  state: Step;
  reply?: Reply;
  failure?: string;
  undoUntil?: number; // epoch ms; Undo is offered until then
  undo?: UndoState;
}

/** Sends an entry's request; gets the entry id so it can update the entry (e.g. with a transcript). */
export type Runner = (id: number) => Promise<Reply>;

/** One exchange on Home: what was said and how the assistant replied. */
export interface Entry {
  id: number;
  at: number; // epoch ms when it was sent
  said: string; // typed text, or the transcript of a voice command
  role: Role; // who said it
  voice: boolean; // spoken, so the reply is spoken too
  state: Step;
  reply?: Reply;
  failure?: string;
  resolution?: Resolution; // set once Yes or No is tapped on a confirm card
  run: Runner; // repeats the request for Retry
}

/** Letters and digits only, so "Parle-G bik gaye." equals "parle g bik gaye". */
function normalised(s: string): string {
  return s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "");
}

/** A plain answer about one product leads with its number: "Sugar, 25 kg". */
function headlineItem(reply: Reply): ReplyItem | undefined {
  const items = reply.items ?? [];
  const only = items[0];
  return reply.kind === "answer" && items.length === 1 && only.after && !only.before ? only : undefined;
}

interface Props {
  entry: Entry;
  onYes: (entry: Entry) => void;
  onNo: (entry: Entry) => void;
  onUndo: (entry: Entry) => void;
  onRetry: (entry: Entry) => void;
  onSpeak: (reply: Reply) => void;
}

export function ReplyCard({ entry, onYes, onNo, onUndo, onRetry, onSpeak }: Props) {
  const { reply, resolution: r } = entry;
  // "Understood" only helps when it differs from what was typed, e.g. after speech recognition.
  const showHeard = reply?.heard && !reply.unsure && normalised(reply.heard) !== normalised(entry.said);
  const helper = entry.role === "helper";
  const headline = reply ? headlineItem(reply) : undefined;
  const listItems = headline ? [] : (reply?.items ?? []);

  return (
    <li className="flex animate-rise flex-col gap-2">
      <div className="flex max-w-[85%] flex-col items-end self-end sm:max-w-[75%]">
        <span className={`px-1 text-sm font-semibold ${helper ? "text-helper" : "text-brand"}`}>
          {helper ? ui.helper : ui.owner}
          {entry.voice && <span className="font-normal text-muted"> · {ui.spoken}</span>}
        </span>
        <p
          className={`flex items-center gap-2 rounded-2xl rounded-br-md px-4 py-2 ${helper ? "bg-helper-soft" : "bg-brand-soft"}`}
        >
          <span className="sr-only">{ui.you}: </span>
          {entry.voice && entry.state === "loading" && <WaveIcon className="size-5 shrink-0 text-muted" />}
          {entry.said}
        </p>
      </div>

      {entry.state === "loading" && (
        <p className="surface flex w-fit items-center gap-2 rounded-tl-md px-4 py-3 text-muted" role="status">
          <span aria-hidden="true" className="flex gap-1">
            <span className="size-2 animate-bounce rounded-full bg-field [animation-delay:-0.3s]" />
            <span className="size-2 animate-bounce rounded-full bg-field [animation-delay:-0.15s]" />
            <span className="size-2 animate-bounce rounded-full bg-field" />
          </span>
          {entry.voice ? ui.understanding : ui.thinking}
        </p>
      )}

      {entry.state === "failed" && (
        <div className="surface max-w-2xl rounded-tl-md p-4" role="alert">
          <p className="flex items-start gap-2 font-semibold text-danger">
            <AlertIcon className="mt-0.5 size-5 shrink-0" />
            {entry.failure}
          </p>
          <RetryButton onRetry={() => onRetry(entry)} />
        </div>
      )}

      {entry.state === "done" && reply && (
        <article className="surface flex max-w-2xl flex-col gap-3 overflow-hidden rounded-tl-md p-4">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0 flex-1">
              <KindLabel reply={reply} resolved={Boolean(r)} />
              {headline && (
                <>
                  <p className="font-semibold">{headline.name}</p>
                  <p className={`num text-4xl font-extrabold ${headline.low ? "text-low" : ""}`}>{headline.after}</p>
                </>
              )}
              {!headline && <p>{reply.display}</p>}
            </div>
            <button
              type="button"
              onClick={() => onSpeak(reply)}
              aria-label={ui.playReply}
              className="-mt-1 -mr-1 flex size-12 shrink-0 items-center justify-center rounded-xl bg-tint hover:bg-line"
            >
              <SpeakerIcon />
            </button>
          </div>

          {headline && (
            <div>
              <p>{reply.display}</p>
              {[headline.amount, headline.detail, ...(headline.lines ?? [])]
                .filter((s): s is string => Boolean(s))
                .map((line) => (
                  <p key={line} className="text-muted tabular-nums">
                    {line}
                  </p>
                ))}
            </div>
          )}

          {showHeard && (
            <p className="text-muted">
              {ui.heard}: “{reply.heard}”
            </p>
          )}

          {reply.checks && reply.checks.length > 0 && !r && <Checks checks={reply.checks} />}

          {listItems.length > 0 && (
            <ul className="divide-y divide-line border-t border-line">
              {listItems.map((it, i) => (
                <ItemRow key={i} item={it} />
              ))}
            </ul>
          )}

          {reply.notes && reply.notes.length > 0 && (
            <ul className="flex flex-col gap-1 text-muted">
              {reply.notes.map((n) => (
                <li key={n} className="flex gap-2">
                  <span aria-hidden="true">•</span>
                  {n}
                </li>
              ))}
            </ul>
          )}

          {reply.kind === "key_missing" && <p className="text-muted">{ui.keyMissingHint}</p>}

          {reply.kind === "confirm" && (
            <ConfirmFooter
              unsure={reply.unsure ?? false}
              resolution={r}
              onYes={() => onYes(entry)}
              onNo={() => onNo(entry)}
              onUndo={() => onUndo(entry)}
            />
          )}

          {reply.retry && <RetryButton afterSec={reply.retry_after_sec} onRetry={() => onRetry(entry)} />}
        </article>
      )}
    </li>
  );
}

/** What kind of reply this is, as a small label: shown on cards that need a decision or went wrong. */
function KindLabel({ reply, resolved }: { reply: Reply; resolved: boolean }) {
  if (reply.kind === "confirm" && !resolved) {
    const tone = reply.unsure ? "text-clarify" : "text-confirm";
    return (
      <p className={`mb-1 flex items-center gap-1.5 text-sm font-semibold ${tone}`}>
        <AlertIcon className="size-4.5" />
        {reply.unsure ? ui.unsureTitle : ui.confirmTitle}
      </p>
    );
  }
  if (reply.kind === "error" || reply.kind === "key_missing") {
    return <AlertIcon className="mb-1 size-5 text-danger" />;
  }
  return null;
}

/** Look-alike numbers, large: "15, not 50". */
function Checks({ checks }: { checks: NumberCheck[] }) {
  return (
    <div className="rounded-xl bg-warn-bg px-3.5 py-2.5" role="note">
      <p className="text-sm font-semibold text-warn">{ui.checkTitle}</p>
      <ul className="flex flex-wrap gap-x-6 gap-y-1">
        {checks.map((c) => (
          <li key={`${c.product}-${c.said}`} className="flex items-baseline gap-2">
            <span className="num text-5xl font-extrabold">{c.said}</span>
            <span className="font-semibold text-warn">{ui.checkNot(c.not)}</span>
            {checks.length > 1 && <span className="text-muted">{c.product}</span>}
          </li>
        ))}
      </ul>
    </div>
  );
}

function ItemRow({ item: it }: { item: ReplyItem }) {
  const sub = it.lines ?? [it.amount, it.detail].filter((s): s is string => Boolean(s));
  return (
    <li className="flex items-center justify-between gap-3 py-2.5">
      <div className="min-w-0">
        <p className="font-semibold">{it.name}</p>
        {sub.map((line) => (
          <p key={line} className="text-muted tabular-nums">
            {line}
          </p>
        ))}
      </div>
      <p className={`num flex shrink-0 items-baseline gap-1.5 text-right ${it.low ? "text-low" : ""}`}>
        {it.before ? (
          <>
            <span className="text-xl font-bold text-muted">{it.before}</span>
            <span aria-hidden="true" className="text-muted">
              →
            </span>
            <span className="sr-only"> to </span>
            <span className="text-3xl font-extrabold">{it.after}</span>
          </>
        ) : (
          <span className="text-2xl font-bold">{it.after}</span>
        )}
      </p>
    </li>
  );
}

interface FooterProps {
  unsure: boolean;
  resolution?: Resolution;
  onYes: () => void;
  onNo: () => void;
  onUndo: () => void;
}

/** Yes/No, then the result and Undo in the same place, so the chat doesn't grow extra cards. */
function ConfirmFooter({ unsure, resolution: r, onYes, onNo, onUndo }: FooterProps) {
  // The buttons stay while saving (disabled, the tapped one says so), so nothing jumps.
  if (!r || r.state === "loading") {
    const busy = r?.state === "loading";
    return (
      <div className="grid grid-cols-[2fr_1fr] gap-2.5 pt-1">
        <button
          type="button"
          onClick={onYes}
          disabled={busy}
          className={`btn-primary text-lg ${unsure ? "bg-clarify" : "bg-ok"}`}
        >
          {busy && r?.yes ? ui.saving : ui.yes}
        </button>
        <button type="button" onClick={onNo} disabled={busy} className="btn-tonal text-lg">
          {busy && !r?.yes ? ui.saving : ui.no}
        </button>
      </div>
    );
  }
  if (r.state === "failed") {
    return (
      <div role="alert">
        <p className="font-semibold text-danger">{r.failure}</p>
        <RetryButton onRetry={r.yes ? onYes : onNo} />
      </div>
    );
  }
  const reply = r.reply;
  if (!reply) return null;
  if (!r.yes) return <p className="border-t border-line pt-3 text-muted">{reply.display}</p>;
  if (reply.kind !== "answer") {
    return <p className="border-t border-line pt-3 font-semibold text-clarify">{reply.display}</p>;
  }

  const u = r.undo;
  const undone = u?.state === "done" && u.reply?.kind === "answer";
  return (
    <div className={`-mx-4 -mb-4 flex flex-col gap-2.5 px-4 pt-3 pb-3.5 ${undone ? "bg-tint" : "bg-ok-bg"}`}>
      <p className={`flex items-start gap-2 font-semibold ${undone ? "text-muted line-through" : "text-ok"}`}>
        <CheckIcon className="mt-1 size-5 shrink-0" />
        {reply.display}
      </p>
      {u?.state === "loading" && <p className="text-muted">{ui.undoing}</p>}
      {u?.state === "failed" && (
        <p className="font-semibold text-danger" role="alert">
          {u.failure}
        </p>
      )}
      {u?.state === "done" && u.reply && (
        <p className={`flex items-start gap-2 font-semibold ${undone ? "text-ink" : "text-clarify"}`}>
          {undone && <UndoIcon className="mt-1 size-5 shrink-0" />}
          {u.reply.display}
        </p>
      )}
      {r.undoUntil && (!u || u.state === "failed") && <UndoButton until={r.undoUntil} onUndo={onUndo} />}
    </div>
  );
}

/** Undo with the time left; disappears when the window closes. */
function UndoButton({ until, onUndo }: { until: number; onUndo: () => void }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), undoTickMs);
    return () => window.clearInterval(t);
  }, []);
  const leftMs = until - now;
  if (leftMs <= 0) return null;
  return (
    <button
      type="button"
      onClick={onUndo}
      className="flex min-h-12 w-fit items-center gap-2 rounded-xl bg-paper px-4 font-semibold shadow-card"
    >
      <UndoIcon className="size-5" />
      {ui.undo}
      <span className="font-normal text-muted">· {ui.undoLeft(Math.ceil(leftMs / msPerMinute))}</span>
    </button>
  );
}

/** When Undo closes for a change saved now, given the reply's undo_sec. */
export function undoDeadline(reply: Reply): number | undefined {
  return reply.undo_sec ? Date.now() + reply.undo_sec * msPerSecond : undefined;
}
