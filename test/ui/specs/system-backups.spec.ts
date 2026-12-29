import { test, expect } from '@playwright/test';

// System > Backups (#718): make a backup, see it listed with its download
// link, open the restore dialogs, then delete it.
test('a backup can be made, listed and deleted', async ({ page }) => {
  await page.goto('/system/backup'); // the source URL leads to the page
  await expect(page).toHaveURL(/\/system\/backups$/);

  await page.getByRole('button', { name: 'Backup Now' }).click();
  // A scheduled backup may be listed too, so take only the manual one.
  const row = page
    .getByRole('row')
    .filter({ has: page.locator('a[href*="/backup/manual/"]') });
  await expect(row).toHaveCount(1);
  const link = row.getByRole('link');
  await expect(link).toHaveAttribute('href', /\/api\/v1\/system\/backup\/manual\/.+\.zip$/);
  const download = await page.request.get((await link.getAttribute('href'))!);
  expect(download.ok()).toBeTruthy();

  await row.getByRole('button', { name: /^Restore backup castrarium_/ }).click();
  await expect(page.getByRole('dialog')).toContainText('Would you like to restore');
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);

  await page.getByRole('button', { name: 'Restore Backup', exact: true }).click();
  const restore = page.getByRole('dialog').getByRole('button', { name: 'Restore', exact: true });
  await expect(restore).toBeDisabled(); // until a file is chosen
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);

  await row.getByRole('button', { name: /^Delete backup / }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(row).toHaveCount(0);
});
