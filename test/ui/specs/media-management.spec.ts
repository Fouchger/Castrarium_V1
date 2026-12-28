import { test, expect } from '@playwright/test';

// Settings > Media Management (#537).
test.describe('Media Management', () => {
  test('saves a setting and shows advanced ones', async ({ page }) => {
    await page.goto('/settings/mediamanagement');
    await expect(page.getByText('Root Folders').first()).toBeVisible();
    await expect(page.getByLabel('chmod Folder')).toHaveCount(0);
    await page.getByRole('button', { name: 'Show Advanced' }).click();
    await expect(page.getByLabel('chmod Folder')).toBeVisible();

    const extras = page.getByRole('checkbox', { name: 'Import Extra Files' });
    const before = await extras.isChecked();
    await extras.click();
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expect(page.getByRole('button', { name: 'No Changes' })).toBeDisabled();
    await page.reload();
    await expect(extras).toBeChecked({ checked: !before });
    await extras.click();
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expect(page.getByRole('button', { name: 'No Changes' })).toBeDisabled();
  });

  test('adds a token to a format and previews the name', async ({ page }) => {
    await page.goto('/settings/mediamanagement');
    await page
      .getByRole('button', { name: 'Tokens for Movie Folder Format' })
      .click();
    await page.getByRole('button', { name: /^\{ImdbId\}/ }).click();
    await page.getByRole('button', { name: 'Close' }).click();
    await expect(page.getByLabel('Movie Folder Format', { exact: true })).toHaveValue(
      /\{ImdbId\}/
    );
    await expect(page.getByText(/^Example: .*tt\d+/)).toBeVisible();
  });
});
