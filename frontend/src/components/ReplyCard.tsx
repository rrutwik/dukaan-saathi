import { useEffect, useState } from "react";
import type { NumberCheck, Reply, ReplyItem, ReplyKind, Role } from "../api/types";
import { ui } from "../strings";
import { CheckIcon, SpeakerIcon, UndoIcon } from "./Icons";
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

/** The coloured left edge says what kind of reply it is. */
const edge: Record<ReplyKind, string> = {
  answer: "border-l-line-strong",
  confirm: "border-l-confirm",
  clarify: "border-l-clarify",
  error: "border-l-danger",
  key_missing: "border-l-danger",
};

/** Letters and digits only, so "Parle-G bik gaye." equals "parle g bik gaye". */
function normalised(s: string): string {
  return s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "");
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
  const saved = r?.state === "done" && r.yes && r.reply?.kind === "answer";
  const undone = r?.undo?.state === "done" && r.undo.reply?.kind === "answer";
  // "Understood" only helps when it differs from what was typed, e.g. after speech recognition.
  const showHeard = reply?.heard && !reply.unsure && normalised(reply.heard) !== normalised(entry.said);
  const helper = entry.role === "helper";

  let edgeColor = reply ? edge[reply.kind] : edge.answer;
  if (saved) edgeColor = undone ? "border-l-line-strong" : "border-l-ok";

  return (
    <li className="flex flex-col gap-3">
      <div className="flex max-w-[85%] flex-col items-end self-end sm:max-w-[75%]">
        <span className={`px-1 text-[0.85rem] font-semibold ${helper ? "text-helper" : "text-brand"}`}>
          {helper ? ui.helper : ui.owner}
          {entry.voice && <span className="font-normal text-muted"> {ui.spoken}</span>}
        </span>
        <p
          className={`rounded-2xl rounded-br-md px-4 py-2.5 text-lg text-brand-ink ${helper ? "bg-helper" : "bg-brand"}`}
        >
          <span className="sr-only">{ui.you}: </span>
          {entry.said}
        </p>
      </div>

      {entry.state === "loading" && (
        <p className="flex items-center gap-2 px-1 text-muted" role="status">
          <span aria-hidden="true" className="flex gap-1">
            <span className="size-2 animate-bounce rounded-full bg-line-strong [animation-delay:-0.3s]" />
            <span className="size-2 animate-bounce rounded-full bg-line-strong [animation-delay:-0.15s]" />
            <span className="size-2 animate-bounce rounded-full bg-line-strong" />
          </span>
          {ui.thinking}
        </p>
      )}

      {entry.state === "failed" && (
        <div className="max-w-2xl rounded-2xl border border-l-4 border-line border-l-danger bg-paper p-4" role="alert">
          <p className="font-semibold text-danger">{entry.failure}</p>
          <RetryButton onRetry={() => onRetry(entry)} />
        </div>
      )}

      {entry.state === "done" && reply && (
        <div className={`max-w-2xl rounded-2xl rounded-tl-md border border-l-4 border-line bg-paper p-4 ${edgeColor}`}>
          <div className="flex items-start gap-2">
            <div className="min-w-0 flex-1">
              {reply.kind === "confirm" && !r && (
                <p className={`mb-1 font-semibold ${reply.unsure ? "text-clarify" : "text-confirm"}`}>
                  {reply.unsure ? ui.unsureTitle : ui.confirmTitle}
                </p>
              )}
              {showHeard && (
                <p className="mb-1 text-muted">
                  {ui.heard}: “{reply.heard}”
                </p>
              )}
              <p className="text-lg leading-snug font-semibold">{reply.display}</p>
            </div>
            <button
              type="button"
              onClick={() => onSpeak(reply)}
              aria-label={ui.playReply}
              className="-mt-1.5 -mr-1.5 flex size-12 shrink-0 items-center justify-center rounded-xl text-muted hover:bg-canvas hover:text-ink"
            >
              <SpeakerIcon />
            </button>
          </div>

          {reply.checks && reply.checks.length > 0 && !r && <Checks checks={reply.checks} />}

          {reply.items && reply.items.length > 0 && (
            <ul className="mt-3 divide-y divide-line overflow-hidden rounded-xl border border-line">
              {reply.items.map((it, i) => (
                <ItemRow key={i} item={it} />
              ))}
            </ul>
          )}

          {reply.notes && reply.notes.length > 0 && (
            <ul className="mt-3 flex flex-col gap-1 text-muted">
              {reply.notes.map((n) => (
                <li key={n} className="flex gap-2">
                  <span aria-hidden="true">•</span>
                  {n}
                </li>
              ))}
            </ul>
          )}

          {reply.kind === "key_missing" && <p className="mt-2 text-muted">{ui.keyMissingHint}</p>}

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
        </div>
      )}
    </li>
  );
}

/** Look-alike numbers, large: "15, not 50". */
function Checks({ checks }: { checks: NumberCheck[] }) {
  return (
    <div className="mt-3 rounded-xl bg-warn-bg p-3" role="note">
      <p className="font-semibold text-warn">{ui.checkTitle}</p>
      <ul className="mt-1 flex flex-wrap gap-x-6 gap-y-2">
        {checks.map((c) => (
          <li key={`${c.product}-${c.said}`} className="flex items-baseline gap-2">
            <span className="num text-5xl font-extrabold text-ink">{c.said}</span>
            <span className="text-lg font-semibold text-warn">{ui.checkNot(c.not)}</span>
            <span className="text-muted">{c.product}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function ItemRow({ item: it }: { item: ReplyItem }) {
  const sub = it.lines ?? [it.amount, it.detail].filter((s): s is string => Boolean(s));
  return (
    <li className="flex items-center justify-between gap-3 bg-paper px-3 py-2.5">
      <div className="min-w-0">
        <p className="font-semibold">{it.name}</p>
        {sub.map((line) => (
          <p key={line} className="text-muted tabular-nums">
            {line}
          </p>
        ))}
      </div>
      <p className={`num shrink-0 text-right ${it.low ? "text-low" : ""}`}>
        {it.before ? (
          <>
            <span className="text-lg text-muted">{it.before}</span>
            <span aria-hidden="true" className="mx-1.5 text-muted">
              →
            </span>
            <span className="sr-only"> to </span>
            <span className="text-2xl font-bold">{it.after}</span>
          </>
        ) : (
          <span className="text-xl font-bold">{it.after}</span>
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
  if (!r) {
    return (
      <div className="mt-4 grid grid-cols-[2fr_1fr] gap-3">
        <button
          type="button"
          onClick={onYes}
          className={`min-h-14 rounded-xl px-4 text-lg font-bold text-white ${unsure ? "bg-clarify" : "bg-ok"}`}
        >
          {ui.yes}
        </button>
        <button
          type="button"
          onClick={onNo}
          className="min-h-14 rounded-xl border-2 border-line-strong bg-paper px-4 text-lg font-bold hover:bg-canvas"
        >
          {ui.no}
        </button>
      </div>
    );
  }
  if (r.state === "loading") return <p className="mt-4 text-muted">{ui.saving}</p>;
  if (r.state === "failed") {
    return (
      <div className="mt-4" role="alert">
        <p className="font-semibold text-danger">{r.failure}</p>
        <RetryButton onRetry={r.yes ? onYes : onNo} />
      </div>
    );
  }
  const reply = r.reply;
  if (!reply) return null;
  if (!r.yes) return <p className="mt-4 border-t border-line pt-3 text-muted">{reply.display}</p>;
  if (reply.kind !== "answer") {
    return <p className="mt-4 border-t border-line pt-3 text-lg font-semibold text-clarify">{reply.display}</p>;
  }

  const u = r.undo;
  return (
    <div className="mt-4 border-t border-line pt-3">
      <p
        className={`flex items-start gap-2 text-lg font-bold ${u?.state === "done" ? "text-muted line-through" : "text-ok"}`}
      >
        <CheckIcon className="mt-1 size-5 shrink-0" />
        {reply.display}
      </p>
      {u?.state === "loading" && <p className="mt-2 text-muted">{ui.undoing}</p>}
      {u?.state === "failed" && (
        <p className="mt-2 font-semibold text-danger" role="alert">
          {u.failure}
        </p>
      )}
      {u?.state === "done" && u.reply && (
        <p
          className={`mt-2 flex items-start gap-2 text-lg font-semibold ${u.reply.kind === "answer" ? "text-ink" : "text-clarify"}`}
        >
          {u.reply.kind === "answer" && <UndoIcon className="mt-1 size-5 shrink-0" />}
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
      className="mt-3 flex min-h-12 items-center gap-2 rounded-xl border-2 border-line-strong px-4 font-semibold hover:bg-canvas"
    >
      <UndoIcon className="size-5" />
      {ui.undoLeft(Math.ceil(leftMs / msPerMinute))}
    </button>
  );
}

/** When Undo closes for a change saved now, given the reply's undo_sec. */
export function undoDeadline(reply: Reply): number | undefined {
  return reply.undo_sec ? Date.now() + reply.undo_sec * msPerSecond : undefined;
}
