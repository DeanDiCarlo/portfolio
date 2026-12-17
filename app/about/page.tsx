import type { Metadata } from "next";
import { ArrowUpRight } from "lucide-react";
import Link from "next/link";

export const metadata: Metadata = {
  title: "About",
  description: "Dean DiCarlo’s background, education, and approach to engineering verification.",
};

export default function AboutPage() {
  return (
    <article className="reading-page">
      <header className="reading-header">
        <p className="label hero-label"><span className="signal" aria-hidden="true" /> About / Engineering portfolio</p>
        <h1>About me<span>.</span></h1>
        <p className="lead">I’m Dean DiCarlo, a platform engineering intern at Future Secure AI and a computer science senior at Miami University.</p>
      </header>
      <div className="prose">
        <h2>How I work</h2>
        <p>I want to know which part of a system earns its complexity. Before I add a model or replace a workflow, I try to identify what the simpler version already does and what would count as an improvement.</p>
        <p>For <Link href="/projects/finsight">FinSight</Link>, my teammate and I compared an LLM reading of SEC filings against a baseline that counted words. After exploring 100 companies, we fixed one comparison and ran it on 425 companies we hadn’t read. The model’s score added no measurable lift. That result mattered more than getting the demo to produce a plausible stock ranking.</p>
        <p>At Future Secure AI, I work on document workflows and the instrumentation that makes them easier to debug. With 1902 Consulting, I turn stakeholder interviews into recommendations and prototypes, including a local student-support demo for TEACh Cincinnati.</p>
        <h2>Education</h2>
        <dl className="fact-list">
          <div><dt>Miami University</dt><dd>B.S.E. in Computer Science, minor in Entrepreneurship. Expected May 2027.</dd></div>
          <div><dt>Credentials</dt><dd>CompTIA Security+ and Anthropic Model Context Protocol: Advanced Topics.</dd></div>
        </dl>
        <p><a href="/dean-dicarlo-general.pdf">View my resume (PDF) <ArrowUpRight size={15} aria-hidden="true" /></a></p>
      </div>
    </article>
  );
}
