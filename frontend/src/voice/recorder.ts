// Hold-to-talk recording with MediaRecorder. The mic is opened per
// recording and closed right after, so the browser's "recording" indicator
// is only on while the button is held.

/** maxClipMs: a command is a sentence or two; recording stops here. */
export const maxClipMs = 15_000;
/** minClipMs: shorter presses are taps, not speech. */
export const minClipMs = 600;

export type MicSupport = "ok" | "insecure" | "unsupported";

/** Whether this page can record at all. Browsers only allow the mic on https or localhost. */
export function micSupport(): MicSupport {
  if (!window.isSecureContext) return "insecure";
  if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") return "unsupported";
  return "ok";
}

/** Chrome and Firefox record WebM/Opus, Safari MP4/AAC; the server accepts all of these. */
const preferredTypes = ["audio/webm;codecs=opus", "audio/webm", "audio/mp4", "audio/ogg;codecs=opus"];

function pickType(): string | undefined {
  return preferredTypes.find((t) => MediaRecorder.isTypeSupported(t));
}

/** The mic couldn't be opened: permission refused, or no mic on the device. */
export class MicError extends Error {
  readonly reason: "blocked" | "missing";

  constructor(reason: "blocked" | "missing") {
    super(reason);
    this.reason = reason;
  }
}

export interface Recording {
  /** Stops and returns the clip. */
  stop(): Promise<Blob>;
  /** Stops and throws the clip away. */
  cancel(): void;
}

export async function startRecording(): Promise<Recording> {
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: true, noiseSuppression: true },
    });
  } catch (err) {
    const missing = err instanceof DOMException && (err.name === "NotFoundError" || err.name === "OverconstrainedError");
    throw new MicError(missing ? "missing" : "blocked");
  }

  const type = pickType();
  const rec = new MediaRecorder(stream, type ? { mimeType: type } : undefined);
  const chunks: Blob[] = [];
  rec.ondataavailable = (e) => {
    if (e.data.size > 0) chunks.push(e.data);
  };
  const release = () => stream.getTracks().forEach((t) => t.stop());
  rec.start();

  return {
    stop: () =>
      new Promise<Blob>((resolve) => {
        rec.onstop = () => {
          release();
          resolve(new Blob(chunks, { type: rec.mimeType || type || "audio/webm" }));
        };
        if (rec.state === "inactive") rec.onstop(new Event("stop"));
        else rec.stop();
      }),
    cancel: () => {
      rec.onstop = release;
      if (rec.state === "inactive") release();
      else rec.stop();
    },
  };
}
