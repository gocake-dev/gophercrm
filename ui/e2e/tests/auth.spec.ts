import { expect, test } from '@playwright/test';
import { ADMIN_EMAIL, ADMIN_PASSWORD, ensureAdmin, loginUI, unique } from '../helpers';

test.describe('Authentication & Session Management', () => {
  test('first user bootstraps as admin; registration validates inputs and blocks duplicate emails', async ({ page, request }) => {
    await ensureAdmin(request);
    await page.goto('/register');

    // Empty fields
    await page.getByRole('button', { name: 'Create Account' }).click();
    await expect(page.getByRole('alert')).toContainText('Name and email are required');

    // Invalid email
    await page.fill('#reg-name', 'Test User');
    await page.fill('#reg-email', 'not-an-email');
    await page.fill('#reg-password', 'Password!123');
    await page.getByRole('button', { name: 'Create Account' }).click();
    await expect(page.getByRole('alert')).toContainText('valid email');

    // Weak password
    await page.fill('#reg-email', `${unique('weak')}@e2e.test`);
    await page.fill('#reg-password', 'short');
    await page.getByRole('button', { name: 'Create Account' }).click();
    await expect(page.getByRole('alert')).toContainText('at least 8 characters');

    // Password visibility toggle works
    await page.getByRole('button', { name: 'Toggle password visibility' }).click();
    await expect(page.locator('#reg-password')).toHaveAttribute('type', 'text');

    // Duplicate email rejected by backend (409)
    await page.fill('#reg-email', ADMIN_EMAIL);
    await page.fill('#reg-password', 'Password!123');
    await page.getByRole('button', { name: 'Create Account' }).click();
    await expect(page.getByRole('alert')).toContainText('already exists');

    // Valid subsequent registration joins as sales (never admin)
    const salesEmail = `${unique('sales')}@e2e.test`;
    await page.fill('#reg-name', 'Sales Rep');
    await page.fill('#reg-email', salesEmail);
    await page.fill('#reg-password', 'Password!123');
    await page.locator('#reg-password').press('Enter');
    await expect(page.getByTestId('user-role')).toHaveText('sales');
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
  });

  test('login handles bad password, remember-me, Enter submit, and logout revokes refresh token', async ({ page, request }) => {
    await ensureAdmin(request);
    await page.goto('/login');

    // Wrong password shows error
    await page.fill('#login-email', ADMIN_EMAIL);
    await page.fill('#login-password', 'WrongPass!999');
    await page.getByRole('button', { name: 'Sign In' }).click();
    await expect(page.getByRole('alert')).toContainText('invalid email or password');

    // Valid sign-in with Remember Me stores session in localStorage
    await page.fill('#login-password', ADMIN_PASSWORD);
    await page.check('#login-remember');
    await page.locator('#login-password').press('Enter');
    await expect(page.getByTestId('user-role')).toHaveText('admin');

    const stored = await page.evaluate(() => localStorage.getItem('gophercrm_v2_session'));
    expect(stored).toBeTruthy();
    const parsed = JSON.parse(stored!);
    expect(parsed.refreshToken).toBeTruthy();

    // Sign out redirects to /login and server refuses the old refresh token with 401
    await page.getByTestId('logout-btn').click();
    await expect(page).toHaveURL(/\/login$/);
    const refreshAfterLogout = await request.post('/api/v1/auth/refresh', {
      data: { refresh_token: parsed.refreshToken },
    });
    expect(refreshAfterLogout.status()).toBe(401);
  });

  test('authenticated admin accesses protected routes cleanly', async ({ page, request }) => {
    await ensureAdmin(request);
    await loginUI(page);
    await page.getByRole('link', { name: 'Leads' }).click();
    await expect(page.getByRole('heading', { name: 'Leads' })).toBeVisible();
  });
});
