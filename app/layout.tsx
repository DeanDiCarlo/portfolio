import type { Metadata } from "next";
import { ArrowUpRight } from "lucide-react";
import Link from "next/link";
import "@fontsource-variable/fraunces/wght.css";
import "@fontsource-variable/inter/wght.css";
import "@fontsource/ibm-plex-mono/400.css";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "Dean DiCarlo · Engineering Portfolio", template: "%s · Dean DiCarlo" },
  description: "Dean DiCarlo’s engineering portfolio. Case studies in AI engineering, deployment, and verification.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en">
      <body>
        <a className="skip-link" href="#main">Skip to content</a>
        <header className="shell site-header">
          <Link className="brand" href="/" aria-label="Dean DiCarlo">
            <svg width="36" height="36" viewBox="0 0 36 36" fill="none" aria-hidden="true">
              <rect width="36" height="36" rx="4" fill="#25251f" />
              <path d="M7.5 12h4a6 6 0 0 1 0 12h-4zm11 0h4a6 6 0 0 1 0 12h-4z" stroke="#f8f5ed" strokeWidth="1.45" />
              <path d="M28 25h3.5v3.5H28z" fill="#eb743f" />
            </svg>
            <span>Dean DiCarlo</span>
          </Link>
          <nav aria-label="Main">
            <Link href="/#work">Work</Link>
            <Link href="/observatory">Observatory</Link>
            <Link href="/about">About</Link>
            <a href="/dean-dicarlo-general.pdf">Resume <ArrowUpRight size={14} aria-hidden="true" /></a>
          </nav>
        </header>
        <main id="main" className="shell" tabIndex={-1}>{children}</main>
        <footer className="shell site-footer">
          <span className="label"><span className="signal" aria-hidden="true" /> Engineering portfolio</span>
          <span>Dean DiCarlo</span>
        </footer>
      </body>
    </html>
  );
}
