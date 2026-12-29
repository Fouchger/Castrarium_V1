/**
 * @type {import('next').NextConfig}
 */
const nextConfig = {
  output: 'standalone',
  images: {
    unoptimized: true,
  },
  turbopack: {
    rules: {
      '*.svg': {
        loaders: ['@svgr/webpack'],
        as: '*.js',
      },
    },
  },
  // Web Push is not offered until it can be delivered (#697), but Seerr's
  // URLs for it still lead somewhere.
  async redirects() {
    // Radarr, Prowlarr, Lidarr and Readarr call the page /system/backup.
    const backup = {
      source: '/system/backup',
      destination: '/system/backups',
      permanent: false,
    };
    return [
      ['/settings/notifications', 'email'],
      ['/profile/settings/notifications', 'discord'],
      ['/users/:userId/settings/notifications', 'discord'],
    ]
      .map(([base, tab]) => ({
        source: `${base}/webpush`,
        destination: `${base}/${tab}`,
        permanent: false,
      }))
      .concat(backup);
  },
  // The Go server (cmd/server) reverse-proxies everything outside /api/v1/*
  // to this app, and /api/v1/* requests from the browser hit the Go server
  // directly (same origin, same port) — so no rewrites are needed here.
};

export default nextConfig;
