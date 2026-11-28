import { Link, Route, Routes } from "react-router";
import { useSession } from "./api/hooks";
import { BottomNav } from "./components/BottomNav";
import { RoleSwitch } from "./components/RoleSwitch";
import { Home } from "./pages/Home";
import { Inventory } from "./pages/Inventory";
import { appName, ui } from "./strings";

export function App() {
  // The session call creates this browser's demo shop and sets its cookie,
  // so nothing else is requested until it has succeeded.
  const session = useSession();

  return (
    <div className="mx-auto flex h-dvh max-w-xl flex-col bg-canvas">
      <header className="flex items-center justify-between gap-3 bg-brand px-4 py-2 text-brand-ink">
        <div className="flex min-w-0 items-center gap-2">
          <h1 className="truncate text-xl font-bold">{appName}</h1>
          {session.data && session.data.low_stock_count > 0 && (
            <Link
              to="/inventory"
              className="shrink-0 rounded-full bg-low px-3 py-1 font-bold text-white"
            >
              {ui.lowBadge(session.data.low_stock_count)}
            </Link>
          )}
        </div>
        <RoleSwitch />
      </header>

      {session.isPending && <p className="p-4 text-muted">{ui.loading}</p>}
      {session.isError && (
        <div className="m-4 rounded-2xl border-2 border-danger bg-danger-bg p-4" role="alert">
          <p className="font-semibold text-danger">{ui.networkError}</p>
          <button
            type="button"
            onClick={() => session.refetch()}
            className="mt-3 min-h-14 w-full rounded-xl border-2 border-danger bg-paper font-semibold text-danger"
          >
            {ui.retry}
          </button>
        </div>
      )}
      {session.isSuccess && (
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/inventory" element={<Inventory />} />
          <Route path="*" element={<Home />} />
        </Routes>
      )}

      <BottomNav />
    </div>
  );
}
