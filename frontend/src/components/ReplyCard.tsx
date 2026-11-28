import type { Reply, ReplyKind } from "../api/types";
import { ui } from "../strings";
import { RetryButton } from "./RetryButton";

/** One exchange on Home: what was said and how the assistant replied. */
export interface Entry {
  id: number;
  said: string;
  state: "loading" | "done" | "failed";
  reply?: Reply;
  failure?: string;
  resolved?: boolean; // a confirm card already answered with Yes or No
  run: () => Promise<Reply>; // repeats the request for Retry
}

const kindStyle: Record<ReplyKind, string> = {
  answer: "border-line bg-paper",
  confirm: "border-confirm bg-confirm-bg",
  clarify: "border-clarify bg-clarify-bg",
  error: "border-danger bg-danger-bg",
  key_missing: "border-danger bg-danger-bg",
};

interface Props {
  entry: Entry;
  onYes: (entry: Entry) => void;
  onNo: (entry: Entry) => void;
  onRetry: (entry: Entry) => void;
}

export function ReplyCard({ entry, onYes, onNo, onRetry }: Props) {
  const { reply } = entry;
  return (
    <li className="flex flex-col gap-2">
      <p className="self-end rounded-2xl bg-brand px-4 py-2 text-brand-ink">
        <span className="sr-only">{ui.you}: </span>
        {entry.said}
      </p>

      {entry.state === "loading" && <p className="px-1 text-muted">{ui.thinking}</p>}

      {entry.state === "failed" && (
        <div className="rounded-2xl border-2 border-danger bg-danger-bg p-4" role="alert">
          <p className="font-semibold text-danger">{entry.failure}</p>
          <RetryButton onRetry={() => onRetry(entry)} />
        </div>
      )}

      {entry.state === "done" && reply && (
        <div className={`rounded-2xl border-2 p-4 ${kindStyle[reply.kind]}`}>
          {reply.heard && (
            <p className="mb-1 text-muted">
              {ui.heard}: “{reply.heard}”
            </p>
          )}
          <p className="text-lg font-semibold leading-snug">{reply.display}</p>

          {reply.items && reply.items.length > 0 && (
            <ul className="mt-3 divide-y divide-line rounded-xl bg-paper/70">
              {reply.items.map((it, i) => (
                <li key={i} className="flex items-center justify-between gap-3 px-3 py-2">
                  <span className="font-medium">{it.name}</span>
                  <span className={`text-right font-bold tabular-nums ${it.low ? "text-low" : ""}`}>
                    {it.before ? (
                      <>
                        {it.before} → <span className="text-2xl">{it.after}</span>
                      </>
                    ) : (
                      it.after
                    )}
                  </span>
                </li>
              ))}
            </ul>
          )}

          {reply.kind === "key_missing" && <p className="mt-2 text-muted">{ui.keyMissingHint}</p>}

          {reply.kind === "confirm" && !entry.resolved && (
            <div className="mt-4 grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => onYes(entry)}
                className="min-h-14 rounded-xl bg-ok px-4 text-lg font-bold text-white"
              >
                {ui.yes}
              </button>
              <button
                type="button"
                onClick={() => onNo(entry)}
                className="min-h-14 rounded-xl border-2 border-ink bg-paper px-4 text-lg font-bold"
              >
                {ui.no}
              </button>
            </div>
          )}

          {reply.retry && <RetryButton afterSec={reply.retry_after_sec} onRetry={() => onRetry(entry)} />}
        </div>
      )}
    </li>
  );
}
