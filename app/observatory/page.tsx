import { ArrowDown, CircleCheck, CircleDashed, Snowflake } from "lucide-react";
import Image from "next/image";
import { ActivityFeed } from "@/components/ActivityFeed";
import { ObservatoryRecord } from "@/components/ObservatoryRecord";
import { observatory } from "@/lib/observatory";
import { apiPort } from "@/lib/project-history";
import { getProjects } from "@/lib/projects";
import { pageMetadata } from "@/lib/site";

export const metadata = pageMetadata(
  "/observatory",
  "Project Observatory",
  "Project stages, milestone evidence, and a curated engineering log.",
);

const methodology = [
  { question: "Why do scopes have versions?", answer: "A new version records a change to the goal or its milestone weights. The reason is shown with the scope, so a changed estimate does not necessarily mean work was gained or lost. Scope versions are separate from software releases." },
  { question: "What does frozen mean?", answer: "Archived and discontinued projects retain their last documented scope. Any unfinished weight reflects the original goal, not current plans or a list of missing features." },
  { question: "Does 100% mean deployed?", answer: "No. It means the documented scope is complete. FinSight completed a research study, not a deployment. Project stage and evidence tell you what was delivered." },
  { question: "How is the log different from import history?", answer: "The log is a curated record of decisions, findings, and releases, dated in UTC. Optional local import history reports when a saved snapshot was loaded and its source revision, not when the work happened. It only loads when opened and never replaces the current snapshot." },
];

export default function ObservatoryPage() {
  const projects = new Map(getProjects().map((project) => [project.slug, project]));
  const showHistory = apiPort(process.env.OBSERVATORY_API_PORT) !== null;
  if (process.env.OBSERVATORY_API_PORT && !showHistory) {
    console.warn("Import history disabled: OBSERVATORY_API_PORT must be a valid port allowed by Node Fetch. Try 8081.");
  }
  const groups = [
    { key: "open", title: "Open scopes", Icon: CircleDashed, entries: observatory.projects.filter((p) => !p.frozen && p.completion !== 100) },
    { key: "complete", title: "Completed", Icon: CircleCheck, entries: observatory.projects.filter((p) => !p.frozen && p.completion === 100) },
    { key: "frozen", title: "Frozen", Icon: Snowflake, entries: observatory.projects.filter((p) => p.frozen) },
  ];
  return (
    <>
      <header className="observatory-hero">
        <div>
          <p className="label hero-label"><span className="signal" aria-hidden="true" /> Project notebook / 02</p>
          <h1>Project<br />Observatory<span>.</span></h1>
          <p>What’s finished, what’s still open, and the evidence behind each estimate.</p>
          <nav aria-label="On this page" className="observatory-jumps">
            <a href="#scope">Project index <ArrowDown size={14} aria-hidden="true" /></a>
            <a href="#log">Engineering log <ArrowDown size={14} aria-hidden="true" /></a>
            <a href="#methodology">Methodology <ArrowDown size={14} aria-hidden="true" /></a>
          </nav>
        </div>
        <Image src="/observatory-mark.svg" width={600} height={300} alt="An Art Deco observatory above Pacific swells" />
      </header>

      <dl className="observatory-ribbon">
        <div><dt className="label">Projects tracked</dt><dd>{observatory.projects.length}</dd></div>
        {groups.map(({ key, title, entries }) => (
          <div key={key} data-scope={key}><dt className="label">{title}</dt><dd>{entries.length}</dd></div>
        ))}
      </dl>

      <section id="scope" className="index-section" aria-labelledby="scope-title">
        <div className="section-heading">
          <h2 id="scope-title">Project index</h2>
          <p className="label section-index">01 / {observatory.projects.length} entries</p>
        </div>
        <p className="section-note">Percentages estimate progress against weighted scope. They do not measure uptime or adoption.</p>
        {groups.map(({ key, title, Icon, entries }) => entries.length > 0 && (
          <section className="scope-group" data-scope={key} key={key} aria-labelledby={`group-${key}`}>
            <h3 id={`group-${key}`}><Icon size={19} aria-hidden="true" />{title}</h3>
            <ol className="scope-ledger" role="list">
              {entries.map((entry) => (
                <ObservatoryRecord key={entry.slug} entry={entry} project={projects.get(entry.slug)} showHistory={showHistory} />
              ))}
            </ol>
          </section>
        ))}
      </section>

      <section id="log" className="index-section secondary" aria-labelledby="log-title">
        <div className="section-heading">
          <h2 id="log-title">Engineering log</h2>
          <p className="label section-index">02 / Dated notes</p>
        </div>
        <p className="section-note">Selected decisions, findings, and releases with a note on why each mattered.
          {observatory.asOf && <> Latest note: <time dateTime={observatory.asOf}>{observatory.asOf}</time>.</>}
        </p>
        <ActivityFeed notes={observatory.activity} projects={observatory.projects.map(({ slug, title }) => ({ slug, title }))} />
      </section>

      <section id="methodology" className="index-section secondary" aria-labelledby="methodology-title">
        <div className="section-heading">
          <h2 id="methodology-title">Methodology</h2>
          <p className="label section-index">03 / How to read this</p>
        </div>
        <p className="section-note">Each reviewed scope divides 100 points among milestones. Only completed milestones add their weight to the estimate. If a scope hasn’t been reviewed, it has no score rather than 0%.</p>
        <div className="methodology-list">
          {methodology.map(({ question, answer }) => (
            <details key={question}>
              <summary>{question}<span className="scope-toggle" aria-hidden="true" /></summary>
              <p>{answer}</p>
            </details>
          ))}
        </div>
      </section>
    </>
  );
}
