import { Route, Routes } from "react-router";
import { useSession } from "./api/hooks";
import { AttentionButton } from "./components/Attention";
import { BottomNav } from "./components/BottomNav";
import { RoleSwitch } from "./components/RoleSwitch";
import { Home } from "./pages/Home";
import { Inventory } from "./pages/Inventory";
import { Today } from "./pages/Today";
import { useRole } from "./role";
import { appName, ui } from "./strings";

export function App() {
  // The session call creates this browser's demo shop and sets its cookie,
  // so nothing else is requested until it has succeeded.
  const session = useSession();
  // The header colour shows the mode at a glance: green Owner, blue Helper.
  const role = useRole();

  return (
    <div className="mx-auto flex h-dvh max-w-xl flex-col bg-canvas">
      <header
        className={`flex items-center justify-between gap-3 px-4 py-2 text-brand-ink ${
          role === "helper" ? "bg-helper" : "bg-brand"
        }`}
      >
        <h1 className="min-w-0 truncate text-xl font-bold">{appName}</h1>
        <div className="flex shrink-0 items-center gap-2">
          {session.isSuccess && <AttentionButton />}
          <RoleSwitch />
        </div>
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
          <Route path="/today" element={<Today />} />
          <Route path="*" element={<Home />} />
        </Routes>
      )}

      <BottomNav />
    </div>
  );
}
