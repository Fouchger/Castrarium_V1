import { test, expect } from '@playwright/test';

test.describe('Indexers', () => {
  const pages = [
    '/indexers',
    '/indexers/stats',
    '/indexers/search',
    '/indexers/history',
  ];
  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
    });
  }

  // Adds, inspects, edits, bulk-deletes: the controls Prowlarr's page has.
  test('add, info, edit, options and delete an indexer', async ({ page }) => {
    const name = `uitest-${Date.now()}`;
    await page.goto('/indexers');
    await page.getByRole('button', { name: 'Add Indexer', exact: true }).click();
    await page.getByPlaceholder('Search indexers').fill('Generic Torznab');
    await page.getByRole('cell', { name: 'Generic Torznab' }).click();
    await page.getByLabel('Name', { exact: true }).fill(name);
    await page.getByLabel('Enable').uncheck();
    await page.getByLabel('URL', { exact: true }).fill('https://example.com');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await page.getByRole('button', { name: 'Close' }).first().click();

    await page.getByRole('button', { name, exact: true }).click();
    await expect(page.getByText('Search Capabilities')).toBeVisible();
    await page.getByRole('tab', { name: 'History' }).click();
    await page.getByRole('button', { name: 'Close' }).last().click();

    const row = page.getByRole('row').filter({ hasText: name });
    await expect(row.getByRole('link', { name: 'RSS Feed' })).toHaveAttribute(
      'href',
      /\/api\/v1\/indexer\/\d+\/newznab\?apikey=.+&t=search/
    );
    await expect(row.getByRole('link', { name: 'Website' })).toHaveAttribute(
      'href',
      'https://example.com'
    );
    await row.getByRole('button', { name: 'Edit Indexer' }).click();
    await expect(
      page.getByRole('heading', { name: /Edit Indexer - / })
    ).toBeVisible();
    await page.getByRole('button', { name: 'Cancel' }).click();

    await page.getByRole('button', { name: 'Options' }).first().click();
    await expect(page.getByText('Table Options')).toBeVisible();
    await page.getByRole('button', { name: 'Close' }).last().click();

    await page.getByRole('button', { name: 'Select Indexers' }).click();
    await page.getByRole('checkbox', { name, exact: true }).click();
    await page.getByRole('button', { name: 'Delete', exact: true }).click();
    await page.getByRole('button', { name: 'Delete', exact: true }).last().click();
    await expect(row).toHaveCount(0);
  });
});

test.describe('Downloaders', () => {
  const pages = ['/downloaders/gluetun', '/downloaders/qbittorrent'];
  for (const path of pages) {
    test(`${path} loads`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
    });
  }
});
