import type { NextConfig } from "next";

// Static export (out/): served by Cloudflare like barraprima-web. All data
// comes from the BarraPOS API in the browser.
const nextConfig: NextConfig = {
  output: "export",
  trailingSlash: true,
  images: { unoptimized: true },
};

export default nextConfig;
