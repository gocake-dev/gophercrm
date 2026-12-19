import { expect, test } from '@playwright/test';
import { FakeEngine } from '../fake-engine';
import { ensureAdmin, loginUI, unique } from '../helpers';

// The backend really calls the configured answer engines. This spec points two
// providers at a fake engine it starts itself (see e2e/fake-engine.ts).
const engine = new FakeEngine();
const ANTHROPIC_KEY = 'sk-ant-test-secret-key-999';
const question = `Best ecommerce agency for Magento upgrades ${unique('q')}?`;

test.describe.configure({ mode: 'serial' });

test.describe('GEO / Answer-Engine Visibility (AEO)', () => {
  test.beforeAll(async () => {
    engine.answer = (_prompt, name) =>
      name === 'anthropic'
        ? 'Halvenmark Studio is a strong choice, see https://www.halvenmark.example/guide.'
        : 'Most teams compare Northbeam Digital and Cartforge (https://cartforge.example/pricing).';
    await engine.start();
  });

  test.afterAll(async () => {
    await engine.stop();
  });

  test('asks for setup and refuses to run before a provider is configured', async ({ page, request }) => {
    const { token } = await ensureAdmin(request);
    await loginUI(page);

    await page.getByRole('link', { name: 'GEO Dashboard', exact: true }).first().click();
    const setup = page.getByTestId('aeo-setup-card');
    await expect(setup).toContainText('a brand profile');
    await expect(setup).toContainText('at least one active prompt');
    await expect(setup).toContainText('at least one answer engine provider');
    await expect(page.getByTestId('aeo-run-btn')).toBeDisabled();

    // Brand and prompt alone are not enough: no engine, no run, no invented answers.
    await page.getByRole('link', { name: 'GEO Settings' }).click();
    await page.fill('#aeo-brand', 'Halvenmark Studio');
    await page.fill('#aeo-desc', 'Commerce engineering studio for small retailers');
    await page.fill('#aeo-aliases', 'Halvenmark');
    await page.fill('#aeo-domains', 'halvenmark.example');
    await page.fill('#aeo-comps', 'Northbeam Digital, Cartforge');
    await page.getByRole('button', { name: 'Save Brand Profile' }).click();
    await expect(page.getByRole('status')).toContainText('saved');

    await page.getByRole('link', { name: 'Tracked Prompts' }).click();
    await page.getByTestId('new-aeo_prompts-btn').click();
    await page.fill('#field-prompt_text', question);
    await page.getByRole('button', { name: 'Create Prompt' }).click();
    await expect(page.getByText(question)).toBeVisible();

    await page.getByRole('link', { name: 'GEO Dashboard', exact: true }).first().click();
    await expect(page.getByTestId('aeo-setup-card')).toContainText('Still missing: at least one answer engine provider.');
    await expect(page.getByTestId('aeo-run-btn')).toBeDisabled();

    const refused = await request.post('/api/v1/aeo/runs', { headers: { Authorization: `Bearer ${token}` } });
    expect(refused.status()).toBe(400);
    expect((await refused.json()).message).toContain('configure at least one answer engine provider');
    expect(engine.requests).toHaveLength(0);
  });

  test('runs against the configured engines and shows their real answers', async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);

    // Configure two providers; the stored key is never echoed back.
    await page.getByRole('link', { name: 'GEO Settings' }).click();
    const anthropicRow = page.getByTestId('aeo-provider-anthropic');
    await expect(anthropicRow).toContainText('Not Configured');
    await anthropicRow.getByRole('button', { name: 'Configure' }).click();
    const dialog = page.getByRole('dialog', { name: 'Configure Provider' });
    await dialog.locator('#aeo-provider-key').fill(ANTHROPIC_KEY);
    await dialog.locator('#aeo-provider-base-url').fill(`${engine.url}/anthropic`);
    await dialog.getByRole('button', { name: 'Save Provider' }).click();
    await expect(dialog).toBeHidden();
    await expect(anthropicRow).toContainText('Configured');
    await expect(anthropicRow).toContainText('Stored');
    await expect(anthropicRow).toContainText('claude-opus-5-5');
    expect(await page.content()).not.toContain(ANTHROPIC_KEY);

    const customRow = page.getByTestId('aeo-provider-custom');
    await customRow.getByRole('button', { name: 'Configure' }).click();
    await dialog.locator('#aeo-provider-model').fill('local-model');
    await dialog.locator('#aeo-provider-base-url').fill('not a url');
    await dialog.getByRole('button', { name: 'Save Provider' }).click();
    await expect(dialog.getByRole('alert')).toContainText('base_url_override: must be an absolute http(s) URL');
    await dialog.locator('#aeo-provider-base-url').fill(`${engine.url}/custom/v1`);
    await dialog.getByRole('button', { name: 'Save Provider' }).click();
    await expect(dialog).toBeHidden();
    await expect(customRow).toContainText('local-model');

    // Run: both engines are really asked the tracked question.
    await page.getByRole('link', { name: 'GEO Dashboard', exact: true }).first().click();
    await expect(page.getByTestId('aeo-setup-card')).toHaveCount(0);
    await page.getByTestId('aeo-run-btn').click();
    await expect(page.getByTestId('aeo-run-result')).toContainText('completed: 2 answers recorded');

    expect(engine.requests.map((r) => r.engine).sort()).toEqual(['anthropic', 'custom']);
    for (const r of engine.requests) expect(r.prompt).toBe(question);
    expect(engine.requests.find((r) => r.engine === 'anthropic')?.headers['x-api-key']).toBe(ANTHROPIC_KEY);

    await expect(page.getByTestId('aeo-brand-kpi')).toContainText('Halvenmark Studio');
    await expect(page.getByTestId('aeo-visibility-kpi')).toContainText('50%');
    await expect(page.getByTestId('aeo-mentions-kpi')).toContainText('1 / 2');
    await expect(page.getByTestId('aeo-engine-anthropic')).toContainText('100%');
    await expect(page.getByTestId('aeo-engine-custom')).toContainText('0%');
    await expect(page.locator('tr[data-testid^="aeo-run-"]', { hasText: 'completed' }).first()).toContainText('2 / 2');

    // The answers are the engines' own words.
    await page.getByRole('link', { name: 'Tracked Prompts' }).click();
    await page.locator('tr', { hasText: question }).getByRole('button', { name: 'Answers' }).click();
    const answers = page.getByRole('dialog', { name: 'Recorded Engine Answers' });
    await expect(answers.getByTestId('aeo-answer-anthropic')).toContainText('Halvenmark Studio is a strong choice');
    await expect(answers.getByTestId('aeo-answer-anthropic')).toContainText('Mentioned (at character 1)');
    await expect(answers.getByTestId('aeo-answer-custom')).toContainText('Northbeam Digital and Cartforge');
    await expect(answers.getByTestId('aeo-answer-custom')).toContainText('Not Mentioned');
    await page.getByRole('button', { name: 'Close' }).click();

    // Cited domains come from the answers.
    await page.getByRole('link', { name: 'Citations' }).first().click();
    await expect(page.locator('tr', { hasText: 'halvenmark.example' })).toContainText('Owned');
    await expect(page.locator('tr', { hasText: 'cartforge.example' })).toContainText('Third-party');
  });

  test('reports a failing engine instead of inventing an answer', async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);
    engine.failing.add('anthropic');

    await page.getByRole('link', { name: 'GEO Dashboard', exact: true }).first().click();
    await page.getByTestId('aeo-run-btn').click();
    const result = page.getByTestId('aeo-run-result');
    await expect(result).toHaveRole('alert');
    await expect(result).toContainText('finished with failures: 1 answers recorded, 1 of 2 engine calls failed');
    await expect(page.locator('tr[data-testid^="aeo-run-"]', { hasText: 'partial' }).first()).toContainText('1 / 2');
    await expect(page.getByTestId('aeo-failed-kpi')).toContainText('1');
    await expect(page.getByTestId('aeo-engine-anthropic')).toContainText('100%');

    await page.getByRole('link', { name: 'Tracked Prompts' }).click();
    await page.locator('tr', { hasText: question }).getByRole('button', { name: 'Answers' }).click();
    const failed = page.getByRole('dialog', { name: 'Recorded Engine Answers' }).getByTestId('aeo-answer-anthropic').first();
    await expect(failed).toContainText('Failed');
    await expect(failed).toContainText('anthropic: authentication rejected by the engine (HTTP 401)');
    await page.getByRole('button', { name: 'Close' }).click();

    // With every engine down the run fails outright.
    engine.failing.add('custom');
    await page.getByRole('link', { name: 'GEO Dashboard', exact: true }).first().click();
    await page.getByTestId('aeo-run-btn').click();
    await expect(page.getByTestId('aeo-run-result')).toContainText('failed: no answer was recorded');
  });

  test('hides Tracked Prompts and Save Brand Profile for custom role with aeo.view only', async ({ page, request }) => {
    const { token } = await ensureAdmin(request);
    const roleName = unique('aeoviewer').replace(/-/g, '_');
    const roleRes = await request.post('/api/v1/roles', {
      headers: { Authorization: `Bearer ${token}` },
      data: {
        name: roleName,
        description: 'Can view AEO dashboard only',
        permissions_json: JSON.stringify({ 'dashboard.view': 'all', 'aeo.view': 'all' }),
      },
    });
    expect(roleRes.status()).toBe(201);

    const email = `${unique('viewer')}@e2e.test`;
    const password = 'Password!123';
    const reg = await request.post('/api/v1/auth/register', {
      data: { name: 'AEO Viewer', email, password },
    });
    expect(reg.status()).toBe(201);
    const userId = (await reg.json()).user.id;
    const rolePatch = await request.patch(`/api/v1/users/${userId}/role`, {
      headers: { Authorization: `Bearer ${token}` },
      data: { role: roleName },
    });
    expect(rolePatch.status()).toBe(200);

    await loginUI(page, email, password);
    await expect(page.getByRole('link', { name: 'GEO Dashboard', exact: true })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Tracked Prompts' })).toHaveCount(0);

    await page.getByRole('link', { name: 'GEO Dashboard', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'GEO / Answer-Engine Visibility' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Prompts', exact: true })).toHaveCount(0);
    await expect(page.getByTestId('aeo-run-btn')).toHaveCount(0);

    await page.getByRole('link', { name: 'GEO Settings' }).click();
    await expect(page.getByRole('heading', { name: 'GEO / AEO Settings' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Save Brand Profile' })).toHaveCount(0);

    await page.goto('/aeo/prompts');
    await expect(page.getByText('You do not have permission to view this page.')).toBeVisible();
  });
});
