import { APIRequestContext, expect, Page } from '@playwright/test';

export const ADMIN_EMAIL = 'admin@e2e.test';
export const ADMIN_PASSWORD = 'Password!123';

export async function ensureAdmin(request: APIRequestContext): Promise<{ token: string; userId: number }> {
  const login = await request.post('/api/v1/auth/login', {
    data: { email: ADMIN_EMAIL, password: ADMIN_PASSWORD },
  });
  if (login.ok()) {
    const body = await login.json();
    return { token: body.access_token, userId: body.user.id };
  }
  const reg = await request.post('/api/v1/auth/register', {
    data: { name: 'E2E Admin', email: ADMIN_EMAIL, password: ADMIN_PASSWORD },
  });
  expect(reg.status()).toBe(201);
  const body = await reg.json();
  return { token: body.access_token, userId: body.user.id };
}

export async function loginUI(page: Page, email = ADMIN_EMAIL, password = ADMIN_PASSWORD): Promise<void> {
  await page.goto('/login');
  await page.fill('#login-email', email);
  await page.fill('#login-password', password);
  await page.getByRole('button', { name: 'Sign In' }).click();
  await expect(page.getByTestId('logout-btn')).toBeVisible();
}

export function unique(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.floor(Math.random() * 10000)}`;
}
