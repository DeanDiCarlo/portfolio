import type { NextConfig } from "next";
import { origin } from "./lib/site";

const noIndex = { key: "X-Robots-Tag", value: "noindex, nofollow" };
const policy = "base-uri 'none'; frame-ancestors 'none'; form-action 'self'";

const config: NextConfig = {
  poweredByHeader: false,
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
          { key: "Content-Security-Policy", value: `${policy}; object-src 'none'` },
          { key: "X-Frame-Options", value: "DENY" },
          ...(!origin ? [noIndex] : []),
        ],
      },
      { source: "/dean-dicarlo-general.pdf", headers: [noIndex, { key: "Content-Security-Policy", value: policy }] },
      { source: "/api/:path*", headers: [noIndex] },
    ];
  },
};

export default config;
