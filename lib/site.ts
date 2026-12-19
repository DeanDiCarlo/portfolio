import type { Metadata } from "next";

const originError = "SITE_ORIGIN must be a canonical HTTPS origin without a path or a preview hostname";

export function siteOrigin(value: string | undefined, environment: string | undefined) {
  if (!value || (environment && environment !== "production")) return null;
  if (!URL.canParse(value)) throw new Error(originError);
  const url = new URL(value);
  if (
    url.protocol !== "https:" || ![url.origin, `${url.origin}/`].includes(value) || url.port ||
    !url.hostname.includes(".") || url.hostname.length > 253 ||
    url.hostname.split(".").some((label) => !/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label)) ||
    (url.hostname.endsWith(".vercel.app") && url.hostname !== "deandicarlo.vercel.app") ||
    url.hostname.endsWith(".localhost") || /^\d+\.\d+\.\d+\.\d+$/.test(url.hostname)
  ) {
    throw new Error(originError);
  }
  return url.origin;
}

export const origin = siteOrigin(process.env.SITE_ORIGIN, process.env.VERCEL_ENV);

export function pageMetadata(path: string, title: string, description: string): Metadata {
  const metadata: Metadata = { title: path === "/" ? { absolute: title } : title, description };
  if (!origin) return { ...metadata, robots: { index: false, follow: false } };
  const url = new URL(path, origin);
  const image = {
    url: new URL("/notebook.png", origin),
    width: 1200,
    height: 630,
    alt: "Dean DiCarlo, engineering notebook. An observatory above Pacific waves.",
  };
  const socialTitle = path === "/" ? title : `${title} · Dean DiCarlo`;
  return {
    ...metadata,
    alternates: { canonical: url },
    openGraph: { type: "website", siteName: "Dean DiCarlo", title: socialTitle, description, url, images: [image] },
    twitter: { card: "summary_large_image", title: socialTitle, description, images: [image] },
  };
}
