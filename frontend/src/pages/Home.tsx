import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, api } from "../api/client";
import { useStockChanged } from "../api/hooks";
import type { Reply } from "../api/types";
import { ReplyCard, type Entry } from "../components/ReplyCard";
import { ui } from "../strings";

// maxEntries: Home shows the last 5 exchanges.
const maxEntries = 5;

function failureText(err: unknown): string {
  return err instanceof ApiError && err.status === 0 ? ui.networkError : ui.serverError;
}

export function Home() {
  const [entries, setEntries] = useState<Entry[]>([]);
  const [text, setText] = useState("");
  const nextId = useRef(1);
  const listEnd = useRef<HTMLDivElement>(null);
  const stockChanged = useStockChanged();

  useEffect(() => {
    listEnd.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [entries]);

  const patch = (id: number, change: Partial<Entry>) =>
    setEntries((prev) => prev.map((e) => (e.id === id ? { ...e, ...change } : e)));

  /** Runs a request as a new entry, or in place of an existing one on Retry. */
  const start = (said: string, run: () => Promise<Reply>, replaceId?: number) => {
    const id = replaceId ?? nextId.current++;
    const entry: Entry = { id, said, state: "loading", run };
    setEntries((prev) =>
      (replaceId ? prev.map((e) => (e.id === id ? entry : e)) : [...prev, entry]).slice(-maxEntries),
    );
    run()
      .then((reply) => {
        patch(id, { state: "done", reply });
        if (reply.kind === "answer") stockChanged();
      })
      .catch((err: unknown) => patch(id, { state: "failed", failure: failureText(err) }));
  };

  const send = (command: string) => {
    const trimmed = command.trim();
    if (!trimmed) return;
    start(trimmed, () => api.command(trimmed));
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    send(text);
    setText("");
  };

  const answer = (entry: Entry, yes: boolean) => {
    const pendingId = entry.reply?.pending_id;
    if (!pendingId) return;
    patch(entry.id, { resolved: true });
    start(yes ? ui.yes : ui.no, () => (yes ? api.confirm(pendingId) : api.cancel(pendingId)));
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex-1 overflow-y-auto px-4 py-4">
        {entries.length === 0 && (
          <section className="rounded-2xl border-2 border-line bg-paper p-4">
            <h2 className="mb-3 font-semibold">{ui.tryTheseTitle}</h2>
            <ul className="flex flex-col gap-2">
              {ui.examples.map((ex) => (
                <li key={ex}>
                  <button
                    type="button"
                    onClick={() => send(ex)}
                    className="min-h-14 w-full rounded-xl border-2 border-brand px-4 text-left font-medium text-brand"
                  >
                    “{ex}”
                  </button>
                </li>
              ))}
            </ul>
          </section>
        )}
        <ul className="flex flex-col gap-5" aria-live="polite">
          {entries.map((e) => (
            <ReplyCard
              key={e.id}
              entry={e}
              onYes={(en) => answer(en, true)}
              onNo={(en) => answer(en, false)}
              onRetry={(en) => start(en.said, en.run, en.id)}
            />
          ))}
        </ul>
        <div ref={listEnd} />
      </div>

      <form onSubmit={onSubmit} className="flex gap-2 border-t-2 border-line bg-paper p-3">
        <label htmlFor="command" className="sr-only">
          {ui.inputLabel}
        </label>
        <input
          id="command"
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder={ui.inputPlaceholder}
          autoComplete="off"
          enterKeyHint="send"
          className="min-h-14 min-w-0 flex-1 rounded-xl border-2 border-ink bg-paper px-4 text-lg placeholder:text-muted"
        />
        <button type="submit" className="min-h-14 rounded-xl bg-brand px-5 text-lg font-bold text-brand-ink">
          {ui.send}
        </button>
      </form>
    </div>
  );
}
