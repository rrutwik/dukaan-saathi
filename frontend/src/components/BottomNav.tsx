import { NavLink } from "react-router";
import { ui } from "../strings";

const links = [
  { to: "/", label: ui.navHome },
  { to: "/inventory", label: ui.navInventory },
  { to: "/today", label: ui.navToday },
];

export function BottomNav() {
  return (
    <nav className="grid grid-cols-3border-t-2 border-line bg-paper pb-[env(safe-area-inset-bottom)]">
      {links.map((l) => (
        <NavLink
          key={l.to}
          to={l.to}
          end
          className={({ isActive }) =>
            `flex min-h-16 items-center justify-center text-lg font-semibold ${
              isActive ? "border-t-4 border-brand text-brand" : "border-t-4 border-transparent text-muted"
            }`
          }
        >
          {l.label}
        </NavLink>
      ))}
    </nav>
  );
}
