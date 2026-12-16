import { readFileSync } from 'node:fs';
const { member } = JSON.parse(readFileSync('project.json', 'utf8'));
export default {
  ...(member ? { output: 'standalone' } : { output: 'export', trailingSlash: true }),
  poweredByHeader: false,
  devIndicators: false,
  experimental: { cpus: 2 },
  ...(member
    ? {
        async headers() {
          return ['/desk/:path*', '/api/:path*'].map((source) => ({
            source,
            headers: [
              { key: 'Cache-Control', value: 'private, no-store' },
              { key: 'X-Robots-Tag', value: 'noindex' },
            ],
          }));
        },
      }
    : {}),
};
