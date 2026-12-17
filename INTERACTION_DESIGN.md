# Interaction design

Phase 1 ships ordinary navigation and case studies with stable evidence links. Command, Ask, and model-assisted discovery are deferred stretch goals, not Phase 1 requirements. The [system design](SYSTEM_DESIGN.md) defines rollout and data boundaries for later work. A dialog, demo, or live service is never required to read the evidence.

```text
Read -> Command (Cmd/Ctrl+K) or Ask -> evidence in case study -> inline demo
     -> Inspect this request -> service on map <-> waterfall span
     -> related safe logs -> return to reading position
```

## Stretch: Command and Ask

- Use one non-obstructive native dialog with a visible **Search / Ask** entry and a labeled mobile button. Preserve ordinary navigation. On a project, suggest questions about that project and offer an explicit switch to search all projects. Keep the input when switching between Command and Ask.
- **Command** groups only currently available destinations and actions, such as pages, project sections, the resume, or switching to Ask. Selecting an item navigates or changes the dialog locally; it never starts a live run or performs a background action.
- **Ask v1** accepts a plain-language question and deterministically ranks reviewed local questions and aliases. Return a concise authored answer and a deep link to its evidence. If nothing matches well, say so and offer to search all projects or browse the site. This is not generated AI; do not collect, log, or persist queries.
- **Example:** “Did FinSight beat SPY?” The study did not establish outperformance: no tested portfolio was statistically distinguishable from SPY, and the LLM signal added no measurable lift over filing word statistics. The answer links to **Results** at `/projects/finsight#results`.
- **Optional later:** Go `POST /api/v1/ask` retrieves approved public passages. It may synthesize an answer with a model only after explicit provider, privacy, and spending approval. Validate citation IDs against retrieved passages; abstain or return the authored answer if citations are missing, invalid, or the provider fails. No private inputs, query retention, arbitrary tools, or unapproved spending.

## Later phases: Demo to Inspector

Put the demo beside the evidence it illustrates. Do not show a working demo or Inspector action until one is available. Label recorded, simulated, and live requests distinctly; live requires explicit opt-in. **Inspect this request** opens the right run, not a generic telemetry view. Selecting a service focuses its spans in the waterfall; selecting a span highlights its service and exposes related safe logs for that run. Provide a return action that restores the reading position and focus. On a timeout or provider failure, offer an explicitly labeled recording when one exists; leave the evidence readable either way.

## Stretch implementation order

1. **`content/projects/finsight.mdx`:** Use the existing `<h2 id="results">Results</h2>` anchor and check the proposed answer against the public report.
2. **`app/projects/[slug]/page.tsx`:** Preserve the anchor on the static detail route and normal links to the case study and its evidence.
3. **`lib/discovery.ts`:** Build a public-only DTO from reviewed destinations and Q&A at build time. Pass only curated fields to the browser, never raw MDX, parsed bodies, or private source notes. Only index routes and anchors that exist.
4. **`app/layout.tsx`, `components/DiscoveryDialog.tsx`, `app/globals.css`:** Pass the DTO to the client native dialog; derive the default scope from the active project route. Wire the visible entry and shortcut, then style both modes and the mobile button.
5. Extend the index to the other three case studies and two archive summaries. Archive entries link to their home-page summaries, not nonexistent detail routes.

Example public index contract (proposed, not implemented):

```ts
type PublicTarget = { label: string; href: `/${string}` };

type DiscoveryEntry =
  | { kind: "destination"; group: "Pages" | "Projects" | "Resources"; target: PublicTarget }
  | {
      kind: "answer";
      projectSlug: string;
      question: string;
      aliases: readonly string[];
      answer: string;
      sources: readonly PublicTarget[];
    };
```

### Acceptance checks

- Validate all targets against generated routes and rendered anchor IDs. Reject unavailable or unsafe destinations. Inspect the client payload for raw MDX, project bodies, or private material.
- Verify deterministic ranking, explicit no-match, project/global scope, and query preservation between modes. With JavaScript disabled, ordinary page and evidence links still work. Test offline or failed providers: local discovery stays usable, and later optional features show an honest fallback.
- Check keyboard open, initial focus, focus containment, Escape, and focus restoration. Do not capture the shortcut while typing in an editable field. Verify the mobile entry, responsive dialog, and keyboard or touch return from inspection.
- For implementation, run `npm run lint`, `npx tsc --noEmit`, and `npm run build`.

## Reference library

Borrow these interaction patterns, not UI, assets, or dependencies.

| References | Behavior to borrow |
| --- | --- |
| [Maxime Heckel](https://blog.maximeheckel.com/) | Command and Ask entry points beside reading; place inline demos next to the explanation. |
| [Grafana trace explorer](https://play.grafana.org/a/grafana-exploretraces-app/explore), [example investigation](https://grafana.com/docs/grafana/latest/visualizations/simplified-exploration/traces/get-started/example-investigation/) | Follow an error into its waterfall, select a span, and surface related logs in context. |
| [Structurizr example](https://docs.structurizr.com/example), [React Flow computing flows](https://reactflow.dev/examples/interaction/computing-flows) | Make service relationships navigable; link a node selection to its corresponding spans and back. |
| [Fly.io status](https://status.flyio.net/), [GitHub roadmap](https://github.com/github/roadmap) | Separate observed operational health from planned scope and milestone progress. |
| [Linear changelog](https://linear.app/changelog), [Fly.io infra log](https://fly.io/infra-log/) | Distinguish what a release changed from how an incident unfolded. |
| [Plausible dashboard](https://plausible.io/plausible.io), [CookieConsent playground](https://playground.cookieconsent.orestbida.com/) | Use aggregate views for the owner and clear consent preferences; keep voluntary introductions separate. |
