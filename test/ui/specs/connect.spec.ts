import { test, expect } from '@playwright/test';

// Settings > Connect (#541).
test.describe('Connect', () => {
  test('adds, tests, edits and deletes a connection', async ({ page }) => {
    await page.goto('/settings/connect');
    await page.getByRole('button', { name: 'Add Connection' }).click();
    await page.getByRole('button', { name: 'Webhook', exact: true }).click();

    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Name', { exact: true }).fill('UI test hook');
    await dialog.getByLabel('On Grab').check();
    await dialog.getByLabel('Webhook URL').fill('http://127.0.0.1:1/hook');
    await expect(dialog.getByLabel('Headers')).toHaveCount(0);
    await dialog.getByRole('button', { name: 'Show Advanced' }).click();
    await expect(dialog.getByLabel('Headers')).toBeVisible();
    await dialog.getByRole('button', { name: 'Test', exact: true }).click();
    await expect(page.getByText(/Unable to send test message/)).toBeVisible();
    await dialog.getByRole('button', { name: 'Save' }).click();

    const card = page.getByRole('button', { name: /UI test hook/ });
    await expect(card).toContainText('On Grab');
    await card.click();
    await expect(dialog.getByLabel('Webhook URL')).toHaveValue('********');
    await dialog.getByLabel('On Grab').uncheck();
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect(card).toContainText('Disabled');

    await card.click();
    await dialog.getByRole('button', { name: 'Delete' }).click();
    await dialog.getByRole('button', { name: 'Delete' }).click();
    await expect(card).toHaveCount(0);
  });
});
