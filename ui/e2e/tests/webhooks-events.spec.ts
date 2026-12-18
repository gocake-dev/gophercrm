import { createHmac } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { ensureAdmin, loginUI, startHookReceiver, unique } from '../helpers';

test.describe('Webhooks, triggered automations and web forms', () => {
  test('a webhook is pinged, receives the events it subscribes to, and shows its delivery log', async ({ page, request }) => {
    const admin = await ensureAdmin(request);
    let answer = 200;
    const receiver = await startHookReceiver(() => answer);
    try {
      await loginUI(page);
      const name = unique('Hook');
      await page.getByRole('link', { name: 'Webhooks' }).click();
      await page.getByTestId('new-webhooks-btn').click();
      await page.fill('#field-name', name);
      await page.fill('#field-url', `${receiver.url}/crm`);
      await page.getByLabel('ticket.created').check();
      await page.getByLabel('quote.accepted').check();
      await page.getByRole('button', { name: 'Create Webhook' }).click();
      const row = page.locator('tr', { hasText: name });
      await expect(row).toContainText('ticket.created, quote.accepted');

      // Ping: a real request, reported as it went.
      await row.getByRole('button', { name: 'Ping' }).click();
      await expect(page.getByRole('status')).toContainText('the endpoint answered HTTP 200');
      expect(receiver.received).toHaveLength(1);
      expect(receiver.received[0].headers['x-gophercrm-event']).toBe('webhook.ping');

      answer = 503;
      await row.getByRole('button', { name: 'Ping' }).click();
      await expect(page.getByRole('alert')).toContainText('Ping failed: endpoint answered HTTP 503');
      answer = 200;

      // The signature verifies with the secret shown on rotation.
      await row.getByRole('button', { name: 'Rotate Secret' }).click();
      const banner = await page.getByRole('status').textContent();
      const secret = banner!.match(/whsec_\S+/)![0];

      // A subscribed event is delivered by the background worker; another is not.
      const auth = { Authorization: `Bearer ${admin.token}` };
      const subject = unique('Printer on fire');
      expect((await request.post('/api/v1/tickets', { headers: auth, data: { subject } })).status()).toBe(201);
      expect((await request.post('/api/v1/leads', { headers: auth, data: { first_name: unique('Lead') } })).status()).toBe(201);
      await expect.poll(() => receiver.received.filter((r) => r.headers['x-gophercrm-event'] === 'ticket.created').length, { timeout: 15_000 }).toBe(1);
      const hook = receiver.received.find((r) => r.headers['x-gophercrm-event'] === 'ticket.created')!;
      expect(JSON.parse(hook.body).data.subject).toBe(subject);
      expect(hook.headers['x-gophercrm-signature']).toBe(`sha256=${createHmac('sha256', secret).update(hook.body).digest('hex')}`);
      expect(receiver.received.some((r) => r.headers['x-gophercrm-event'] === 'lead.created')).toBe(false);

      // The delivery log shows the ticket event and both pings.
      await row.getByRole('button', { name: 'Deliveries' }).click();
      const log = page.getByRole('dialog', { name: 'Webhook Deliveries' });
      await expect(log.locator('tr', { hasText: 'ticket.created' })).toContainText('delivered');
      await expect(log.locator('tr', { hasText: 'endpoint answered HTTP 503' })).toContainText('failed');
      await log.getByRole('button', { name: 'Close' }).click();

      // Editing keeps the subscription; unticking everything means all events.
      await row.getByRole('button', { name: 'Edit' }).click();
      await expect(page.getByLabel('ticket.created')).toBeChecked();
      await expect(page.getByLabel('lead.created')).not.toBeChecked();
      await page.getByLabel('ticket.created').uncheck();
      await page.getByLabel('quote.accepted').uncheck();
      await page.getByRole('button', { name: 'Save Changes' }).click();
      await expect(row).toContainText('All events');
      await row.getByRole('button', { name: 'Delete' }).click();
      await expect(row).toHaveCount(0);
    } finally {
      await receiver.close();
    }
  });

  test('an automation rule runs by itself when its trigger happens and keeps a history', async ({ page, request }) => {
    const admin = await ensureAdmin(request);
    await loginUI(page);
    const ruleName = unique('Urgent tickets');
    const taskTitle = unique('Triage');
    await page.getByRole('link', { name: 'Automations' }).click();
    await page.getByTestId('new-automations-btn').click();
    await page.fill('#field-name', ruleName);
    await page.selectOption('#field-trigger_event', 'ticket.created');
    await page.fill('#field-conditions_json', '{"field":"priority","equals":"urgent"}');
    await page.fill('#field-steps_json', JSON.stringify([
      { type: 'create_task', title: taskTitle, user_id: admin.userId },
      { type: 'assign_owner', user_id: admin.userId },
    ]));
    await page.getByRole('button', { name: 'Create Rule' }).click();
    const row = page.locator('tr', { hasText: ruleName });
    await expect(row).toBeVisible();

    // A rule that cannot be saved says why.
    await page.getByTestId('new-automations-btn').click();
    await page.fill('#field-name', unique('Broken'));
    await page.fill('#field-steps_json', '[{"type":"send_fax"}]');
    await page.getByRole('button', { name: 'Create Rule' }).click();
    await expect(page.getByRole('dialog').getByRole('alert')).toContainText('steps_json');
    await page.getByRole('button', { name: 'Cancel' }).click();

    const auth = { Authorization: `Bearer ${admin.token}` };
    await request.post('/api/v1/tickets', { headers: auth, data: { subject: unique('Routine'), priority: 'low' } });
    await request.post('/api/v1/tickets', { headers: auth, data: { subject: unique('Outage'), priority: 'urgent' } });

    // The worker runs the rule: once skipped (low), once completed (urgent).
    const rules = await (await request.get('/api/v1/automations?limit=100', { headers: auth })).json();
    const ruleId = (rules.automations as Array<{ id: number; name: string }>).find((r) => r.name === ruleName)!.id;
    await expect.poll(async () => {
      const res = await request.get(`/api/v1/automations/${ruleId}/runs`, { headers: auth });
      return ((await res.json()).runs as unknown[]).length;
    }, { timeout: 15_000 }).toBe(2);
    await row.getByRole('button', { name: 'History' }).click();
    const history = page.getByRole('dialog', { name: 'Automation Run History' });
    await expect(history.locator('tr', { hasText: 'completed' })).toContainText(`created task`);
    await expect(history.locator('tr', { hasText: 'skipped' })).toContainText('not met');
    await history.getByRole('button', { name: 'Close' }).click();

    await page.getByRole('link', { name: 'Tasks' }).click();
    await expect(page.getByText(taskTitle)).toBeVisible();

    // A schedule rule runs on no record.
    await page.getByRole('link', { name: 'Automations' }).click();
    const daily = unique('Daily review');
    await page.getByTestId('new-automations-btn').click();
    await page.fill('#field-name', daily);
    await page.selectOption('#field-trigger_event', 'schedule.daily');
    await page.fill('#field-steps_json', JSON.stringify([{ type: 'notify_user', title: daily, user_id: admin.userId }]));
    await page.getByRole('button', { name: 'Create Rule' }).click();
    const dailyRow = page.locator('tr', { hasText: daily });
    await dailyRow.getByRole('button', { name: 'Run / Dry-Run' }).click();
    await expect(page.locator('#auto-type')).toHaveValue('schedule');
    await expect(page.locator('#auto-id')).toHaveCount(0);
    await page.uncheck('#auto-dry');
    await page.getByRole('button', { name: 'Execute Rule' }).click();
    await expect(page.getByTestId('automation-run-output')).toContainText('notified user');
  });

  test('a public form validates answers, keeps its fields on edit, and confirms a double opt-in', async ({ page, request }) => {
    const admin = await ensureAdmin(request);
    await loginUI(page);
    const slug = unique('newsletter');
    await page.getByRole('link', { name: 'Web Forms' }).click();
    await page.getByTestId('new-forms-btn').click();
    await page.fill('#field-name', `Form ${slug}`);
    await page.fill('#field-slug', slug);
    await page.check('#field-double_opt_in');
    await page.getByRole('button', { name: 'Create Form' }).click();
    const row = page.locator('tr', { hasText: slug });

    // Add a select and a required checkbox in the builder.
    await row.getByRole('button', { name: 'Edit Fields' }).click();
    await page.getByTestId('add-form-field-btn').click();
    await page.fill('#fb-label-3', 'Topic');
    await page.fill('#fb-name-3', 'topic');
    await page.selectOption('#fb-type-3', 'select');
    await page.fill('#fb-opts-3', 'Sales, Support');
    await page.getByTestId('add-form-field-btn').click();
    await page.fill('#fb-label-4', 'I agree to be contacted');
    await page.fill('#fb-name-4', 'terms');
    await page.selectOption('#fb-type-4', 'checkbox');
    await page.getByTestId('form-field-row-4').getByLabel('Required').check();
    await page.getByRole('button', { name: 'Save Fields' }).click();
    await expect(row).toContainText('5 fields');

    // Editing the form's settings must not reset its fields.
    await row.getByRole('button', { name: 'Edit', exact: true }).click();
    await page.fill('#field-name', `Form ${slug} v2`);
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expect(row).toContainText('v2');
    await expect(row).toContainText('5 fields');

    // The API refuses what the browser would not: the page shows the field's error.
    const bad = await request.post(`/api/v1/public/forms/${slug}/submit`, {
      data: { answers: { first_name: 'Ada', email: 'nope', terms: 'true' }, elapsed_seconds: 3 },
    });
    expect(bad.status()).toBe(422);
    expect((await bad.json()).errors.email).toBeTruthy();

    await page.goto(`/public/forms/${slug}`);
    const email = `${unique('reader')}@web.test`;
    await page.fill('#pf-first_name', 'Reader');
    await page.fill('#pf-email', email);
    await page.selectOption('#pf-topic', 'Support');
    await page.check('#pf-terms');
    await page.getByRole('button', { name: 'Submit' }).click();
    await expect(page.getByRole('status')).toContainText('we sent you an email');

    const leadCount = async () => {
      const res = await request.get(`/api/v1/leads?q=${encodeURIComponent(email)}`, { headers: { Authorization: `Bearer ${admin.token}` } });
      return ((await res.json()).leads as Array<{ email: string }>).filter((l) => l.email === email).length;
    };
    expect(await leadCount()).toBe(0);

    // The emailed link opens the confirmation page (reached here from the submissions list).
    await page.goto('/forms');
    await row.getByRole('button', { name: 'Submissions' }).click();
    const subs = page.getByRole('dialog', { name: 'Form Submissions' });
    await expect(subs).toContainText('pending_confirm');
    await subs.getByRole('link', { name: 'Confirmation page' }).click();
    await page.getByRole('button', { name: 'Confirm my request' }).click();
    await expect(page.getByRole('status')).toContainText('Your request is confirmed');
    expect(await leadCount()).toBe(1);

    // The link works once.
    await page.reload();
    await page.getByRole('button', { name: 'Confirm my request' }).click();
    await expect(page.getByRole('alert')).toContainText('not valid or was already used');

    await page.goto('/public/forms/no-such-form');
    await expect(page.getByRole('alert')).toContainText('does not exist');
  });
});
