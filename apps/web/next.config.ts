import type { NextConfig } from "next";

const dev = process.env.NODE_ENV !== "production";

function origin(value: string | undefined): string {
  try {
    return value ? new URL(value).origin : "";
  } catch {
    return "";
  }
}

// LiveKit signals over WebSocket and checks reachability over HTTP on the same host.
const livekit = origin(process.env.NEXT_PUBLIC_LIVEKIT_URL);
const livekitHttp = livekit.replace(/^ws/, "http");

// Error reports go to the Sentry host named in the DSN.
const sentry = origin(process.env.NEXT_PUBLIC_SENTRY_DSN);

// Paying for a plan opens Razorpay's checkout: its script, its frame, and the
// calls and images that frame's loader makes from this page.
const razorpay = {
  script: "https://checkout.razorpay.com",
  frame: "https://api.razorpay.com https://checkout.razorpay.com",
  connect: "https://api.razorpay.com https://lumberjack.razorpay.com",
  img: "https://*.razorpay.com",
};

// The browser may only talk to this site, Supabase Auth, our API, our relay, LiveKit, Sentry and Razorpay.
const connect = [
  "'self'",
  origin(process.env.NEXT_PUBLIC_SUPABASE_URL),
  origin(process.env.NEXT_PUBLIC_API_URL),
  // new URL("wss://host").origin keeps the wss scheme.
  origin(process.env.NEXT_PUBLIC_RELAY_URL),
  livekit,
  livekitHttp,
  sentry,
  razorpay.connect,
  dev ? "ws://localhost:* http://localhost:7880" : "",
]
  .filter(Boolean)
  .join(" ");

const csp = [
  "default-src 'self'",
  // Next.js needs inline bootstrap scripts; dev mode also needs eval.
  `script-src 'self' 'unsafe-inline'${dev ? " 'unsafe-eval'" : ""} ${razorpay.script}`,
  "style-src 'self' 'unsafe-inline'",
  `img-src 'self' data: ${razorpay.img}`,
  `frame-src ${razorpay.frame}`,
  "font-src 'self'",
  "media-src 'self' blob: mediastream:",
  `connect-src ${connect}`,
  "frame-ancestors 'none'",
  "form-action 'self'",
  "base-uri 'self'",
  "object-src 'none'",
].join("; ");

const nextConfig: NextConfig = {
  // The container image is built as a self-contained server (see Dockerfile).
  output: process.env.NEXT_OUTPUT === "standalone" ? "standalone" : undefined,
  cacheComponents: true,
  partialPrefetching: true,
  poweredByHeader: false,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "Content-Security-Policy", value: csp },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), geolocation=(), microphone=(self)" },
          { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" },
        ],
      },
    ];
  },
};

export default nextConfig;
