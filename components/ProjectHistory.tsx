"use client";

import { useCallback, useEffect, useId, useRef, useState } from "react";
import type { RefObject, SyntheticEvent } from "react";
import type { HistoryEntry, SnapshotSummary } from "@/lib/project-history";

type HistoryState = { status: "idle" | "loading" | "unavailable" } |
  { status: "available"; entries: HistoryEntry[]; differs: boolean };

const batchSize = 5;
const importTime = new Intl.DateTimeFormat("en-US", {
  timeZone: "UTC", year: "numeric", month: "short", day: "numeric",
  hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23",
});

function cancelRequest(ref: RefObject<AbortController | null>) {
  const pending = ref.current;
  ref.current = null;
  pending?.abort();
}

export function ProjectHistory({ title, slug, current }: { title: string; slug: string; current: SnapshotSummary }) {
  const [state, setState] = useState<HistoryState>({ status: "idle" });
  const [visible, setVisible] = useState(batchSize);
  const pending = useRef<AbortController | null>(null);
  const details = useRef<HTMLDetailsElement>(null);
  const observedOpen = useRef(false);
  const list = useRef<HTMLOListElement>(null);
  const summary = useRef<HTMLElement>(null);
  const listId = useId();

  const load = useCallback(async () => {
    cancelRequest(pending);
    const controller = new AbortController();
    pending.current = controller;
    setVisible(batchSize);
    setState({ status: "loading" });

    const signal = controller.signal;
    function finish(next: HistoryState) {
      if (pending.current !== controller) return;
      cancelRequest(pending);
      setState(next);
    }
    const unavailable = () => finish({ status: "unavailable" });
    const timer = window.setTimeout(unavailable, 3500);
    try {
      const [parser, res] = await Promise.all([
        import("@/lib/project-history"),
        fetch(`/api/observatory/${slug}/history`, { cache: "no-store", credentials: "omit", redirect: "error", signal }),
      ]);
      const parsed = res.status === 200 && parser.isJSON(res) ? parser.parseHistory(await res.json(), slug) : null;
      if (parsed?.status === "available") {
        const [latest] = parsed.history;
        finish({ status: "available", entries: parsed.history, differs: !!latest && parser.differsFromSnapshot(latest, current) });
      } else {
        unavailable();
      }
    } catch {
      unavailable();
    } finally {
      window.clearTimeout(timer);
    }
  }, [current, slug]);

  useEffect(() => {
    const node = details.current;
    const frame = node?.open ? window.requestAnimationFrame(() => {
      if (!node.open || observedOpen.current) return;
      observedOpen.current = true;
      void load();
    }) : null;
    return () => {
      if (frame !== null) window.cancelAnimationFrame(frame);
      observedOpen.current = false;
      cancelRequest(pending);
    };
  }, [load]);

  function toggle(event: SyntheticEvent<HTMLDetailsElement>) {
    const open = event.currentTarget.open;
    if (open === observedOpen.current) return;
    observedOpen.current = open;
    if (open) void load();
    else {
      cancelRequest(pending);
      setState({ status: "idle" });
    }
  }

  function showMore() {
    setVisible(visible + batchSize);
    requestAnimationFrame(() => (list.current?.children.item(visible) as HTMLElement | null)?.focus());
  }

  let statusText = "";
  if (state.status === "loading") statusText = "Loading import history…";
  if (state.status === "unavailable") statusText = "Import history is unavailable. The project snapshot is still shown above.";
  if (state.status === "available") {
    const count = state.entries.length;
    statusText = !count ? "No imports recorded for this project."
      : visible < count ? `Showing ${visible} of ${count} imports.`
        : `${count} ${count === 1 ? "import" : "imports"}.`;
  }

  return (
    <details ref={details} className="progress-details import-history" onToggle={toggle}>
      <summary ref={summary} aria-label={`Import history for ${title}`}>Import history</summary>
      <noscript><p>Import history needs JavaScript. The project snapshot is shown above.</p></noscript>
      <p role="status">{statusText}</p>
      {state.status === "unavailable" && (
        <button type="button" onClick={() => { summary.current?.focus(); void load(); }}>Try again</button>
      )}
      {state.status === "available" && state.entries.length > 0 && (
        <>
          {state.differs && <p><strong>Latest import differs from the snapshot above.</strong></p>}
          <ol id={listId} ref={list} className="milestone-list">
            {state.entries.slice(0, visible).map((entry) => (
              <li key={entry.sourceRevision} tabIndex={-1}>
                <p className="label import-history-meta">
                  Imported <time dateTime={entry.importedAt}>{importTime.format(new Date(entry.importedAt))} UTC</time>
                  {" / "}<code>{entry.sourceRevision.slice(0, 7)}</code>
                </p>
                <p>
                  {entry.stage} / {entry.scopeVersion === null ? "No scope" : `Scope v${entry.scopeVersion}`}
                  {" / "}{entry.completion === null ? "Not scored" : `${entry.completion}%`}
                  {entry.frozen && " / Frozen"}
                </p>
              </li>
            ))}
          </ol>
          {visible < state.entries.length && (
            <button type="button" aria-controls={listId} onClick={showMore}>Show more</button>
          )}
        </>
      )}
    </details>
  );
}
