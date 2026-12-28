import { test, expect } from '@playwright/test';

// Behaviour checks for the frontend defects in #292.

test.describe('phone', () => {
  test.use({ viewport: { width: 375, height: 812 } });

  test('the sidebar, with every page, can be opened', async ({ page }) => {
    await page.goto('/');
    await page.getByRole('button', { name: 'Open sidebar' }).click();
    // Blocklist is inside a group that starts collapsed (#324).
    await page.getByRole('button', { name: 'Discover & Request' }).first().click();
    await expect(page.getByRole('link', { name: 'Blocklist' }).first()).toBeVisible();
  });
});

test.describe('east of UTC', () => {
  test.use({ timezoneId: 'Pacific/Auckland' });

  test('the calendar shows an event on its own day', async ({ page }) => {
    const now = new Date();
    const date = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-15`;
    await page.route('**/api/v1/calendar', (route) =>
      route.fulfill({
        json: [{ movieId: 1, title: 'Mid-month film', type: 'digital', date, hasFile: false }],
      })
    );
    await page.goto('/calendar');
    const event = page.getByText('Mid-month film');
    await expect(event).toBeVisible();
    // The day cell's text starts with its day number.
    const cell = event.locator('xpath=ancestor::div[contains(@class,"min-h-[6rem]")]');
    await expect(cell).toHaveText(/^15\D/);
  });
});

test('removing a library movie asks first', async ({ page }) => {
  const deletes: unknown[] = [];
  const movie = {
    id: 7,
    tmdbId: 1,
    title: 'Keep Me',
    year: 2000,
    monitored: true,
    hasFile: false,
    qualityProfileId: 1,
    qualityProfile: 'Any',
    rootFolder: '/data/movies',
    path: '/data/movies/Keep Me (2000)',
    status: 'released',
    minimumAvailability: 'released',
    genres: [],
    keywords: [],
    tags: [],
    sizeOnDisk: 0,
  };
  await page.route('**/api/v1/movies', (route) =>
    route.fulfill({ json: [movie] })
  );
  await page.route('**/api/v1/movies/editor', (route) => {
    deletes.push(route.request().postDataJSON());
    return route.fulfill({ status: 204 });
  });
  await page.goto('/movies');

  // Radarr's flow: delete is reached from Edit, and then asks.
  const askToDelete = async () => {
    await page.getByRole('img', { name: 'Keep Me' }).hover();
    await page.getByTitle('Edit Movie').click();
    await expect(page.getByTestId('modal-title')).toHaveText('Edit - Keep Me');
    await page.getByRole('button', { name: 'Delete', exact: true }).click();
    await expect(page.getByTestId('modal-title')).toHaveText(
      'Delete - Keep Me'
    );
  };

  await askToDelete();
  await expect(page.getByText(movie.path, { exact: true })).toBeVisible();
  expect(deletes).toHaveLength(0);
  await page.getByTestId('modal-cancel-button').click();
  await expect(page.getByTestId('modal-title')).toHaveCount(0);
  expect(deletes).toHaveLength(0);

  // Confirming removes that one movie and leaves its files.
  await askToDelete();
  await page.getByTestId('modal-ok-button').click();
  await expect
    .poll(() => deletes)
    .toEqual([
      { movieIds: [7], deleteFiles: false, addImportExclusion: false },
    ]);
});

test('a saved light theme is applied before the app loads', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('theme', 'light'));
  await page.route('**/_next/**/*.js', (route) => route.abort());
  await page.goto('/');
  await expect(page.locator('html')).not.toHaveClass(/\bdark\b/);
});

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('the password reset pages exist', async ({ page }) => {
    await page.goto('/resetpassword');
    await page.getByLabel('Email Address').fill('nobody@example.test');
    await page.getByRole('button', { name: 'Email Reset Link' }).click();
    await expect(page.getByText('If that address matches an account')).toBeVisible();

    await page.goto('/resetpassword/not-a-real-token');
    await expect(page.getByLabel('Confirm Password')).toBeVisible();
  });
});

// These screens open a Modal; without a Transition around it the page crashed.
for (const [path, button] of [['/movies', 'Add Movie'], ['/series', 'Add Series']]) {
  test(`${path}: ${button} opens`, async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (error) => errors.push(error.message));
    await page.goto(path);
    await page.getByRole('button', { name: button }).click();
    await expect(page.getByTestId('modal-title').first()).toBeVisible();
    expect(errors).toEqual([]);
  });
}

test('the calendar has one menu entry, media colours and status lights', async ({ page }) => {
  const now = new Date();
  const date = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-15`;
  await page.route('**/api/v1/calendar', (route) =>
    route.fulfill({
      json: [
        { movieId: 1, title: 'Held film', type: 'digital', date, hasFile: true, status: 'downloaded' },
        { movieId: 2, title: 'Lost film', type: 'theatrical', date, hasFile: false, status: 'missing' },
        { episodeId: 3, title: 'Busy show', type: 'episode', date, hasFile: false, status: 'downloading' },
        { episodeId: 4, title: 'Later show', type: 'episode', date, hasFile: false },
      ],
    })
  );
  await page.goto('/calendar');
  await expect(page.locator('nav a[href="/calendar"]:visible')).toHaveCount(1);

  const item = (title: string) => page.locator(`[data-media][title^="${title}"]`);
  await expect(item('Held film')).toHaveAttribute('data-media', 'movie');
  await expect(item('Held film').getByRole('img', { name: 'Downloaded' })).toBeVisible();
  await expect(item('Lost film').getByRole('img', { name: 'Missing' })).toBeVisible();
  await expect(item('Busy show')).toHaveAttribute('data-media', 'series');
  await expect(item('Busy show').getByRole('img', { name: 'Downloading' })).toBeVisible();
  await expect(item('Later show').getByRole('img')).toHaveCount(0);
  await expect(page.getByRole('list', { name: 'Legend' })).toContainText('Downloading');
});
