"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { type ReactNode, useEffect, useState } from "react";
import { useAuth } from "@/components/auth-context";

type WorkspaceRole = "homeowner" | "contractor";
type IconName = "overview" | "repairs" | "calendar" | "payments" | "home" | "requests" | "jobs" | "history" | "logout";

type NavItem = {
  label: string;
  mobileLabel?: string;
  href: string;
  hash: string;
  icon: IconName;
};

type ShellProps = {
  role: WorkspaceRole;
  title: string;
  description?: string;
  action?: ReactNode;
  onboarding?: boolean;
  children: ReactNode;
};

const navigation: Record<WorkspaceRole, NavItem[]> = {
  homeowner: [
    { label: "Overview", href: "/homeowner#overview", hash: "#overview", icon: "overview" },
    { label: "Repairs", href: "/homeowner#repairs", hash: "#repairs", icon: "repairs" },
    { label: "Calendar", href: "/homeowner#calendar", hash: "#calendar", icon: "calendar" },
    { label: "Payments", href: "/homeowner#payments", hash: "#payments", icon: "payments" },
    { label: "Home record", mobileLabel: "Record", href: "/homeowner#home-record", hash: "#home-record", icon: "home" },
  ],
  contractor: [
    { label: "Today", href: "/contractor#today", hash: "#today", icon: "overview" },
    { label: "Jobs", href: "/contractor#jobs", hash: "#jobs", icon: "jobs" },
    { label: "History", href: "/contractor#history", hash: "#history", icon: "history" },
    { label: "Payments", href: "/contractor#payments", hash: "#payments", icon: "payments" },
  ],
};

function resolveActiveHash(role: WorkspaceRole, pathname: string, currentHash: string): string {
  if (role === "homeowner") {
    if (pathname.startsWith("/homeowner/projects")) {
      return "#repairs";
    }
    if (currentHash === "#history") {
      return "#home-record";
    }
    const valid = new Set(navigation.homeowner.map((item) => item.hash));
    return valid.has(currentHash) ? currentHash : "#overview";
  }
  if (pathname.startsWith("/contractor/projects") || pathname.startsWith("/contractor/claim")) {
    return "#jobs";
  }
  const valid = new Set(navigation.contractor.map((item) => item.hash));
  return valid.has(currentHash) ? currentHash : "#today";
}

export function SiteShell({ role, title, description, action, onboarding = false, children }: ShellProps) {
  const { user, logout } = useAuth();
  const pathname = usePathname() || (role === "homeowner" ? "/homeowner" : "/contractor");
  const [currentHash, setCurrentHash] = useState<string>("");

  useEffect(() => {
    const syncHash = () => setCurrentHash(window.location.hash || "");
    syncHash();
    window.addEventListener("hashchange", syncHash);
    return () => window.removeEventListener("hashchange", syncHash);
  }, [pathname]);

  const activeHash = resolveActiveHash(role, pathname, currentHash);
  const navItems = onboarding ? navigation[role].slice(0, 1) : navigation[role];
  const basePath = role === "homeowner" ? "/homeowner" : "/contractor";

  function handleNavClick(event: React.MouseEvent<HTMLAnchorElement>, item: NavItem) {
    setCurrentHash(item.hash);
    if (pathname === basePath) {
      event.preventDefault();
      window.history.replaceState(null, "", item.href);
      const targetID = item.hash.replace(/^#/, "");
      if (targetID === "overview" || targetID === "today") {
        window.scrollTo({ top: 0 });
        return;
      }
      document.getElementById(targetID)?.scrollIntoView({ block: "start" });
    }
  }
  const initials = user.display_name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase())
    .join("");

  return (
    <div className="app-frame">
      <aside className="app-sidebar">
        <Link className="sidebar-brand" href={role === "homeowner" ? "/homeowner" : "/contractor"}>
          <span className="brand-name">MyCasa</span>
          <span className="brand-pro">Pro</span>
        </Link>

        <div className="workspace-label">{role === "homeowner" ? "My home" : "Contractor desk"}</div>
        <nav className="sidebar-nav" aria-label={`${role} navigation`}>
          {navItems.map((item) => {
            const isCurrent = item.hash === activeHash;
            return (
              <Link
                className={isCurrent ? "nav-item is-current" : "nav-item"}
                aria-current={isCurrent ? "page" : undefined}
                href={item.href}
                key={item.label}
                onClick={(event) => handleNavClick(event, item)}
              >
                <NavIcon name={item.icon} />
                <span>{item.label}</span>
              </Link>
            );
          })}
        </nav>

        <div className="sidebar-account">
          <span className="account-copy">
            <strong>{user.display_name}</strong>
            <small>{user.email}</small>
          </span>
          <button className="signout-button" type="button" onClick={() => void logout()} aria-label="Sign out">
            <NavIcon name="logout" />
          </button>
        </div>
      </aside>

      <div className="app-main">
        <header className="mobile-header">
          <Link className="sidebar-brand" href={role === "homeowner" ? "/homeowner" : "/contractor"}>
            <span className="brand-name">MyCasa</span>
            <span className="brand-pro">Pro</span>
          </Link>
          <div className="mobile-header-actions">
            <span className="account-avatar" aria-hidden="true">{initials || "U"}</span>
            <button className="text-button" type="button" onClick={() => void logout()}>
              Sign out
            </button>
          </div>
        </header>

        <main className="workspace-content">
          <header className="page-heading">
            <div>
              <p className="kicker">{role === "homeowner" ? "Private home record" : "Professional work desk"}</p>
              <h1>{title}</h1>
              {description ? <p>{description}</p> : null}
            </div>
            {action ? <div className="page-action">{action}</div> : null}
          </header>
          {children}
        </main>

        {!onboarding ? (
          <nav className="mobile-nav" aria-label={`${role} mobile navigation`}>
            {navItems.map((item) => {
              const isCurrent = item.hash === activeHash;
              return (
                <Link
                  className={isCurrent ? "mobile-nav-item is-current" : "mobile-nav-item"}
                  aria-current={isCurrent ? "page" : undefined}
                  aria-label={item.label}
                  href={item.href}
                  key={item.label}
                  onClick={(event) => handleNavClick(event, item)}
                >
                  <NavIcon name={item.icon} />
                  <span>{item.mobileLabel || item.label}</span>
                </Link>
              );
            })}
          </nav>
        ) : null}
      </div>
    </div>
  );
}

function NavIcon({ name }: { name: IconName }) {
  const paths: Record<IconName, ReactNode> = {
    overview: <path d="M4 5h6v6H4zM14 5h6v4h-6zM14 13h6v6h-6zM4 15h6v4H4z" />,
    repairs: <path d="m14.5 5.5 4 4M13 7l4 4M5 19l3.3-.8L18 7.5 14.5 4 4.8 13.7 4 17z" />,
    calendar: <path d="M5 4v3M19 4v3M4 9h16M5 6h14a1 1 0 0 1 1 1v12H4V7a1 1 0 0 1 1-1z" />,
    payments: <path d="M4 7h16v11H4zM4 10h16M7 15h4" />,
    home: <path d="m3 11 9-7 9 7M5 10v10h14V10M9 20v-6h6v6" />,
    requests: <path d="M6 4h12v16H6zM9 8h6M9 12h6M9 16h4" />,
    jobs: <path d="M4 8h16v11H4zM9 8V5h6v3M4 12h16M10 12v2h4v-2" />,
    history: <path d="M12 7v5l3 2M4 12a8 8 0 1 0 2.3-5.7L4 8.5M4 4v4.5h4.5" />,
    logout: <path d="M10 5H5v14h5M14 8l4 4-4 4M18 12H9" />,
  };
  return (
    <svg className="nav-icon" viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
      {paths[name]}
    </svg>
  );
}
