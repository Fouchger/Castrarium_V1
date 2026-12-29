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

// A browser names its origin on every write, and the app requires it (#583);
// Playwright's API client does not.
const sameOrigin = { origin: new URL(process.env.CASTRARIUM_BASE_URL!).origin };

// Radarr's Search Movie, Interactive Search and History buttons (#493, #494,
// #497), with no indexer configured.
test('movie page search and history buttons', async ({ page }) => {
  const api = page.request;
  await api.post('/api/v1/rootfolder', {
    headers: sameOrigin,
    data: { path: '/data' },
  });
  await api.post('/api/v1/movies', {
    headers: sameOrigin,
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

// Radarr's Edit and Delete buttons (#498, #499). Preview Rename needs a file,
// so without one it is disabled (#495).
test('movie page edit and delete dialogs', async ({ page }) => {
  const api = page.request;
  await api.post('/api/v1/rootfolder', {
    headers: sameOrigin,
    data: { path: '/data' },
  });
  await api.post('/api/v1/movies', {
    headers: sameOrigin,
    data: { tmdbId: 45745, rootFolder: '/data' },
  });
  const movies = await (await api.get('/api/v1/movies')).json();
  const movie = movies.find((m: { tmdbId: number }) => m.tmdbId === 45745);
  test.skip(!movie, 'TMDb is not reachable, so no movie can be added');

  await page.goto(`/movies/${movie.id}`);
  await expect(
    page.getByRole('button', { name: 'Preview Rename' })
  ).toBeDisabled({ timeout: 30000 });

  const dialog = page.getByRole('dialog');
  await page.getByRole('button', { name: 'Edit', exact: true }).click();
  await dialog.getByRole('button', { name: 'Root Folder' }).click();
  await expect(dialog).toContainText('Update Movie Path');
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await dialog.getByRole('button', { name: 'File Browser' }).click();
  await expect(dialog).toContainText('File Browser');
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await dialog.getByRole('combobox', { name: 'Path', exact: true }).fill('/data/moved');
  await dialog.getByRole('button', { name: 'Save' }).click();
  await expect(dialog).toContainText('Would you like to move the movie files');
  await dialog
    .getByRole('button', { name: 'No, I’ll Move the Files Myself' })
    .click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByText('/data/moved')).toBeVisible();

  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(dialog).toContainText('Delete Movie Folder');
  await dialog.getByText('Delete Movie Folder', { exact: true }).click();
  await expect(dialog).toContainText('/data/moved');
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page).toHaveURL(/\/movies$/);
});

test('collections page options and empty state', async ({ page }) => {
  await page.goto('/movies/collections');
  await page.getByRole('button', { name: 'Options', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('Collection Options');
  await expect(dialog).toContainText('Show Posters');
});
