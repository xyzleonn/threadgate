import { expect, test, type Page } from '@playwright/test';
import { password } from '../playwright.config';

// Every test fails on a script error or a blocked resource (CSP).
let problems: string[] = [];
test.beforeEach(async ({ page }) => {
  problems = [];
  page.on('pageerror', (e) => problems.push(e.message));
  page.on('console', (m) => {
    // The 401 of the session check before logging in is expected.
    if (m.type() === 'error' && !m.text().includes('401')) problems.push(m.text());
  });
});
test.afterEach(() => expect(problems.length).toBe(0));

async function login(page: Page, secret = password) {
  await page.goto('/');
  await page.getByLabel('Passwort').fill(secret);
  await page.getByRole('button', { name: 'Anmelden' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Tunnel läuft' })).toBeVisible();
}

const dialog = (page: Page) => page.getByRole('dialog');

test('a wrong password is refused', async ({ page }) => {
  await page.goto('/');
  await page.getByLabel('Passwort').fill('definitely-wrong');
  const response = page.waitForResponse('**/api/auth/login');
  await page.getByRole('button', { name: 'Anmelden' }).click();
  expect((await response).status()).toBe(401);
  await expect(page.getByLabel('Passwort')).toHaveAttribute('aria-invalid', 'true');
});

test('add, rename, pause, reissue and delete a device', async ({ page }, info) => {
  const name = `Test ${info.project.name}`;
  await login(page);
  await page.goto('/#/geraete');
  await page.getByRole('button', { name: 'Gerät hinzufügen' }).first().click();
  await dialog(page).getByLabel('Name').fill(name);
  await dialog(page).getByRole('button', { name: 'Weiter' }).click();
  await dialog(page).getByRole('button', { name: 'Gerät anlegen' }).click();
  await expect(dialog(page).getByRole('img', { name: /QR-Code/ })).toBeVisible();

  const download = page.waitForEvent('download');
  await dialog(page).getByRole('button', { name: 'Datei herunterladen' }).click();
  expect((await download).suggestedFilename()).toMatch(/\.conf$/);
  await dialog(page).getByRole('button', { name: 'Fertig' }).click();
  // Wait for the closing animation.
  await expect(dialog(page)).toBeHidden();
  // The private key must be gone from the page.
  expect((await page.content()).includes('PrivateKey')).toBe(false);

  const actions = (n: string) => page.getByRole('button', { name: `Aktionen für ${n}` });
  await actions(name).click();
  await dialog(page).getByLabel('Name').fill(`${name} neu`);
  await dialog(page).getByRole('button', { name: 'Änderungen speichern' }).click();

  await actions(`${name} neu`).click();
  await dialog(page).getByRole('button', { name: 'Pausieren' }).click();
  await expect(page.getByRole('main').getByText('Pausiert')).toBeVisible();

  await actions(`${name} neu`).click();
  await dialog(page).getByRole('button', { name: 'Neu einrichten' }).click();
  await dialog(page).getByRole('button', { name: 'Neue Schlüssel erzeugen' }).click();
  await expect(dialog(page).getByRole('img', { name: /QR-Code/ })).toBeVisible();
  await dialog(page).getByRole('button', { name: 'Fertig' }).click();

  await actions(`${name} neu`).click();
  await dialog(page).getByRole('button', { name: 'Löschen', exact: true }).click();
  await dialog(page).getByRole('button', { name: 'Gerät löschen' }).click();
  await expect(page.getByText('Noch keine Geräte')).toBeVisible();
});

test('command palette and keyboard shortcuts', async ({ page }) => {
  await login(page);
  await page.keyboard.press('ControlOrMeta+k');
  await page.keyboard.type('einst');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeVisible();
  await expect(dialog(page)).toBeHidden();
  await page.keyboard.press('n');
  await expect(dialog(page).getByLabel('Name')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog(page)).toBeHidden();
});

test('no view scrolls sideways and buttons are big enough', async ({ page }) => {
  await login(page);
  for (const hash of ['#/', '#/geraete', '#/blocker', '#/einstellungen']) {
    await page.goto(`/${hash}`);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    expect(overflow, hash).toBeLessThanOrEqual(0);
    const small = await page.evaluate(() =>
      [...document.querySelectorAll('button, nav a')]
        .filter((el) => el.getClientRects().length)
        .filter((el) => el.getBoundingClientRect().height < 43.5)
        .map((el) => el.textContent?.trim()),
    );
    expect(small, hash).toEqual([]);
  }
});

test('change the password and end all sessions', async ({ page }) => {
  const other = 'another-e2e-password';
  const change = async (from: string, to: string) => {
    await page.goto('/#/einstellungen');
    await page.getByLabel('Aktuelles Passwort').fill(from);
    await page.getByLabel('Neues Passwort', { exact: true }).fill(to);
    await page.getByLabel('Neues Passwort wiederholen').fill(to);
    await page.getByRole('button', { name: 'Passwort ändern' }).click();
    await expect(page.getByRole('status').filter({ hasText: 'Passwort geändert' })).toBeVisible();
  };
  await login(page);
  await change(password, other);
  await page.getByRole('button', { name: 'Alle Sitzungen beenden' }).click();
  await dialog(page).getByRole('button', { name: 'Überall abmelden' }).click();
  await login(page, other);
  await change(other, password);
});

test('a failed list refresh preserves the setup dialog', async ({ page }) => {
  await login(page);
  await page.route('**/api/devices', async (route) => {
    if (route.request().method() === 'POST') {
      await route.fulfill({
        status: 201,
        json: { setup: { filename: 'test.conf', config: '', qrSvg: '<svg/>' } },
      });
    } else {
      await route.fulfill({ status: 200, body: 'invalid JSON' });
    }
  });
  await page.goto('/#/geraete');
  await page.getByRole('button', { name: 'Gerät hinzufügen' }).first().click();
  await dialog(page).getByLabel('Name').fill('Offline');
  await dialog(page).getByRole('button', { name: 'Weiter' }).click();
  await dialog(page).getByRole('button', { name: 'Gerät anlegen' }).click();
  await expect(page.getByText(/Liste konnte nicht aktualisiert/)).toBeVisible();
  await expect(dialog(page).getByRole('button', { name: 'Datei herunterladen' })).toBeVisible();
});

test('logout cancels pending stream retries', async ({ page }) => {
  await page.addInitScript(() => {
    window.EventSource = class extends EventSource {
      constructor(url: string | URL, init?: EventSourceInit) {
        super(url, init);
        document.addEventListener('test-close', () => {
          this.close();
          this.dispatchEvent(new Event('error'));
        });
        document.addEventListener('test-logout', () => this.dispatchEvent(new Event('logout')));
      }
    };
  });
  let streams = 0;
  page.on('request', (req) => {
    if (req.url().endsWith('/api/events')) streams++;
  });
  await login(page);
  const check = page.waitForResponse('**/api/auth/session');
  await page.evaluate(() => document.dispatchEvent(new Event('test-close')));
  await (await check).finished();
  await page.evaluate(() => document.dispatchEvent(new Event('test-logout')));
  await expect(page.getByRole('button', { name: 'Anmelden' })).toBeVisible();
  await page.waitForTimeout(3500);
  expect(streams).toBe(1);
});

for (const colorScheme of ['light', 'dark'] as const) {
  test('dashboard layout in ' + colorScheme, async ({ page }) => {
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' });
    await login(page);
    await expect(page.locator('html')).toHaveCSS('color-scheme', colorScheme);
    const traffic = page.getByRole('heading', { name: 'Datenverkehr' });
    const devices = page.getByRole('heading', { name: 'Deine Geräte' });
    await expect(traffic).toBeVisible();
    await expect(devices).toBeVisible();
    const width = await page.evaluate(() => innerWidth);
    const first = await traffic.boundingBox();
    const second = await devices.boundingBox();
    if (width >= 940) expect(second!.x).toBeGreaterThan(first!.x + first!.width);
    else expect(second!.y).toBeGreaterThan(first!.y + first!.height);
    await page.getByText('7 Tage', { exact: true }).click();
    await expect(page.getByRole('radio', { name: '7 Tage' })).toBeChecked();
    await page.getByRole('link', { name: /Verwalten/ }).click();
    await expect(page).toHaveURL(/#\/geraete$/);
  });

  test('embedded panel follows macOS in ' + colorScheme, async ({ page }) => {
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' });
    await page.setViewportSize({ width: 580, height: 480 });
    await page.addInitScript(() => {
      const mark = () => {
        if (!document.documentElement) return;
        document.documentElement.dataset.embedded = 'mac';
        observer.disconnect();
      };
      const observer = new MutationObserver(mark);
      observer.observe(document, { childList: true });
      mark();
    });
    await login(page);
    await page.goto('/#/einstellungen');
    await expect(page.getByRole('heading', { name: 'Server', exact: true })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Darstellung' })).toHaveCount(0);
    await expect(page.locator('html')).toHaveCSS('color-scheme', colorScheme);
    await expect(page.locator('nav')).toBeHidden();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
  });
}

test('can be added to the iPhone home screen', async ({ page, request }) => {
  await page.goto('/');
  await expect(page.locator('meta[name="apple-mobile-web-app-capable"]')).toHaveAttribute(
    'content',
    'yes',
  );
  await expect(page.locator('meta[name="viewport"]')).toHaveAttribute(
    'content',
    /viewport-fit=cover/,
  );
  const touch = await page.locator('link[rel="apple-touch-icon"]').getAttribute('href');
  const manifest = await page.locator('link[rel="manifest"]').getAttribute('href');
  const response = await request.get(manifest!);
  expect(response.headers()['content-type']).toContain('application/json');
  const { name, display, icons } = await response.json();
  expect({ name, display }).toEqual({ name: 'Threadgate', display: 'standalone' });
  for (const src of [touch!, ...icons.map((icon: { src: string }) => icon.src)]) {
    const icon = await request.get(src);
    expect(icon.headers()['content-type'], src).toBe('image/png');
  }
});

test('check a domain, allow it and pause the blocker', async ({ page }) => {
  await login(page);
  await page.getByRole('link', { name: 'Blocker' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Blocker' })).toBeVisible();
  const main = page.getByRole('main');

  await main.getByLabel('Adresse oder Domain').fill('https://img.ads.example/x.gif');
  await main.getByRole('button', { name: 'Prüfen' }).click();
  await expect(main.getByText('img.ads.example ist gesperrt')).toBeVisible();
  await expect(main.getByText(/Aus: uBlock Werbung und Tracker/)).toBeVisible();

  await main.getByLabel('Domain erlauben').fill('shop.example');
  await main.getByRole('button', { name: 'Erlauben', exact: true }).last().click();
  await expect(main.getByText('shop.example', { exact: true })).toBeVisible();
  await main.getByRole('button', { name: 'shop.example entfernen' }).click();
  await expect(main.getByText('shop.example', { exact: true })).toBeHidden();

  const paused = page.waitForResponse('**/api/blocker/pause');
  await main.getByRole('button', { name: '10 Minuten pausieren' }).click();
  expect((await paused).status()).toBe(200);
  await expect(main.getByText('Der Server übernimmt deine Änderung …')).toBeVisible();
});
