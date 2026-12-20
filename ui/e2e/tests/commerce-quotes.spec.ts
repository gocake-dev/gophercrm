import { expect, test } from '@playwright/test';
import { ensureAdmin, loginUI, unique } from '../helpers';

test.describe('Products & Quotes (Fractional Qty, Tax, Public Client Acceptance)', () => {
  test('creates product, builds quote with 2.500 qty + 10% discount + 19% tax, sends, and client accepts publicly', async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);

    const sku = unique('SKU').toUpperCase();
    await page.getByRole('link', { name: 'Products' }).click();
    await page.getByTestId('new-products-btn').click();
    await page.fill('#field-name', 'GopherCRM Seat');
    await page.fill('#field-sku', sku);
    await page.fill('#field-unit_price_minor', '10000');
    await page.fill('#field-tax_rate_bps', '1900');
    await page.getByRole('button', { name: 'Create Product' }).click();
    await expect(page.getByText(sku)).toBeVisible();

    // Create draft quote
    const title = unique('Quote');
    await page.getByRole('link', { name: 'Quotes' }).click();
    await page.getByTestId('new-quotes-btn').click();
    await page.fill('#field-title', title);
    await page.getByRole('button', { name: 'Create Quote' }).click();

    const row = page.locator('tr', { hasText: title });
    await expect(row).toBeVisible();

    // Add line: 2.500 qty * $100.00 = $250.00 -> -10% = $225.00 net -> +19% tax ($42.75) = $267.75 gross
    await row.getByRole('button', { name: 'Lines' }).click();
    await page.fill('#ql-name', 'GopherCRM Seat License');
    await page.fill('#ql-qty', '2.5');
    await page.fill('#ql-price', '10000');
    await page.fill('#ql-disc', '10');
    await page.fill('#ql-tax', '19');
    await page.getByRole('button', { name: 'Add Line' }).click();

    await expect(page.getByTestId('quote-subtotal')).toContainText('USD 225.00');
    await expect(page.getByTestId('quote-tax')).toContainText('USD 42.75');
    await expect(page.getByTestId('quote-total')).toContainText('USD 267.75');
    await page.getByRole('button', { name: 'Close' }).click();

    // Send quote
    await row.getByRole('button', { name: 'Send' }).click();
    await expect(row.getByText('sent')).toBeVisible();

    // Open unauthenticated public quote link in the same flow after grabbing href
    const publicHref = await row.getByRole('link', { name: 'Open Link' }).getAttribute('href');
    expect(publicHref).toBeTruthy();

    await page.getByTestId('logout-btn').click();
    await page.goto(publicHref!);
    await expect(page.getByTestId('public-quote-total')).toContainText('USD 267.75');
    await expect(page.getByTestId('public-quote-status')).toHaveText('sent');

    await page.getByRole('button', { name: 'Accept Quote' }).click();
    await expect(page.getByTestId('public-quote-status')).toHaveText('accepted');
  });
});
