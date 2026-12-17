import { expect, test } from '@playwright/test';
import { ensureAdmin, loginUI, unique } from '../helpers';

test.describe('Admin, Custom Roles, Audit, API Keys, Webhooks, Settings, Forms & Automations', () => {
  test('custom roles, user role assignment, last-admin guard, and audit log', async ({ page, request }) => {
    const admin = await ensureAdmin(request);
    const staffEmail = `${unique('staff')}@e2e.test`;
    await request.post('/api/v1/auth/register', {
      data: { name: 'Staff Member', email: staffEmail, password: 'Password!123' },
    });

    await loginUI(page);
    const roleName = unique('reviewer');
    await page.getByRole('link', { name: 'Roles' }).click();
    await page.getByTestId('new-roles-btn').click();
    await page.fill('#field-name', roleName);
    await page.fill('#field-description', 'Custom auditor role');
    await page.getByRole('button', { name: 'Create Role' }).click();
    await expect(page.getByText(roleName)).toBeVisible();

    await page.getByRole('link', { name: 'Users' }).click();
    // Last admin cannot be deactivated
    const adminRow = page.getByTestId(`user-row-${admin.userId}`);
    await adminRow.getByRole('button', { name: 'Deactivate' }).click();
    await expect(page.getByRole('alert')).toContainText('last active administrator');

    // Assign custom role to staff member
    const staffRow = page.locator('tr', { hasText: staffEmail });
    await staffRow.getByLabel(`Role for ${staffEmail}`).fill(roleName);
    await staffRow.getByRole('button', { name: 'Save Role' }).click();
    await expect(page.getByRole('status')).toContainText(roleName);

    // Audit log shows role.changed
    await page.getByRole('link', { name: 'Audit Logs' }).click();
    await expect(page.getByText('role.changed').first()).toBeVisible();
  });

  test('API keys create/authenticate/revoke, webhooks ping/rotate, settings reset', async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);

    // API Keys
    await page.getByRole('link', { name: 'API Keys' }).click();
    await page.getByLabel('API key name').fill('Playwright Integration');
    await page.getByRole('button', { name: 'Create API Key' }).click();
    const tokenEl = page.getByTestId('created-api-key').locator('code');
    await expect(tokenEl).toBeVisible();
    const rawKey = (await tokenEl.textContent())!.trim();

    const apiCheck = await request.get('/api/v1/dashboard', { headers: { 'X-API-Key': rawKey } });
    expect(apiCheck.status()).toBe(200);

    await page.locator('tr', { hasText: 'Playwright Integration' }).getByRole('button', { name: 'Revoke' }).click();
    const afterRevoke = await request.get('/api/v1/dashboard', { headers: { 'X-API-Key': rawKey } });
    expect(afterRevoke.status()).toBe(401);

    // Webhooks
    const whName = unique('Hook');
    await page.getByRole('link', { name: 'Webhooks' }).click();
    await page.getByTestId('new-webhooks-btn').click();
    await page.fill('#field-name', whName);
    await page.fill('#field-url', 'https://hooks.example.test/e2e');
    await page.getByRole('button', { name: 'Create Webhook' }).click();
    const whRow = page.locator('tr', { hasText: whName });
    await whRow.getByRole('button', { name: 'Ping' }).click();
    await expect(page.getByRole('status')).toContainText('sha256=');
    await whRow.getByRole('button', { name: 'Rotate Secret' }).click();
    await expect(page.getByRole('status')).toContainText('whsec_');

    // Settings reset
    const setKey = unique('currency');
    await page.getByRole('link', { name: 'Settings', exact: true }).click();
    await page.getByTestId('new-settings-btn').click();
    await page.fill('#field-setting_key', setKey);
    await page.fill('#field-value', 'GBP');
    await page.fill('#field-default_value', 'USD');
    await page.getByRole('button', { name: 'Create Setting' }).click();
    const stRow = page.locator('tr', { hasText: setKey });
    await stRow.getByRole('button', { name: 'Reset' }).click();
    await expect(stRow).toContainText('USD');
  });

  test('web form public capture + spam absorption + automation dry-run/live-run + notifications', async ({ page, request }) => {
    const admin = await ensureAdmin(request);
    await loginUI(page);

    const slug = unique('contact');
    await page.getByRole('link', { name: 'Web Forms' }).click();
    await page.getByTestId('new-forms-btn').click();
    await page.fill('#field-name', `Form ${slug}`);
    await page.fill('#field-slug', slug);
    await page.getByRole('button', { name: 'Create Form' }).click();

    // Edit form fields visually using Form Fields Builder (add a custom Company field)
    const formRow = page.locator('tr', { hasText: slug });
    await formRow.getByRole('button', { name: 'Edit Fields' }).click();
    await page.getByTestId('add-form-field-btn').click();
    await page.fill('#fb-label-3', 'Shop Name');
    await page.fill('#fb-name-3', 'company');
    await page.getByRole('button', { name: 'Save Fields' }).click();
    await expect(formRow).toContainText('4 fields');

    // Spam submission via honeypot silently returns 202
    const spamRes = await request.post(`/api/v1/public/forms/${slug}/submit`, {
      data: { answers: { first_name: 'Bot' }, _hp: 'trap', elapsed_seconds: 5 },
    });
    expect(spamRes.status()).toBe(202);

    // Real visitor submits via dynamically rendered Public Form UI (including custom Shop Name field)
    await page.goto(`/public/forms/${slug}`);
    const visitorEmail = `${unique('visitor')}@web.test`;
    await page.fill('#pf-first_name', 'Web Visitor');
    await page.fill('#pf-email', visitorEmail);
    await page.fill('#pf-company', 'Larkhollow Studio');
    await page.getByRole('button', { name: 'Submit' }).click();
    await expect(page.getByRole('status')).toContainText('received');

    // Check lead created and grab its ID
    const leadsRes = await request.get('/api/v1/leads', { headers: { Authorization: `Bearer ${admin.token}` } });
    const { leads } = await leadsRes.json();
    const createdLead = leads.find((l: { email: string }) => l.email === visitorEmail);
    expect(createdLead).toBeTruthy();

    // Create Automation Rule, Dry-Run then Live-Run -> triggers notification
    await page.goto('/automations');
    const ruleName = unique('Rule');
    await page.getByTestId('new-automations-btn').click();
    await page.fill('#field-name', ruleName);
    await page.fill('#field-steps_json', JSON.stringify([
      { type: 'notify_user', title: `Alert ${ruleName}`, body: 'New web lead arrived', user_id: admin.userId },
    ]));
    await page.getByRole('button', { name: 'Create Rule' }).click();

    const ruleRow = page.locator('tr', { hasText: ruleName });
    await ruleRow.getByRole('button', { name: 'Run / Dry-Run' }).click();
    await page.fill('#auto-id', String(createdLead.id));
    await page.getByRole('button', { name: 'Execute Rule' }).click();
    await expect(page.getByTestId('automation-run-output')).toContainText('[dry-run]');

    // Live run creates notification
    await page.uncheck('#auto-dry');
    await page.getByRole('button', { name: 'Execute Rule' }).click();
    await expect(page.getByTestId('automation-run-output')).toContainText('notified user');
    await page.getByRole('button', { name: 'Close' }).click();

    // Mark notification read
    await page.getByRole('link', { name: 'Notifications' }).click();
    const nRow = page.locator('tr', { hasText: `Alert ${ruleName}` });
    await expect(nRow).toBeVisible();
    await nRow.getByRole('button', { name: 'Mark Read' }).click();
    await expect(nRow.getByText('Read', { exact: true })).toBeVisible();
  });
});
