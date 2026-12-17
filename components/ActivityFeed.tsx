"use client";

import { useState } from "react";
import type { ObservatoryNote } from "@/lib/observatory";

type ProjectLabel = { slug: string; title: string };

const dateLabel = new Intl.DateTimeFormat("en-US", {
  day: "numeric", month: "short", year: "numeric", timeZone: "UTC",
});

export function ActivityFeed({ notes, projects }: { notes: ObservatoryNote[]; projects: ProjectLabel[] }) {
  const [project, setProject] = useState("");
  const [category, setCategory] = useState("");
  const labels = new Map(projects.map(({ slug, title }) => [slug, title]));
  const usedProjects = new Set(notes.map(({ slug }) => slug));
  const categories = [...new Set(notes.map((note) => note.category))].sort();
  const matches = notes.filter((note) => (!project || note.slug === project) && (!category || note.category === category));

  return (
    <>
      <div className="log-filters">
        <div>
          <label className="label" htmlFor="log-project">Project</label>
          <select id="log-project" value={project} onChange={(event) => setProject(event.target.value)}>
            <option value="">All projects</option>
            {projects.filter(({ slug }) => usedProjects.has(slug)).map(({ slug, title }) => (
              <option key={slug} value={slug}>{title}</option>
            ))}
          </select>
        </div>
        <div>
          <label className="label" htmlFor="log-category">Category</label>
          <select id="log-category" value={category} onChange={(event) => setCategory(event.target.value)}>
            <option value="">All categories</option>
            {categories.map((value) => <option key={value}>{value}</option>)}
          </select>
        </div>
        <button type="button" onClick={() => { setProject(""); setCategory(""); }}>Reset filters</button>
      </div>
      <p className="label feed-count" role="status">{matches.length} {matches.length === 1 ? "note" : "notes"}</p>
      {matches.length ? (
        <ol className="engineering-notes">
          {matches.map(({ slug, date, category, title, detail }) => (
            <li key={`${slug}/${date}/${title}`}>
              <time className="label" dateTime={date}>{dateLabel.format(new Date(date))}</time>
              <div>
                <p className="label">{labels.get(slug)} / {category}</p>
                <h3>{title}</h3>
                <p>{detail}</p>
              </div>
            </li>
          ))}
        </ol>
      ) : <p className="feed-empty">No notes match these filters.</p>}
    </>
  );
}
