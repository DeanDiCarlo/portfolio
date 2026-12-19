import type { ReactNode } from "react";

export function Decision({ number, title, children, proposed }: { number: string; title: string; children: ReactNode; proposed?: boolean }) {
  return (
    <section className="decision" id={`decision-${number}`}>
      <p className="label">{proposed ? "Proposal" : "Decision"} {number}</p>
      <div>
        <h3>{title}</h3>
        {children}
      </div>
    </section>
  );
}
