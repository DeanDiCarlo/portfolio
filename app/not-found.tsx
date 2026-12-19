import { ArrowRight } from "lucide-react";
import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Not found",
  robots: { index: false, follow: false },
};

export default function NotFound() {
  return (
    <section className="missing-page" aria-labelledby="missing-title">
      <div>
        <p className="label hero-label">404 / Engineering notebook</p>
        <h1 id="missing-title">Page not found<span>.</span></h1>
        <p>That page may have moved, or the link may be incomplete.</p>
        <div className="missing-links">
          <Link href="/#work" className="work-jump">Selected work <ArrowRight size={16} aria-hidden="true" /></Link>
          <Link href="/observatory">Project Observatory <ArrowRight size={15} aria-hidden="true" /></Link>
        </div>
      </div>
      <Image src="/observatory-mark.svg" width={600} height={300} alt="" />
    </section>
  );
}
