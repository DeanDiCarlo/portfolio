import type { ReactNode } from "react";

export function Decision({ number, title, children }: { number: string; title: string; children: ReactNode }) {
  return (
    <section className="decision">
      <p className="label">Decision {number}</p>
      <h3>{title}</h3>
      {children}
    </section>
  );
}
