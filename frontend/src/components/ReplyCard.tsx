import type { Reply, ReplyItem, ReplyKind, Role } from "../api/types";
import { ui } from "../strings";
import { RetryButton } from "./RetryButton";

/** The answer to a confirm card's Yes or No, shown inside the same card. */
export interface Resolution {
  yes: boolean;
  state: "loading" | "done" | "failed";
  reply?: Reply;
  failure?: string;
}

/** Sends an entry's request; gets the entry id so it can update the entry (e.g. with a transcript). */
export type Runner = (id: number) => Promise<Reply>;

/** One exchange on Home: what was said and how the assistant replied. */
export interface Entry {
  id: number;
  said: string; // typed text, or the transcript of a voice command
  role: Role; // who said it
  voice: boolean; // spoken, so the reply is spoken too
  state: "loading" | "done" | "failed";
  reply?: Reply;
  failure?: string;
  resolution?: Resolution; // set once Yes or No is tapped on a confirm card
  run: Runner; // repeats the request for Retry
}

const kindStyle: Record<ReplyKind, string> = {
  answer: "border-line bg-paper",
  confirm: "border-confirm bg-confirm-bg",
  clarify: "border-clarify bg-clarify-bg",
  error: "border-danger bg-danger-bg",
  key_missing: "border-danger bg-danger-bg",
};

/** Letters and digits only, so "Parle-G bik gaye." equals "parle g bik gaye". */
function normalised(s: string): string {
  return s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "");
}

interface Props {
  entry: Entry;
  onYes: (entry: Entry) => void;
  onNo: (entry: Entry) => void;
  onRetry: (entry: Entry) => void;
  onSpeak: (reply: Reply) => void;
}

export function ReplyCard({ entry, onYes, onNo, onRetry, onSpeak }: Props) {
  const { reply, resolution } = entry;
  const confirmed = resolution?.state === "done" && resolution.yes && resolution.reply?.kind === "answer";
  // "Understood" only helps when it differs from what was typed, e.g. after speech recognition.
  const showHeard = reply?.heard && normalised(reply.heard) !== normalised(entry.said);

  return (
    <li className="flex flex-col gap-2">
      <div className="flex max-w-[85%] flex-col items-end self-end">
        <span className={`px-1 font-semibold ${entry.role === "helper" ? "text-helper" : "text-brand"}`}>
          {entry.role === "helper" ? ui.helper : ui.owner}
          {entry.voice && <span className="font-normal text-muted"> · {ui.spoken}</span>}
        </span>
        <p
          className={`rounded-2xl rounded-br-md px-4 py-2 text-brand-ink ${
            entry.role === "helper" ? "bg-helper" : "bg-brand"
          }`}
        >
          <span className="sr-only">{ui.you}: </span>
          {entry.said}
        </p>
      </div>

      {entry.state === "loading" && <p className="px-1 text-muted">{ui.thinking}</p>}

      {entry.state === "failed" && (
        <div className="rounded-2xl border-2 border-danger bg-danger-bg p-4" role="alert">
          <p className="font-semibold text-danger">{entry.failure}</p>
          <RetryButton onRetry={() => onRetry(entry)} />
        </div>
      )}

      {entry.state === "done" && reply && (
        <div
          className={`rounded-2xl rounded-bl-md border-2 p-4 ${confirmed ? "border-ok bg-paper" : kindStyle[reply.kind]}`}
        >
          {showHeard && (
            <p className="mb-1 text-muted">
              {ui.heard}: “{reply.heard}”
            </p>
          )}
          <div className="flex items-start gap-2">
            <p className="flex-1 text-lg leading-snug font-semibold">{reply.display}</p>
            <button
              type="button"
              onClick={() => onSpeak(reply)}
              aria-label={ui.playReply}
              className="-mt-2 -mr-2 flex size-14 shrink-0 items-center justify-center rounded-xl text-muted"
            >
              <SpeakerIcon />
            </button>
          </div>

          {reply.items && reply.items.length > 0 && (
            <ul className="mt-3 divide-y divide-line rounded-xl bg-paper/70">
              {reply.items.map((it, i) => (
                <ItemRow key={i} item={it} />
              ))}
            </ul>
          )}

          {reply.notes && reply.notes.length > 0 && (
            <ul className="mt-3 flex flex-col gap-1 text-muted">
              {reply.notes.map((n) => (
                <li key={n}>• {n}</li>
              ))}
            </ul>
          )}

          {reply.kind === "key_missing" && <p className="mt-2 text-muted">{ui.keyMissingHint}</p>}

          {reply.kind === "confirm" && (
            <ConfirmFooter
              resolution={resolution}
              onYes={() => onYes(entry)}
              onNo={() => onNo(entry)}
            />
          )}

          {reply.retry && <RetryButton afterSec={reply.retry_after_sec} onRetry={() => onRetry(entry)} />}
        </div>
      )}
    </li>
  );
}

function SpeakerIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      className="size-6"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M11 5 6 9H2v6h4l5 4z" />
      <path d="M15.5 8.5a5 5 0 0 1 0 7" />
      <path d="M19 5a10 10 0 0 1 0 14" />
    </svg>
  );
}

function ItemRow({ item: it }: { item: ReplyItem }) {
  const sub = it.lines ?? [it.amount, it.detail].filter((s): s is string => Boolean(s));
  return (
    <li className="flex items-center justify-between gap-3 px-3 py-2">
      <div className="min-w-0">
        <p className="font-medium">{it.name}</p>
        {sub.map((line) => (
          <p key={line} className="text-muted tabular-nums">
            {line}
          </p>
        ))}
      </div>
      <p className={`shrink-0 text-right font-bold tabular-nums ${it.low ? "text-low" : ""}`}>
        {it.before ? (
          <>
            {it.before} → <span className="text-2xl">{it.after}</span>
          </>
        ) : (
          it.after
        )}
      </p>
    </li>
  );
}

interface FooterProps {
  resolution?: Resolution;
  onYes: () => void;
  onNo: () => void;
}

/** Yes/No, then the result in the same place, so the chat doesn't grow two cards. */
function ConfirmFooter({ resolution: r, onYes, onNo }: FooterProps) {
  if (!r) {
    return (
      <div className="mt-4 grid grid-cols-2 gap-3">
        <button type="button" onClick={onYes} className="min-h-14 rounded-xl bg-ok px-4 text-lg font-bold text-white">
          {ui.yes}
        </button>
        <button
          type="button"
          onClick={onNo}
          className="min-h-14 rounded-xl border-2 border-ink bg-paper px-4 text-lg font-bold"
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
  if (!r.yes) return <p className="mt-4 border-t-2 border-line pt-3 text-muted">{reply.display}</p>;
  const ok = reply.kind === "answer";
  return (
    <p
      className={`mt-4 flex items-start gap-2 border-t-2 pt-3 text-lg font-bold ${
        ok ? "border-ok text-ok" : "border-clarify text-clarify"
      }`}
    >
      {ok && <span aria-hidden="true">✓</span>}
      {reply.display}
    </p>
  );
}
