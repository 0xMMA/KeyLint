/**
 * Keyboard focus stays in the page: Tab past the last control comes back to
 * the first, Shift+Tab before the first goes to the last.
 *
 * Why: KeyLint is one webview with no native controls around it. Up to Wails
 * beta.25, WebView2 wrapped focus inside the page by itself. Since v3.0, Wails
 * answers WebView2's MoveFocusRequested by focusing the native window frame
 * (upstream #3783), where KeyLint has nothing to focus — keys then reach no
 * page handler (the Pyramidize form's 1–5 and Enter among them) until the next
 * Tab. The app root therefore traps focus (CdkTrapFocus on app-root, app.ts),
 * so the page never asks to leave. A browser has the same edge — Tab past the
 * last control leaves the page for the browser's own UI — which is what lets
 * this run under Playwright.
 */

import { test, expect, Page } from '@playwright/test';

const TABBABLE = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

/** Focuses the first or last visible tabbable element inside app-root. */
async function focusEdge(page: Page, edge: 'first' | 'last'): Promise<void> {
  const found = await page.evaluate(({ sel, edge }) => {
    const root = document.querySelector('app-root');
    if (!root) return false;
    const visible = Array.from(root.querySelectorAll<HTMLElement>(sel)).filter((el) => {
      const r = el.getBoundingClientRect();
      return r.width > 0 && r.height > 0 && getComputedStyle(el).visibility !== 'hidden';
    });
    const el = edge === 'first' ? visible[0] : visible[visible.length - 1];
    el?.focus();
    return !!el && document.activeElement === el;
  }, { sel: TABBABLE, edge });
  expect(found, `a ${edge} tabbable element in app-root`).toBe(true);
}

/** Where focus is: inside app-root (and not the body), or a description of where. */
async function focusPlace(page: Page): Promise<string> {
  return page.evaluate(() => {
    const a = document.activeElement;
    if (!a || a === document.body) return 'body';
    return document.querySelector('app-root')?.contains(a) ? 'app' : a.outerHTML.slice(0, 80);
  });
}

test.describe('focus stays in the page', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/fix');
    await expect(page.getByTestId('sidebar')).toBeVisible();
  });

  test('Tab past the last control comes back into the app', async ({ page }) => {
    await focusEdge(page, 'last');
    await page.keyboard.press('Tab');
    await expect.poll(() => focusPlace(page)).toBe('app');
  });

  test('Shift+Tab before the first control comes back into the app', async ({ page }) => {
    await focusEdge(page, 'first');
    await page.keyboard.press('Shift+Tab');
    await expect.poll(() => focusPlace(page)).toBe('app');
  });
});
