import { test, expect } from '@playwright/test';

// Smoke check for every static route in web/src/pages: it renders for an
// admin without bouncing to /login or /setup and without a Next.js error.
const pages = [
  '/', '/search?query=movie', '/requests', '/blocklist', '/users', '/users/1', '/profile',
  '/discover/movies', '/discover/movies/genres', '/discover/tv', '/discover/tv/genres',
  '/discover/trending', '/discover/watchlist',
  '/movie/10378', '/movie/10378/cast', '/movie/10378/crew', '/tv/1399', '/person/287', '/collection/10',
  '/movies', '/movies/collections', '/movies/libraryimport', '/series', '/series/libraryimport',
  '/wanted', '/wanted/missing', '/wanted/cutoff-unmet', '/wanted/episodes-missing',
  '/wanted/episodes-cutoff-unmet', '/calendar', '/activity/queue', '/activity/history',
  '/indexers', '/indexers/search', '/indexers/history',
  '/downloaders/gluetun', '/downloaders/qbittorrent', '/downloaders/dockerhub',
  '/settings/main', '/settings/users', '/settings/ui', '/settings/plex', '/settings/metadata', '/settings/docker',
  '/settings/external-folders', '/settings/rootfolders', '/settings/profiles', '/settings/mediamanagement', '/settings/connect', '/settings/jobs', '/settings/logs',
  '/settings/about', '/system/backups', '/system/backup',
  ...['discord', 'email', 'gotify', 'ntfy', 'pushbullet', 'pushover', 'slack', 'telegram', 'webhook',
    'webpush'].map((c) => `/settings/notifications/${c}`),
  ...['main', 'password', 'permissions', 'linked-accounts', 'notifications/discord',
    'notifications/pushbullet', 'notifications/pushover', 'notifications/email',
    'notifications/telegram', 'notifications/webpush'].map((p) => `/profile/settings/${p}`),
  ...['discord', 'email', 'pushbullet', 'pushover', 'telegram', 'webpush']
    .map((c) => `/users/1/settings/notifications/${c}`),
];

for (const path of pages) {
  test(`${path} renders`, async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (error) => errors.push(error.message));

    const response = await page.goto(path);
    expect(response?.status()).toBeLessThan(400);
    await page.waitForLoadState('networkidle');

    await expect(page).not.toHaveURL(/\/(login|setup)(\?|$)/);
    await expect(page.locator('body')).not.toContainText('Application error');
    expect(errors).toEqual([]);
  });
}
