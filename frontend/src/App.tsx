import { useEffect } from "react";
import { NavLink, Route, Routes } from "react-router";
import type { Role } from "./api/types";
import { useSession } from "./api/hooks";
import { AttentionButton } from "./components/Attention";
import { BottomNav, navLinks } from "./components/BottomNav";
import { RoleSwitch } from "./components/RoleSwitch";
import { Count } from "./pages/Count";
import { Home } from "./pages/Home";
import { Inventory } from "./pages/Inventory";
import { Settings } from "./pages/Settings";
import { Today } from "./pages/Today";
import { useRole } from "./role";
import { appName, ui } from "./strings";

// The mode colour fills the header (phone, tablet) or the sidebar (laptop),
// so Owner and Helper can't be mixed up at a glance.
const modeBg: Record<Role, string> = { owner: "bg-brand", helper: "bg-helper" };
// The phone's status bar takes the mode colour too (the values of --color-brand and --color-helper).
const themeColor: Record<Role, string> = { owner: "#1e5b43", helper: "#2e3f9e" };

export function App() {
  // The session call creates this browser's demo shop and sets its cookie,
  // so nothing else is requested until it has succeeded.
  const session = useSession();
  const role = useRole();

  useEffect(() => {
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", themeColor[role]);
  }, [role]);

  return (
    // The page itself scrolls (not an inner box), which is what scrolls
    // smoothly on phones: the header sticks to the top and the tabs are fixed
    // at the bottom, with --header-h and --tabs-h (index.css) keeping room.
    <div className="min-h-dvh bg-canvas lg:flex">
      <Sidebar role={role} ready={session.isSuccess} />

      <div className="flex min-h-dvh min-w-0 flex-1 flex-col">
        <header
          className={`sticky top-0 z-30 flex h-(--header-h) items-center justify-between gap-2 px-3 pt-[env(safe-area-inset-top)] text-brand-ink shadow-sm sm:px-4 lg:hidden ${modeBg[role]}`}
        >
          <Brand />
          <div className="flex shrink-0 items-center gap-2">
            {session.isSuccess && <AttentionButton />}
            <RoleSwitch />
          </div>
        </header>

        <main className="flex flex-1 flex-col pb-(--tabs-h)">
          {session.isPending && <p className="p-4 text-muted">{ui.loading}</p>}
          {session.isError && (
            <div className="surface m-4 p-4" role="alert">
              <p className="font-semibold text-danger">{ui.networkError}</p>
              <button type="button" onClick={() => session.refetch()} className="btn-tonal mt-3 w-full">
                {ui.retry}
              </button>
            </div>
          )}
          {session.isSuccess && (
            <Routes>
              <Route path="/" element={<Home />} />
              <Route path="/inventory" element={<Inventory />} />
              <Route path="/inventory/count" element={<Count />} />
              <Route path="/today" element={<Today />} />
              <Route path="/settings" element={<Settings />} />
              <Route path="*" element={<Home />} />
            </Routes>
          )}
        </main>

        <BottomNav />
      </div>
    </div>
  );
}

function Brand() {
  return (
    <p className="min-w-0 truncate font-display text-xl leading-none font-bold sm:text-2xl">
      {appName}
    </p>
  );
}

/** Laptop navigation: name, pages, the bell and the mode switch on the mode colour. */
function Sidebar({ role, ready }: { role: Role; ready: boolean }) {
  return (
    <div
      className={`hidden w-64 shrink-0 flex-col gap-6 overflow-y-auto px-4 py-5 text-brand-ink lg:sticky lg:top-0 lg:flex lg:h-dvh ${modeBg[role]}`}
    >
      <div className="flex items-center justify-between gap-2 px-2">
        <Brand />
        {ready && <AttentionButton />}
      </div>
      <nav aria-label={ui.navLabel}>
        <ul className="flex flex-col gap-1">
          {navLinks.map(({ to, label, Icon }) => (
            <li key={to}>
              <NavLink
                to={to}
                end={to === "/"}
                className={({ isActive }) =>
                  `flex min-h-12 items-center gap-3 rounded-xl px-3 text-lg font-semibold ${
                    isActive ? "bg-paper text-ink" : "text-brand-ink/90 hover:bg-white/10"
                  }`
                }
              >
                <Icon />
                {label}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <div className="mt-auto flex flex-col gap-2">
        <p className="px-2 text-brand-ink/80">{role === "owner" ? ui.ownerMode : ui.helperMode}</p>
        <RoleSwitch wide />
      </div>
    </div>
  );
}
