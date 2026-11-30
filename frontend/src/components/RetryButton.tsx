import { useEffect, useState } from "react";
import { ui } from "../strings";

const tickMs = 1000;

/** A retry button that stays disabled for afterSec seconds, counting down. */
export function RetryButton({ afterSec = 0, onRetry }: { afterSec?: number; onRetry: () => void }) {
  const [left, setLeft] = useState(afterSec);

  useEffect(() => {
    if (left <= 0) return;
    const t = setTimeout(() => setLeft((s) => s - 1), tickMs);
    return () => clearTimeout(t);
  }, [left]);

  return (
    <button
      type="button"
      onClick={onRetry}
      disabled={left > 0}
      className="btn-tonal mt-3 min-h-12 bg-danger-bg text-danger"
    >
      {left > 0 ? ui.retryIn(left) : ui.retry}
    </button>
  );
}
