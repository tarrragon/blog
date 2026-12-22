import { test, expect } from '@playwright/test';

test('button updates the counter', async ({ page }) => {
  await page.setContent(`
    <button onclick="c.textContent = Number(c.textContent) + 1">add</button>
    <output id="c">0</output>
  `);
  await page.getByRole('button', { name: 'add' }).click();
  await expect(page.locator('#c')).toHaveText('1');
});
