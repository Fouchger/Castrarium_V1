import { test, expect } from '@playwright/test';

// The Movies module — see the wiki's Movies page. Assumes at least one
// Root Folder is already registered (required before any page here is
// fully usable); the API suite's 06_movies.sh registers one at /data if
// none exists yet.
test.describe('Movies module', () => {
  const pages = [
    '/movies',
    '/movies/collections',
    '/movies/libraryimport',
    '/wanted',
    '/wanted/missing',
    '/wanted/cutoff-unmet',
    '/activity/queue',
    '/activity/history',
    '/calendar',
    '/settings/rootfolders',
  ];

  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
      await expect(page.locator('body')).not.toContainText('Application error');
    });
  }
});

// Radarr's Search Movie, Interactive Search and History buttons (#493, #494,
// #497), with no indexer configured.
test('movie page search and history buttons', async ({ page }) => {
  const api = page.request;
  await api.post('/api/v1/rootfolder', { data: { path: '/data' } });
  await api.post('/api/v1/movies', {
    data: { tmdbId: 10378, rootFolder: '/data' },
  });
  const movies = await (await api.get('/api/v1/movies')).json();
  const movie = movies.find((m: { tmdbId: number }) => m.tmdbId === 10378);
  test.skip(!movie, 'TMDb is not reachable, so no movie can be added');

  await page.goto(`/movies/${movie.id}`);

  await page.getByRole('button', { name: 'Search Movie' }).click();
  await expect(
    page.getByText('Completed search for 1 movies. 0 reports downloaded.')
  ).toBeVisible();

  await page.getByRole('button', { name: 'Interactive Search' }).click();
  await expect(page.getByRole('dialog')).toContainText('No results found');
  await page.getByRole('button', { name: 'Close' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);

  await page.getByRole('button', { name: 'History' }).click();
  await expect(page.getByRole('dialog')).toContainText('No history');
});
