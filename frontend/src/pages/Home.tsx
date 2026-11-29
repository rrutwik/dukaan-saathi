import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, api } from "../api/client";
import { useSession, useStockChanged } from "../api/hooks";
import type { Reply } from "../api/types";
import { MicButton, type MicProblem } from "../components/MicButton";
import { ReplyCard, type Entry, type Runner } from "../components/ReplyCard";
import { getRole, useRole } from "../role";
import { ui } from "../strings";
import { speakReply } from "../voice/player";
import { maxClipMs, micSupport } from "../voice/recorder";

// maxEntries: Home shows the last 5 exchanges.
const maxEntries = 5;
// msPerSecond converts the recording timer.
const msPerSecond = 1000;

function failureText(err: unknown): string {
  return err instanceof ApiError && err.status === 0 ? ui.networkError : ui.serverError;
}

function clock(ms: number): string {
  const s = Math.floor(ms / msPerSecond);
  return `0:${String(s).padStart(2, "0")}`;
}

const problemText: Record<MicProblem, string> = {
  blocked: ui.micBlocked,
  missing: ui.micMissing,
  short: ui.micShort,
};

export function Home() {
  const [entries, setEntries] = useState<Entry[]>([]);
  const [text, setText] = useState("");
  const [recordingMs, setRecordingMs] = useState<number | null>(null);
  const [hint, setHint] = useState<string | null>(null);
  const nextId = useRef(1);
  const listEnd = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const stockChanged = useStockChanged();
  const role = useRole();
  const session = useSession();

  // Why there is no mic, if there isn't one. The text box always works.
  const support = micSupport();
  const noMic =
    support === "insecure"
      ? ui.micInsecure
      : support === "unsupported"
        ? ui.micUnsupported
        : session.data && !session.data.voice_ready
          ? ui.voiceKeyMissing
          : null;

  useEffect(() => {
    listEnd.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [entries]);

  const patch = (id: number, change: Partial<Entry>) =>
    setEntries((prev) => prev.map((e) => (e.id === id ? { ...e, ...change } : e)));

  /** Runs a request as a new entry, or in place of an existing one on Retry. */
  const start = (said: string, run: Runner, voice: boolean, replaceId?: number) => {
    const id = replaceId ?? nextId.current++;
    // Each message keeps the role it was sent in, so the shared chat shows who said what.
    const entry: Entry = { id, said, role: getRole(), voice, state: "loading", run };
    setEntries((prev) =>
      (replaceId ? prev.map((e) => (e.id === id ? entry : e)) : [...prev, entry]).slice(-maxEntries),
    );
    setHint(null);
    run(id)
      .then((reply) => {
        patch(id, { state: "done", reply });
        if (reply.kind === "answer") stockChanged();
        // Spoken commands get spoken replies; typed ones stay quiet (tap the speaker to hear).
        if (voice) void speakReply(reply);
      })
      .catch((err: unknown) => patch(id, { state: "failed", failure: failureText(err) }));
  };

  const send = (command: string) => {
    const trimmed = command.trim();
    if (!trimmed) return;
    start(trimmed, () => api.command(trimmed), false);
  };

  const sendVoice = (clip: Blob) => {
    start(
      ui.voiceSending,
      async (id) => {
        const v = await api.voice(clip);
        patch(id, { said: v.transcript || ui.voiceNothing });
        return v.reply;
      },
      true,
    );
  };

  const onMicProblem = (p: MicProblem) => {
    setHint(problemText[p]);
    if (p !== "short") input.current?.focus();
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    send(text);
    setText("");
  };

  /** Yes or No on a confirm card; the result replaces the buttons in the same card. */
  const answer = (entry: Entry, yes: boolean) => {
    const pendingId = entry.reply?.pending_id;
    if (!pendingId) return;
    patch(entry.id, { resolution: { yes, state: "loading" } });
    (yes ? api.confirm(pendingId) : api.cancel(pendingId))
      .then((reply) => {
        patch(entry.id, { resolution: { yes, state: "done", reply } });
        if (yes) stockChanged();
        if (entry.voice) void speakReply(reply);
      })
      .catch((err: unknown) =>
        patch(entry.id, { resolution: { yes, state: "failed", failure: failureText(err) } }),
      );
  };

  const showMic = !noMic && text.trim() === "";
  const notice = hint ?? noMic;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex-1 overflow-y-auto px-4 py-4">
        {entries.length === 0 && (
          <section className="rounded-2xl border-2 border-line bg-paper p-4">
            <h2 className="mb-3 font-semibold">{noMic ? ui.tryTypingTitle : ui.tryTheseTitle}</h2>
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
              onRetry={(en) => start(en.said, en.run, en.voice, en.id)}
              onSpeak={(r: Reply) => void speakReply(r)}
            />
          ))}
        </ul>
        <div ref={listEnd} />
      </div>

      <div className="border-t-2 border-line bg-paper">
        {notice && (
          <p className="px-4 pt-2 text-muted" role="status">
            {notice}
          </p>
        )}
        <form onSubmit={onSubmit} className="flex items-center gap-2 p-3">
          {recordingMs !== null ? (
            <p className="flex min-h-14 flex-1 items-center gap-2 rounded-xl bg-danger-bg px-4 text-lg font-semibold text-danger">
              <span aria-hidden="true" className="size-3 animate-pulse rounded-full bg-low" />
              {ui.listening} {clock(recordingMs)} / {clock(maxClipMs)}
              <span className="font-normal">· {ui.releaseToSend}</span>
            </p>
          ) : (
            <>
              <label htmlFor="command" className="sr-only">
                {ui.inputLabel}
              </label>
              <input
                id="command"
                ref={input}
                value={text}
                onChange={(e) => setText(e.target.value)}
                placeholder={role === "helper" ? ui.inputPlaceholderHelper : ui.inputPlaceholderOwner}
                autoComplete="off"
                enterKeyHint="send"
                className="min-h-14 min-w-0 flex-1 rounded-xl border-2 border-ink bg-paper px-4 text-lg placeholder:text-muted"
              />
            </>
          )}
          {showMic ? (
            <MicButton onClip={sendVoice} onProblem={onMicProblem} onRecording={setRecordingMs} />
          ) : (
            <button type="submit" className="min-h-14 rounded-xl bg-brand px-5 text-lg font-bold text-brand-ink">
              {ui.send}
            </button>
          )}
        </form>
      </div>
    </div>
  );
}
