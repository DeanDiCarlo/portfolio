import { ArrowDown, ArrowUpRight, Github, Linkedin, Mail } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { ArchiveLinks } from "@/components/ArchiveLinks";
import { ProjectSummary } from "@/components/ProjectSummary";
import { StageBadge } from "@/components/StageBadge";
import { WaveEngraving } from "@/components/WaveEngraving";
import { observatory } from "@/lib/observatory";
import { getProjects } from "@/lib/projects";
import { pageMetadata } from "@/lib/site";

export const metadata = pageMetadata(
  "/",
  "Dean DiCarlo · Engineering Portfolio",
  "Dean DiCarlo’s engineering portfolio. Case studies in AI engineering, deployment, and verification.",
);

const contacts = [
  { label: "GitHub", href: "https://github.com/DeanDiCarlo", Icon: Github },
  { label: "LinkedIn", href: "https://www.linkedin.com/in/dean-dicarlo-ii/", Icon: Linkedin },
  { label: "Email", href: "mailto:deandicarlo04@gmail.com", Icon: Mail },
];

export default function HomePage() {
  const projects = getProjects();
  const studies = projects.filter(({ stage, body }) => stage !== "Discovery" && body.trim());
  const discovery = projects.filter(({ stage, body }) => stage === "Discovery" && body.trim());
  const archive = projects.filter(({ body }) => !body.trim());

  return (
    <>
      <section className="hero" aria-labelledby="home-title">
        <div className="hero-intro">
          <p className="label hero-label"><span className="signal" aria-hidden="true" /> AI &amp; platform engineering</p>
          <h1 id="home-title">Dean DiCarlo<span>.</span></h1>
          <p className="hero-thesis">I build AI workflows and test them against simpler alternatives.</p>
          <p className="hero-copy">I’m a platform engineering intern at Future Secure AI and a computer science senior at Miami University.</p>
          <div className="hero-actions">
            <a className="work-jump" href="#work">Selected work <ArrowDown size={16} aria-hidden="true" /></a>
            <ul className="contact-links">
              {contacts.map(({ label, href, Icon }) => (
                <li key={label}><a href={href}><Icon size={16} strokeWidth={1.65} aria-hidden="true" />{label}</a></li>
              ))}
            </ul>
          </div>
        </div>
        <figure className="portrait-plate">
          <Image className="coast-lines" src="/portrait-coast.svg" width={540} height={400} alt="" unoptimized />
          <Image className="portrait-photo" src="/personal/dean.webp" width={768} height={809} alt="Dean DiCarlo" preload unoptimized />
          <figcaption><Link href="/about">About me <ArrowUpRight size={14} aria-hidden="true" /></Link></figcaption>
        </figure>
      </section>

      <section id="work" className="index-section" aria-labelledby="work-title">
        <div className="section-heading">
          <h2 id="work-title">Selected work</h2>
          <p className="label section-index">01 / Case studies</p>
        </div>
        <ol className="project-list study-spread">
          {studies.map((project) => <ProjectSummary key={project.slug} project={project} />)}
        </ol>
        <Link href="/observatory" className="observatory-callout">
          <Image src="/observatory-mark.svg" width={100} height={50} alt="" />
          <span className="callout-copy">
            <span className="callout-title">Project Observatory</span>
            <span className="callout-note">{observatory.projects.length} projects · {observatory.activity.length} engineering notes</span>
          </span>
          <ArrowUpRight size={18} aria-hidden="true" />
        </Link>
      </section>

      <section className="index-section secondary" aria-labelledby="progress-title">
        <div className="section-heading">
          <h2 id="progress-title">Work in progress</h2>
          <p className="label section-index">02 / Field notes</p>
        </div>
        <ol className="project-list" start={studies.length + 1}>
          {discovery.map((project) => <ProjectSummary key={project.slug} project={project} />)}
        </ol>
      </section>

      <section className="index-section secondary" aria-labelledby="experience-title">
        <div className="section-heading">
          <h2 id="experience-title">Experience</h2>
          <p className="label section-index">03 / In practice</p>
        </div>
        <div className="experience-grid">
          <div>
            <p className="label">May 2026 to present</p>
            <h3>Future Secure AI</h3>
            <p className="role">Platform Engineer Intern</p>
            <ul>
              <li>Built a workflow with the Claude SDK and Temporal that turned employee walkthrough videos into use-case charters and business requirements.</li>
              <li>Built a collaborative editor where users could revise text directly or regenerate individual sections from written feedback.</li>
              <li>Instrumented model calls, tool calls, HTTP requests, and workflow runs with Prometheus metrics and Grafana Tempo traces.</li>
              <li>Developed a proof of concept that helped shape the technical foundation of a new company initiative.</li>
            </ul>
          </div>
          <div>
            <p className="label">Aug 2026 to present</p>
            <h3>1902 Consulting</h3>
            <p className="role">Technology &amp; Strategy Consultant</p>
            <p>I serve as a technical lead on a student consulting team, turning stakeholder interviews into recommendations and prototypes.</p>
            <Link href="/about">More about my work and education <ArrowUpRight size={14} aria-hidden="true" /></Link>
          </div>
        </div>
      </section>

      <section className="index-section secondary" aria-labelledby="archive-title">
        <div className="section-heading">
          <h2 id="archive-title">Archive</h2>
          <p className="label section-index">04 / Earlier work</p>
        </div>
        <ul className="archive-list">
          {archive.map((project) => (
            <li key={project.slug}>
              <span className="label row-number" aria-hidden="true">{String(project.order).padStart(2, "0")}</span>
              <div className="project-summary-heading"><h3>{project.title}</h3><StageBadge stage={project.stage} /></div>
              <div className="archive-copy">
                <p>{project.summary}</p>
                <ArchiveLinks project={project} />
              </div>
            </li>
          ))}
        </ul>
      </section>

      <aside className="coast-note">
        <div>
          <p className="label">Huntington Beach / California</p>
          <h2>Back to the coast.</h2>
          <Link href="/about">Life outside work <ArrowUpRight size={14} aria-hidden="true" /></Link>
        </div>
        <WaveEngraving />
      </aside>
    </>
  );
}
