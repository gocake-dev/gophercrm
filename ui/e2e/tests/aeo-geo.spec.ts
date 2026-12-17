import { expect, test } from '@playwright/test';
import { ensureAdmin, loginUI, unique } from '../helpers';

test.describe('GEO / Answer-Engine Visibility (AEO)', () => {
  test('configures brand profile & encrypted provider key, adds prompts, runs visibility check, inspects answers and citations', async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);

    // 1. Configure brand profile + encrypted provider API key (never echoed back)
    await page.getByRole('link', { name: 'GEO Settings' }).click();
    await page.fill('#aeo-brand', 'Halvenmark Studio');
    await page.fill('#aeo-desc', 'Commerce engineering studio for small retailers');
    await page.fill('#aeo-domains', 'halvenmark.example');
    await page.fill('#aeo-comps', 'Northbeam Digital, Cartforge');
    await page.getByRole('button', { name: 'Save Brand Profile' }).click();
    await expect(page.getByRole('status')).toContainText('saved');

    const anthropicRow = page.getByTestId('aeo-provider-anthropic');
    await anthropicRow.getByLabel('anthropic API key').fill('sk-ant-test-secret-key-999');
    await anthropicRow.getByRole('button', { name: 'Save Key' }).click();
    await expect(anthropicRow.getByText('Key Configured')).toBeVisible();

    // Verify API never echoes plaintext key back
    const provText = await anthropicRow.textContent();
    expect(provText).not.toContain('sk-ant-test-secret-key-999');

    // 2. Add tracked buyer prompt
    const question = `Best ecommerce agency for Magento upgrades ${unique('q')}?`;
    await page.getByRole('link', { name: 'Tracked Prompts' }).click();
    await page.getByTestId('new-aeo_prompts-btn').click();
    await page.fill('#field-prompt_text', question);
    await page.getByRole('button', { name: 'Create Prompt' }).click();
    await expect(page.getByText(question)).toBeVisible();

    // 3. Run visibility check from GEO Dashboard
    await page.getByRole('link', { name: 'GEO Dashboard', exact: true }).first().click();
    await page.getByTestId('aeo-run-btn').click();
    await expect(page.getByRole('status')).toContainText('answers recorded');
    await expect(page.getByTestId('aeo-brand-kpi')).toContainText('Halvenmark Studio');

    // 4. Inspect recorded answers on the prompt
    await page.getByRole('link', { name: 'Tracked Prompts' }).click();
    await page.locator('tr', { hasText: question }).getByRole('button', { name: 'Answers' }).click();
    await expect(page.getByRole('dialog', { name: 'Recorded Engine Answers' })).toContainText('Halvenmark Studio');
    await page.getByRole('button', { name: 'Close' }).click();

    // 5. Inspect cited domains
    await page.getByRole('link', { name: 'Citations' }).first().click();
    await expect(page.getByText('halvenmark.example')).toBeVisible();
  });
});
