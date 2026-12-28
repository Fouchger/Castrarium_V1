import { test, expect } from '@playwright/test';

// Confirms the saved session (storageState.json, from `pnpm run login`)
// is actually authenticated, and that every Settings tab documented on
// the wiki's Settings page loads without bouncing to /login.
test.describe('Auth', () => {
  test('saved session is authenticated, not redirected to /login', async ({ page }) => {
    await page.goto('/');
    await expect(page).not.toHaveURL(/\/login/);
  });
});

test.describe('Settings tabs', () => {
  const tabs = [
    '/settings',
    '/settings/plex',
    '/settings/metadata',
    '/settings/notifications/email',
    '/settings/rootfolders',
    '/settings/jobs',
    '/settings/logs',
    '/settings/about',
    '/settings/docker',
  ];

  for (const path of tabs) {
    test(`${path} loads for an admin`, async ({ page }) => {
      await page.goto(path);
      await expect(page).not.toHaveURL(/\/login/);
      await expect(page.locator('body')).not.toContainText('Application error');
    });
  }
});

test('Docker settings lists the shell aliases', async ({ page }) => {
  await page.goto('/settings/docker');
  await expect(page.getByRole('heading', { name: 'Shell aliases' })).toBeVisible();
  await page.getByText('Show the install script').click();
  await expect(page.locator('pre')).toContainText("alias dcup='dcrun up -d");
  await expect(page.getByText('Disk space used by Docker')).toBeVisible();
  await page.screenshot({ path: '/evidence/docker-aliases.png', fullPage: true });
});
