// Hold-to-talk recording. The mic is opened per recording and closed right
// after, so the browser's "recording" indicator is only on while the button
// is held.
//
// MediaRecorder is used where it exists. Some browsers have the mic but no
// MediaRecorder (Chrome and in-app browsers on iPhone), so there the raw
// samples are captured with Web Audio and sent as a WAV file instead.

/** maxClipMs: a command is a sentence or two; recording stops here. */
export const maxClipMs = 15_000;
/** minClipMs: shorter presses are taps, not speech. */
export const minClipMs = 600;

export type MicSupport = "ok" | "insecure" | "unsupported";

/** Whether this page can record at all. Browsers only allow the mic on https or localhost. */
export function micSupport(): MicSupport {
  if (!window.isSecureContext) return "insecure";
  if (!navigator.mediaDevices?.getUserMedia) return "unsupported";
  if (typeof MediaRecorder === "undefined" && !canCaptureWav()) return "unsupported";
  return "ok";
}

/** Chrome and Firefox record WebM/Opus, Safari MP4/AAC; the server accepts all of these and WAV. */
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
  /** How loud the mic is right now, 0 to 1, for the level meter. */
  level(): number;
}

/** A recorder before the level meter is attached. */
type Clip = Omit<Recording, "level">;

export async function startRecording(): Promise<Recording> {
  const wav = typeof MediaRecorder === "undefined";
  // The Web Audio context is created before the mic prompt, while the press
  // still counts as a user gesture; iOS keeps it suspended otherwise. It
  // records the WAV fallback, and drives the level meter on both paths.
  const ctx = wav ? newAudioContext() : tryAudioContext();

  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: true, noiseSuppression: true },
    });
  } catch (err) {
    void ctx?.close();
    const missing = err instanceof DOMException && (err.name === "NotFoundError" || err.name === "OverconstrainedError");
    throw new MicError(missing ? "missing" : "blocked");
  }

  const meter = ctx ? attachMeter(ctx, stream) : silentMeter;
  if (!wav) return withMeter(recordMedia(stream), meter, ctx);
  try {
    // recordWav closes the context itself.
    return withMeter(await recordWav(ctx!, stream), meter, null);
  } catch {
    meter.release();
    stream.getTracks().forEach((t) => t.stop());
    void ctx?.close();
    throw new MicError("missing");
  }
}

// ---- Level meter ----

/** meterFftSize: samples read per level check (about 20 ms at 48 kHz). */
const meterFftSize = 1024;
/** meterGain: speech is quiet in RMS terms (about 0.02–0.15), so it is scaled up to fill the meter. */
const meterGain = 6;

interface Meter {
  level: () => number;
  release: () => void;
}

const silentMeter: Meter = { level: () => 0, release: () => {} };

function attachMeter(ctx: AudioContext, stream: MediaStream): Meter {
  try {
    const source = ctx.createMediaStreamSource(stream);
    const analyser = ctx.createAnalyser();
    analyser.fftSize = meterFftSize;
    source.connect(analyser);
    const buf = new Float32Array(meterFftSize);
    return {
      level: () => {
        analyser.getFloatTimeDomainData(buf);
        let sum = 0;
        for (const s of buf) sum += s * s;
        return Math.min(1, Math.sqrt(sum / buf.length) * meterGain);
      },
      release: () => source.disconnect(),
    };
  } catch {
    return silentMeter;
  }
}

/** Adds the meter to a recorder and closes the meter's own context (if any) when done. */
function withMeter(rec: Clip, meter: Meter, ownCtx: AudioContext | null): Recording {
  const done = () => {
    meter.release();
    void ownCtx?.close();
  };
  return {
    level: meter.level,
    stop: () =>
      rec.stop().then((clip) => {
        done();
        return clip;
      }),
    cancel: () => {
      rec.cancel();
      done();
    },
  };
}

function recordMedia(stream: MediaStream): Clip {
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

// ---- WAV fallback ----

/** wavRate: 16 kHz mono is what speech-to-text models expect; 15 s is about 480 KB. */
const wavRate = 16_000;
/** frameSize: samples the worklet collects before posting them (about 85 ms at 48 kHz). */
const frameSize = 4096;
/** flushWaitMs: how long stop() waits for the worklet's last samples. */
const flushWaitMs = 500;
/** processorName: the AudioWorklet processor registered below. */
const processorName = "wav-capture";

/**
 * Runs on the audio thread: collects mono samples and posts them in frames.
 * "flush" posts what is left, then null to say it is done. It is loaded from
 * a Blob URL, so no extra build file is needed.
 */
const workletSource = `
class WavCapture extends AudioWorkletProcessor {
  constructor() {
    super();
    this.buf = new Float32Array(${frameSize});
    this.n = 0;
    this.port.onmessage = () => {
      if (this.n > 0) this.port.postMessage(this.buf.slice(0, this.n));
      this.n = 0;
      this.port.postMessage(null);
    };
  }
  process(inputs) {
    const ch = inputs[0] && inputs[0][0];
    if (ch) {
      for (let i = 0; i < ch.length; i++) {
        this.buf[this.n++] = ch[i];
        if (this.n === this.buf.length) {
          this.port.postMessage(this.buf.slice());
          this.n = 0;
        }
      }
    }
    return true;
  }
}
registerProcessor("${processorName}", WavCapture);
`;
/** bytesPerSample: 16-bit PCM. */
const bytesPerSample = 2;
/** wavHeaderBytes: the fixed RIFF/WAVE header before the samples. */
const wavHeaderBytes = 44;
/** pcmMax: largest 16-bit sample value. */
const pcmMax = 0x7fff;

function audioContextClass(): typeof AudioContext | undefined {
  const w = window as unknown as { AudioContext?: typeof AudioContext; webkitAudioContext?: typeof AudioContext };
  return w.AudioContext ?? w.webkitAudioContext;
}

function canCaptureWav(): boolean {
  return Boolean(audioContextClass()) && typeof AudioWorkletNode !== "undefined";
}

function newAudioContext(): AudioContext {
  const Ctx = audioContextClass();
  if (!Ctx) throw new MicError("missing");
  const ctx = new Ctx();
  void ctx.resume();
  return ctx;
}

/** A context for the level meter only; recording still works without one. */
function tryAudioContext(): AudioContext | null {
  try {
    return newAudioContext();
  } catch {
    return null;
  }
}

async function recordWav(ctx: AudioContext, stream: MediaStream): Promise<Clip> {
  const url = URL.createObjectURL(new Blob([workletSource], { type: "text/javascript" }));
  try {
    await ctx.audioWorklet.addModule(url);
  } finally {
    URL.revokeObjectURL(url);
  }

  const source = ctx.createMediaStreamSource(stream);
  const node = new AudioWorkletNode(ctx, processorName, { numberOfInputs: 1, numberOfOutputs: 1, channelCount: 1 });
  // Some browsers only run a node that reaches the output; a muted gain keeps
  // the mic out of the speaker.
  const mute = ctx.createGain();
  mute.gain.value = 0;
  const frames: Float32Array[] = [];
  let flushed: (() => void) | null = null;
  node.port.onmessage = (e: MessageEvent<Float32Array | null>) => {
    if (e.data) frames.push(e.data);
    else flushed?.();
  };
  source.connect(node);
  node.connect(mute);
  mute.connect(ctx.destination);

  const release = () => {
    node.port.onmessage = null;
    source.disconnect();
    node.disconnect();
    mute.disconnect();
    stream.getTracks().forEach((t) => t.stop());
    void ctx.close();
  };

  return {
    stop: async () => {
      // Ask for the last partial frame, but never wait long for it.
      await new Promise<void>((resolve) => {
        flushed = resolve;
        node.port.postMessage("flush");
        window.setTimeout(resolve, flushWaitMs);
      });
      const rate = ctx.sampleRate;
      release();
      return encodeWav(downsample(join(frames), rate, wavRate), wavRate);
    },
    cancel: release,
  };
}

function join(frames: Float32Array[]): Float32Array {
  const out = new Float32Array(frames.reduce((n, f) => n + f.length, 0));
  let at = 0;
  for (const f of frames) {
    out.set(f, at);
    at += f.length;
  }
  return out;
}

/** Averages each run of input samples into one output sample. */
function downsample(input: Float32Array, from: number, to: number): Float32Array {
  if (from <= to) return input;
  const ratio = from / to;
  const out = new Float32Array(Math.floor(input.length / ratio));
  for (let i = 0; i < out.length; i++) {
    const start = Math.floor(i * ratio);
    const end = Math.min(input.length, Math.floor((i + 1) * ratio));
    let sum = 0;
    for (let j = start; j < end; j++) sum += input[j];
    out[i] = end > start ? sum / (end - start) : 0;
  }
  return out;
}

function encodeWav(samples: Float32Array, rate: number): Blob {
  const dataBytes = samples.length * bytesPerSample;
  const view = new DataView(new ArrayBuffer(wavHeaderBytes + dataBytes));
  const text = (at: number, s: string) => {
    for (let i = 0; i < s.length; i++) view.setUint8(at + i, s.charCodeAt(i));
  };
  text(0, "RIFF");
  view.setUint32(4, wavHeaderBytes - 8 + dataBytes, true);
  text(8, "WAVE");
  text(12, "fmt ");
  view.setUint32(16, 16, true); // fmt chunk size
  view.setUint16(20, 1, true); // PCM
  view.setUint16(22, 1, true); // mono
  view.setUint32(24, rate, true);
  view.setUint32(28, rate * bytesPerSample, true); // bytes per second
  view.setUint16(32, bytesPerSample, true); // block align
  view.setUint16(34, bytesPerSample * 8, true); // bits per sample
  text(36, "data");
  view.setUint32(40, dataBytes, true);
  for (let i = 0; i < samples.length; i++) {
    const s = Math.max(-1, Math.min(1, samples[i]));
    view.setInt16(wavHeaderBytes + i * bytesPerSample, Math.round(s * pcmMax), true);
  }
  return new Blob([view], { type: "audio/wav" });
}
