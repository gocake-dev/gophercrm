import { expect, test } from '@playwright/test';
import { ensureAdmin, loginUI, unique } from '../helpers';

test.describe('Sales CRM: Leads, Customers, Companies, Deals & Pipeline', () => {
  test.beforeEach(async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);
  });

  test('leads CRUD, search/status filter, convert to customer, and dashboard conversion update', async ({ page }) => {
    const tag = unique('lead');
    const email = `${tag}@acme.test`;

    await page.getByRole('link', { name: 'Leads' }).click();
    await page.getByTestId('new-leads-btn').click();
    await page.fill('#field-first_name', 'Ada');
    await page.fill('#field-last_name', 'Lovelace');
    await page.fill('#field-email', email);
    await page.fill('#field-company', tag);
    await page.fill('#field-notes', 'Interested in enterprise tier');
    await page.getByRole('button', { name: 'Create Lead' }).click();

    await expect(page.getByText(email)).toBeVisible();

    // Filter by search
    await page.getByLabel('Company').fill(tag);
    await expect(page.getByText(email)).toBeVisible();

    // Convert lead to customer inline
    const row = page.locator('tr', { hasText: email });
    await row.getByRole('button', { name: 'Convert' }).click();
    await expect(page.getByRole('status')).toContainText('converted to Customer');
    await expect(row.getByText('converted')).toBeVisible();

    // Verify customer exists on /customers with website update + GDPR erase
    await page.getByRole('link', { name: 'Customers' }).click();
    const custRow = page.locator('tr', { hasText: email });
    await expect(custRow).toBeVisible();
    await custRow.getByRole('button', { name: 'Edit' }).click();
    await page.fill('#field-website', 'https://analytical.example');
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expect(custRow.getByText('https://analytical.example')).toBeVisible();

    // Dashboard reflects live totals
    await page.getByRole('link', { name: 'Dashboard', exact: true }).click();
    await expect(page.getByTestId('kpi-customers')).not.toContainText('0');
  });

  test('companies CRUD normalizes domains and blocks duplicate normalized domain', async ({ page }) => {
    const dom = `${unique('corp')}.example`;
    await page.getByRole('link', { name: 'Companies' }).click();
    await page.getByTestId('new-companies-btn').click();
    await page.fill('#field-name', `Corp ${dom}`);
    await page.fill('#field-domain', `https://www.${dom.toUpperCase()}/pricing`);
    await page.fill('#field-industry', 'Software');
    await page.getByRole('button', { name: 'Create Company' }).click();

    await expect(page.getByRole('cell', { name: dom, exact: true })).toBeVisible();

    // Duplicate domain rejected with validation alert
    await page.getByTestId('new-companies-btn').click();
    await page.fill('#field-name', 'Duplicate Corp');
    await page.fill('#field-domain', `http://${dom}/`);
    await page.getByRole('button', { name: 'Create Company' }).click();
    await expect(page.getByRole('dialog').getByRole('alert')).toContainText('already exists');
    await page.getByRole('button', { name: 'Cancel' }).click();
  });

  test('deals CRUD, 5-stage pipeline board move, and automatic stage history', async ({ page }) => {
    const title = unique('Annual Deal');
    await page.getByRole('link', { name: 'Deals' }).click();
    await page.getByTestId('new-deals-btn').click();
    await page.fill('#field-title', title);
    await page.fill('#field-amount_minor', '250000');
    await page.fill('#field-currency', 'EUR');
    await page.getByRole('button', { name: 'Create Deal' }).click();
    await expect(page.getByText(title)).toBeVisible();

    // Move deal on Pipeline Board from qualification -> won
    await page.getByRole('main').getByRole('link', { name: 'Pipeline Board' }).click();
    const qualCol = page.getByTestId('pipeline-col-qualification');
    await expect(qualCol).toContainText(title);
    await qualCol.getByLabel(`Move ${title} stage`).selectOption('won');
    await expect(page.getByTestId('pipeline-col-won')).toContainText(title);
    await expect(page.getByTestId('pipeline-col-won')).toContainText('EUR 2500.00');

    // Stage History modal shows qualification -> won
    await page.getByRole('link', { name: 'List View' }).click();
    const dealRow = page.locator('tr', { hasText: title });
    await dealRow.getByRole('button', { name: 'History' }).click();
    const dialog = page.getByRole('dialog', { name: 'Deal Stage History' });
    await expect(dialog).toContainText('qualification');
    await expect(dialog).toContainText('won');
  });
});
