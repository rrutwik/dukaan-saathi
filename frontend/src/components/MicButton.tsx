import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { ui } from "../strings";
import { stopSpeaking, unlockAudio } from "../voice/player";
import { MicIcon } from "./Icons";
import { maxClipMs, MicError, minClipMs, startRecording, type Recording } from "../voice/recorder";

// tickMs refreshes the recording timer.
const tickMs = 200;

export type MicProblem = "blocked" | "missing" | "short";

interface Props {
  onClip: (clip: Blob) => void;
  onProblem: (p: MicProblem) => void;
  /** Elapsed ms while recording, null when not. Lets the composer show "Listening…". */
  onRecording: (elapsedMs: number | null) => void;
}

/**
 * Hold to talk, like a WhatsApp voice note: press and hold, speak, release
 * to send. Recording stops by itself at maxClipMs. Space or Enter held
 * down works the same way from a keyboard.
 */
export function MicButton({ onClip, onProblem, onRecording }: Props) {
  const [recording, setRecording] = useState(false);
  const held = useRef(false);
  const rec = useRef<Recording | null>(null);
  const startedAt = useRef(0);
  const timer = useRef<number | undefined>(undefined);
  const limit = useRef<number | undefined>(undefined);

  const clearTimers = () => {
    window.clearInterval(timer.current);
    window.clearTimeout(limit.current);
  };
  useEffect(() => () => {
    clearTimers();
    rec.current?.cancel();
  }, []);

  const finish = async () => {
    const r = rec.current;
    if (!r) return;
    rec.current = null;
    clearTimers();
    setRecording(false);
    onRecording(null);
    if (Date.now() - startedAt.current < minClipMs) {
      r.cancel();
      onProblem("short");
      return;
    }
    onClip(await r.stop());
  };

  const press = async () => {
    if (held.current) return;
    held.current = true;
    unlockAudio();
    stopSpeaking(); // never record the assistant's own voice
    let r: Recording;
    try {
      r = await startRecording();
    } catch (err) {
      held.current = false;
      onProblem(err instanceof MicError ? err.reason : "blocked");
      return;
    }
    if (!held.current) {
      // Released before the mic opened (often the first-time permission prompt).
      r.cancel();
      onProblem("short");
      return;
    }
    rec.current = r;
    startedAt.current = Date.now();
    setRecording(true);
    onRecording(0);
    timer.current = window.setInterval(() => onRecording(Date.now() - startedAt.current), tickMs);
    limit.current = window.setTimeout(() => {
      held.current = false;
      void finish();
    }, maxClipMs);
  };

  const release = () => {
    if (!held.current) return;
    held.current = false;
    void finish();
  };

  const onPointerDown = (e: PointerEvent<HTMLButtonElement>) => {
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId); // keep recording if the finger slides a little
    void press();
  };
  const onKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
    if ((e.key === " " || e.key === "Enter") && !e.repeat) {
      e.preventDefault();
      void press();
    }
  };
  const onKeyUp = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key === " " || e.key === "Enter") release();
  };

  return (
    <button
      type="button"
      aria-label={ui.micLabel}
      aria-pressed={recording}
      onPointerDown={onPointerDown}
      onPointerUp={release}
      onPointerCancel={release}
      onKeyDown={onKeyDown}
      onKeyUp={onKeyUp}
      onContextMenu={(e) => e.preventDefault()}
      className={`flex size-16 shrink-0 touch-none items-center justify-center rounded-full select-none transition-transform ${
        recording
          ? "scale-110 bg-danger text-white ring-8 ring-danger/20"
          : "bg-mic text-ink shadow-[0_3px_0_var(--color-mic-deep)] hover:brightness-105 active:translate-y-0.5 active:shadow-none"
      }`}
    >
      <MicIcon className="size-8" />
    </button>
  );
}
