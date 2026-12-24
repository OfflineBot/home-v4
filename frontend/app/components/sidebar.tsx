import { useEffect, useRef, useState } from "react";
import { Form, Link, NavLink, useLocation } from "react-router";
import { Icon } from "./icons";
import {
  accent,
  adminItem,
  homeItem,
  navItems,
  settingsItem,
  type NavItem,
} from "../lib/nav";
import { cookieName } from "../lib/sidebar";

const row =
  "flex items-center justify-start overflow-hidden rounded-md px-2 outline-none transition-colors duration-150 ease-out focus-visible:ring-2 focus-visible:ring-ui-ring motion-reduce:transition-none";
const slot = "grid size-6 shrink-0 place-items-center";

type SidebarProps = {
  defaultOpen?: boolean;
  isAdmin?: boolean;
  items?: NavItem[];
};

const linkClass = ({ isActive }: { isActive: boolean }) =>
  `${row} h-9 hover:bg-ui-hover ${
    isActive
      ? "bg-[color-mix(in_oklab,var(--accent)_14%,transparent)] text-[var(--accent-fg)]"
      : "text-ui-fg-muted hover:text-ui-fg"
  }`;

function NavLinks({ items, label }: { items: NavItem[]; label: string }) {
  return (
    <>
      <NavLink
        to="/"
        end
        title="Home"
        style={accent(homeItem)}
        className={linkClass}
      >
        <span className={`${slot} text-[var(--accent)]`}>
          <Icon name="home" />
        </span>
        <span className={label}>{homeItem.label}</span>
      </NavLink>

      <div className="my-1 border-t border-ui-border-soft" />

      {items.map((item) => (
        <NavLink
          key={item.slug}
          to={`/${item.slug}`}
          title={item.label}
          style={accent(item)}
          className={linkClass}
        >
          <span className={`${slot} text-[var(--accent)]`}>
            <Icon name={item.slug} />
          </span>
          <span className={label}>{item.label}</span>
        </NavLink>
      ))}
    </>
  );
}

// On a phone the sidebar would eat a third of the screen, so below md it
// becomes a bar at the top with a menu that slides in over the page.
function MobileNav({ isAdmin, items }: { isAdmin: boolean; items: NavItem[] }) {
  const [open, setOpen] = useState(false);
  const { pathname } = useLocation();

  useEffect(() => {
    setOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!open) return;

    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") setOpen(false);
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [open]);

  const label = "ml-3 truncate text-sm";
  const menuRow = `${row} gap-3 h-10 text-sm text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`;

  return (
    <div className="md:hidden">
      <div className="flex h-12 items-center gap-2 px-1">
        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-expanded={open}
          aria-label="Open menu"
          className={`${row} h-10 cursor-pointer text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`}
        >
          <span className={slot}>
            <Icon name="menu" />
          </span>
        </button>
        <Link to="/" className="text-lg font-semibold text-ctp-mauve">
          home-v4
        </Link>
      </div>

      <div
        inert={!open}
        className={`fixed inset-0 z-50 transition-[visibility] duration-300 motion-reduce:transition-none ${
          open ? "visible" : "invisible"
        }`}
      >
        <button
          type="button"
          aria-label="Close menu"
          tabIndex={-1}
          onClick={() => setOpen(false)}
          className={`absolute inset-0 bg-black/40 transition-opacity duration-300 motion-reduce:transition-none ${
            open ? "opacity-100" : "opacity-0"
          }`}
        />
        <nav
          aria-label="Main"
          className={`absolute inset-y-0 left-0 flex w-72 max-w-[85vw] flex-col gap-0.5 overflow-y-auto border-r border-ui-border bg-ui-raised p-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] transition-transform duration-300 ease-out motion-reduce:transition-none ${
            open ? "translate-x-0" : "-translate-x-full"
          }`}
        >
          <div className="flex h-12 items-center gap-2">
            <span className="ml-2 text-lg font-semibold text-ctp-mauve">home-v4</span>
            <button
              type="button"
              onClick={() => setOpen(false)}
              aria-label="Close menu"
              className={`${row} ml-auto h-10 cursor-pointer text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`}
            >
              <span className={slot}>
                <Icon name="close" />
              </span>
            </button>
          </div>

          <NavLinks items={items} label={label} />

          <div className="mt-auto flex flex-col gap-0.5 border-t border-ui-border-soft pt-2">
            {isAdmin && (
              <Link to={`/${adminItem.slug}`} style={accent(adminItem)} className={menuRow}>
                <span className={`${slot} text-[var(--accent)]`}>
                  <Icon name="security" />
                </span>
                {adminItem.label}
              </Link>
            )}
            <Link to={`/${settingsItem.slug}`} style={accent(settingsItem)} className={menuRow}>
              <span className={`${slot} text-[var(--accent)]`}>
                <Icon name={settingsItem.slug} />
              </span>
              {settingsItem.label}
            </Link>
            <Form method="post" action="/logout">
              <button type="submit" className={`${menuRow} w-full cursor-pointer`}>
                <span className={`${slot} text-ui-danger`}>
                  <Icon name="logout" />
                </span>
                Logout
              </button>
            </Form>
          </div>
        </nav>
      </div>
    </div>
  );
}

export function Sidebar({ defaultOpen = true, isAdmin = false, items = navItems }: SidebarProps) {
  return (
    <>
      <MobileNav isAdmin={isAdmin} items={items} />
      <DesktopSidebar defaultOpen={defaultOpen} isAdmin={isAdmin} items={items} />
    </>
  );
}

function DesktopSidebar({
  defaultOpen,
  isAdmin,
  items,
}: {
  defaultOpen: boolean;
  isAdmin: boolean;
  items: NavItem[];
}) {
  const [open, setOpen] = useState(defaultOpen);
  const [menuOpen, setMenuOpen] = useState(false);
  const account = useRef<HTMLDivElement>(null);
  const { pathname } = useLocation();

  useEffect(() => {
    setMenuOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!menuOpen) return;

    function onPointerDown(event: PointerEvent) {
      if (!account.current?.contains(event.target as Node)) {
        setMenuOpen(false);
      }
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") setMenuOpen(false);
    }

    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [menuOpen]);

  function toggle() {
    const next = !open;
    setOpen(next);
    document.cookie = `${cookieName}=${
      next ? "open" : "closed"
    }; path=/; max-age=31536000; samesite=lax`;
  }

  const label = `truncate text-sm transition-[opacity,margin,translate] duration-300 ease-out motion-reduce:transition-none ${
    open ? "ml-3 translate-x-0 opacity-100" : "ml-0 w-0 -translate-x-1 opacity-0"
  }`;

  return (
    <aside
      className={`hidden shrink-0 flex-col transition-[width] duration-300 md:flex ease-out motion-reduce:transition-none ${
        open ? "w-60 px-2" : "w-14 px-2"
      }`}
    >
      <button
        type="button"
        onClick={toggle}
        aria-expanded={open}
        aria-label={open ? "Collapse sidebar" : "Expand sidebar"}
        title="home-v4"
        className={`${row} h-12 cursor-pointer text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`}
      >
        <span className={slot}>
          <Icon name="menu" />
        </span>
        <span className={`${label} font-semibold text-ctp-mauve`}>home-v4</span>
      </button>

      <nav className="mt-2 flex flex-col gap-0.5">
        <NavLinks items={items} label={label} />
      </nav>

      <div
        ref={account}
        className="relative mt-auto border-t border-ui-border-soft pt-2"
      >
        <div
          role="menu"
          inert={!menuOpen}
          className={`absolute bottom-full left-0 z-50 mb-2 w-48 origin-bottom-left rounded-lg border border-ui-border bg-ui-raised p-1 transition-[opacity,translate,scale,visibility] duration-200 ease-out motion-reduce:transition-none ${
            menuOpen
              ? "visible translate-y-0 scale-100 opacity-100"
              : "invisible translate-y-1 scale-95 opacity-0"
          }`}
        >
          {isAdmin && (
            <Link
              to={`/${adminItem.slug}`}
              role="menuitem"
              style={accent(adminItem)}
              className={`${row} gap-3 h-9 text-sm text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`}
            >
              <span className={`${slot} text-[var(--accent)]`}>
                <Icon name="security" />
              </span>
              {adminItem.label}
            </Link>
          )}
          <Link
            to={`/${settingsItem.slug}`}
            role="menuitem"
            style={accent(settingsItem)}
            className={`${row} gap-3 h-9 text-sm text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`}
          >
            <span className={`${slot} text-[var(--accent)]`}>
              <Icon name={settingsItem.slug} />
            </span>
            {settingsItem.label}
          </Link>
          <Form method="post" action="/logout">
            <button
              type="submit"
              role="menuitem"
              className={`${row} gap-3 h-9 w-full cursor-pointer text-sm text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`}
            >
              <span className={`${slot} text-ui-danger`}>
                <Icon name="logout" />
              </span>
              Logout
            </button>
          </Form>
        </div>

        <button
          type="button"
          onClick={() => setMenuOpen(!menuOpen)}
          aria-expanded={menuOpen}
          aria-haspopup="menu"
          title="Account"
          className={`group ${row} h-9 w-full cursor-pointer text-ui-fg-muted hover:bg-ui-hover hover:text-ui-fg`}
        >
          <span className={slot}>
            <span className="grid size-5 shrink-0 place-items-center rounded-full border border-ui-border transition-colors group-hover:border-ui-ring">
              <Icon name="user" className="size-3.5" />
            </span>
          </span>
          <span className={label}>Account</span>
        </button>
      </div>
    </aside>
  );
}
