import { ArrowUpRight } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { pageMetadata } from "@/lib/site";

export const metadata = pageMetadata(
  "/about",
  "About",
  "Dean DiCarlo’s background, education, and approach to engineering verification.",
);

const lifeNotes = [
  { date: "Home / Huntington Beach", title: "Southern California", detail: "I’m a former Huntington Beach Oiler." },
  { date: "College / Oxford, Ohio", title: "Miami University", detail: "I study computer science and minor in entrepreneurship." },
  { date: "May 2026", title: "Future Secure AI", detail: "I started building tools that turn employee walkthroughs into business requirements." },
  { date: "August 2026", title: "1902 Consulting", detail: "I joined a student consulting team as a technology and strategy consultant." },
  { date: "Expected May 2027", title: "Graduation", detail: "B.S.E. in Computer Science at Miami University." },
];

const photos = [
  { src: "/personal/bicycle.webp", alt: "Dean on a black cruiser bike beneath palm trees", caption: "01 / Two wheels" },
  { src: "/personal/water.webp", alt: "Dean in a life jacket with the city skyline across the water", caption: "02 / On the water" },
  { src: "/personal/hockey.webp", alt: "Dean beside the Stanley Cup at the Hockey Hall of Fame", caption: "03 / Stanley Cup" },
  { src: "/personal/shoreline.webp", alt: "A dog on the beach", caption: "04 / Shoreline" },
];

export default function AboutPage() {
  return (
    <article className="reading-page">
      <header className="reading-header">
        <p className="label hero-label"><span className="signal" aria-hidden="true" /> About / Engineering portfolio</p>
        <h1>About me<span>.</span></h1>
        <p className="lead">I’m Dean DiCarlo, a platform engineering intern at Future Secure AI and a computer science senior at Miami University.</p>
      </header>
      <section className="life-notes" aria-labelledby="life-title">
        <h2 id="life-title">Along the way</h2>
        <div className="life-layout">
          <ol className="life-timeline" role="list">
            {lifeNotes.map(({ date, title, detail }) => (
              <li key={title}>
                <p className="label">{date}</p>
                <h3>{title}</h3>
                <p>{detail}</p>
              </li>
            ))}
          </ol>
          <div className="photo-journal">
            {photos.map(({ src, alt, caption }) => (
              <figure key={caption}>
                <Image src={src} width={600} height={800} alt={alt} unoptimized />
                <figcaption className="label">{caption}</figcaption>
              </figure>
            ))}
          </div>
        </div>
      </section>
      <div className="prose">
        <h2>How I work</h2>
        <p>I want to know which part of a system earns its complexity. Before I add a model or replace a workflow, I try to identify what the simpler version already does and what would count as an improvement.</p>
        <p>For <Link href="/projects/finsight">FinSight</Link>, my teammate and I compared an LLM reading of SEC filings against a baseline that counted words. After exploring 100 companies, we fixed one comparison and ran it on 425 companies we hadn’t read. The model’s score added no measurable lift. That result mattered more than getting the demo to produce a plausible stock ranking.</p>
        <p>At Future Secure AI, I worked on both sides of a document workflow: the editor people used to revise individual sections and the traces I used to follow a request across model and tool calls. With 1902 Consulting, I turn stakeholder interviews into recommendations and prototypes, including a local student-support demo for TEACh Cincinnati.</p>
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
