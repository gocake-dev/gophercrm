import { expect, test } from '@playwright/test';
import { ensureAdmin, loginUI, unique } from '../helpers';

test.describe('Support Tickets, Internal Notes, Tasks & Labels', () => {
  test('ticket public replies vs internal notes hide internal notes from customer role', async ({ page, request }) => {
    const admin = await ensureAdmin(request);
    const custEmail = `${unique('portal')}@e2e.test`;

    // Provision customer record + customer-role login
    const custCreate = await request.post('/api/v1/customers', {
      headers: { Authorization: `Bearer ${admin.token}` },
      data: { first_name: 'Portal', last_name: 'User', email: custEmail },
    });
    expect(custCreate.status()).toBe(201);
    const { customer } = await custCreate.json();

    const userReg = await request.post('/api/v1/auth/register', {
      data: { name: 'Portal User', email: custEmail, password: 'Password!123' },
    });
    expect(userReg.status()).toBe(201);
    const { user } = await userReg.json();
    await request.patch(`/api/v1/users/${user.id}/role`, {
      headers: { Authorization: `Bearer ${admin.token}` },
      data: { role: 'customer' },
    });

    // Admin creates ticket and posts both public reply and internal note
    await loginUI(page);
    const subj = unique('Ticket');
    await page.getByRole('link', { name: 'Tickets' }).click();
    await page.getByTestId('new-tickets-btn').click();
    await page.fill('#field-subject', subj);
    await page.selectOption('#field-priority', 'high');
    await page.fill('#field-customer_id', String(customer.id));
    await page.getByRole('button', { name: 'Create Ticket' }).click();

    const row = page.locator('tr', { hasText: subj });
    await row.getByRole('button', { name: 'Comments' }).click();
    const dialog = page.getByRole('dialog', { name: 'Ticket Comments' });
    await page.fill('#tk-comment-body', 'Public answer for client');
    await page.getByRole('button', { name: 'Post Comment' }).click();
    await expect(dialog.locator('.card', { hasText: 'Public answer for client' })).toBeVisible();

    await page.fill('#tk-comment-body', 'Secret internal engineering note');
    await page.check('#tk-internal');
    await page.getByRole('button', { name: 'Post Comment' }).click();
    await expect(dialog.locator('.card', { hasText: 'Secret internal engineering note' })).toBeVisible();
    await page.getByRole('button', { name: 'Close' }).click();

    // Sign in as customer -> sees ticket + public reply, NEVER sees internal note
    await page.getByTestId('logout-btn').click();
    await loginUI(page, custEmail, 'Password!123');
    await page.getByRole('link', { name: 'Tickets' }).click();
    await page.locator('tr', { hasText: subj }).getByRole('button', { name: 'Comments' }).click();
    await expect(page.getByText('Public answer for client')).toBeVisible();
    await expect(page.getByText('Secret internal engineering note')).toHaveCount(0);
  });

  test('labels CRUD, task tagging, label filtering, and task completion', async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);

    const lblName = unique('VIP');
    await page.getByRole('link', { name: 'Labels' }).click();
    await page.getByTestId('new-labels-btn').click();
    await page.fill('#field-name', lblName);
    await page.fill('#field-color', '#dc2626');
    await page.getByRole('button', { name: 'Create Label' }).click();
    await expect(page.getByText(lblName)).toBeVisible();

    const taskTitle = unique('FollowUp');
    await page.getByRole('link', { name: 'Tasks' }).click();
    await page.getByTestId('new-tasks-btn').click();
    await page.fill('#field-title', taskTitle);
    await page.selectOption('#field-priority', 'high');
    await page.getByRole('button', { name: 'Create Task' }).click();

    const row = page.locator('tr', { hasText: taskTitle });
    await row.getByRole('button', { name: 'Labels' }).click();
    await page.getByRole('dialog').getByLabel(lblName).check();
    await page.getByRole('button', { name: 'Save Labels' }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);

    // Filter tasks by the created label
    await page.getByLabel('Label', { exact: true }).selectOption({ label: lblName });
    await expect(row).toBeVisible();

    // Complete task
    await row.getByRole('button', { name: 'Complete' }).click();
    await expect(row.getByText('completed')).toBeVisible();
  });
});
