import Link from "next/link";
import type { ReactNode } from "react";
import { BusseLogo } from "@/components/busse-logo";
import { ThemeToggle } from "@/components/theme-toggle";

const LINKS = [
  { href: "/", label: "Home" },
  { href: "/kiosk", label: "Kiosk" },
  { href: "/board", label: "Board" },
  { href: "/tv", label: "TV" },
  { href: "/docs", label: "Documents" },
  { href: "/admin", label: "Admin" },
] as const;

export function SiteChrome({
  current,
  children,
}: {
  current: string;
  children: ReactNode;
}) {
  return (
    <div className="flex min-h-svh flex-col">
      <a className="skip" href="#main">
        Skip to content
      </a>
      <div className="utility">
        <div className="utility-inner">
          <span>Busse Hospital Disposables · Hauppauge, NY</span>
          <span>Shop floor</span>
        </div>
      </div>
      <header className="top">
        <div className="top-row">
          <Link href="/" className="brand">
            <BusseLogo href={null} />
          </Link>
          <div className="ml-auto">
            <ThemeToggle />
          </div>
        </div>
        <div className="nav-row">
          <nav className="site-nav" aria-label="Sections">
            {LINKS.map((link) => (
              <Link
                key={link.href}
                href={link.href}
                aria-current={link.href === current ? "page" : undefined}
              >
                {link.label}
              </Link>
            ))}
          </nav>
        </div>
      </header>
      <main id="main" className="flex-1">
        {children}
      </main>
      <footer className="site-footer">
        <div className="utility-inner">
          <span>Busse Hospital Disposables</span>
          <span>75 Arkay Drive, Hauppauge, NY</span>
        </div>
      </footer>
    </div>
  );
}
