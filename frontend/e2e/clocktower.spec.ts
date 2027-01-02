import fs from 'node:fs';
import path from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import {
  allocatePort,
  buildEmbeddedBinaries,
  cleanupTempWorkspace,
  createTempWorkspace,
  prepareTempFixtures,
  readTriggerFile,
  rewriteMockWidgetOrigin,
  startClocktower,
  startMockServer,
  type EmbeddedBinaries,
  type ManagedServer,
  type PreparedFixtures,
} from './harness';

const ALICE_HEADERS: Record<string, string> = {
  'Remote-User': 'alice',
  'Remote-Groups': 'admins,artcraft',
  'Remote-Name': 'Alice Admin',
  'Remote-Email': 'alice@example.test',
};

const BOB_HEADERS: Record<string, string> = {
  'Remote-User': 'bob',
  'Remote-Groups': 'media-users',
  'Remote-Name': 'Bob Member',
  'Remote-Email': 'bob@example.test',
};

const CAROL_OPS_HEADERS: Record<string, string> = {
  'Remote-User': 'carol',
  'Remote-Groups': 'media-users,ops',
  'Remote-Name': 'Carol Ops',
  'Remote-Email': 'carol@example.test',
};

interface ErrorTracker {
  pageErrors: string[];
  consoleErrors: string[];
}

function attachErrorTracker(page: Page): ErrorTracker {
  const tracker: ErrorTracker = {
    pageErrors: [],
    consoleErrors: [],
  };

  page.on('pageerror', (err) => {
    tracker.pageErrors.push(err.message || String(err));
  });

  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      tracker.consoleErrors.push(msg.text());
    }
  });

  return tracker;
}

interface BrowserCssGlobals {
  document: {
    documentElement: { scrollWidth: number };
    querySelectorAll: (selector: string) => Iterable<unknown>;
  };
  innerWidth: number;
  getComputedStyle: (el: unknown) => {
    getPropertyValue: (prop: string) => string;
    display: string;
    visibility: string;
    opacity: string;
    colorScheme: string;
    gridTemplateColumns: string;
  };
}

async function readRootCssVariable(page: Page, variableName: string): Promise<string> {
  return page.evaluate((prop) => {
    const browserGlobal = globalThis as unknown as BrowserCssGlobals;
    return browserGlobal
      .getComputedStyle(browserGlobal.document.documentElement)
      .getPropertyValue(prop)
      .trim()
      .toLowerCase();
  }, variableName);
}

async function assertNoHorizontalOverflow(page: Page, contextLabel: string): Promise<void> {
  const metrics = await page.evaluate(() => {
    const g = globalThis as unknown as BrowserCssGlobals;
    return {
      scrollWidth: g.document.documentElement.scrollWidth,
      innerWidth: g.innerWidth,
    };
  });
  expect(
    metrics.scrollWidth,
    `Horizontal overflow on ${contextLabel}: scrollWidth=${metrics.scrollWidth} > innerWidth=${metrics.innerWidth}`,
  ).toBeLessThanOrEqual(metrics.innerWidth);
}

async function auditHitTargets(page: Page, minSize: number, contextLabel: string): Promise<void> {
  const offenders = await page.evaluate((threshold) => {
    const g = globalThis as unknown as BrowserCssGlobals;
    const bad: Array<{ tag: string; label: string; w: number; h: number }> = [];
    const nodes = g.document.querySelectorAll(
      'button, a[href], input:not([type="checkbox"]), [role="tab"]',
    );
    for (const rawNode of nodes) {
      const el = rawNode as {
        tagName: string;
        getBoundingClientRect: () => { width: number; height: number };
        getAttribute: (name: string) => string | null;
        textContent: string | null;
        closest: (sel: string) => unknown;
      };
      // Skip sr-only, hidden, or unrendered controls
      if (el.closest('[hidden]') || el.closest('.sr-only')) {
        continue;
      }
      const style = g.getComputedStyle(el);
      if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') {
        continue;
      }
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) {
        continue;
      }
      if (rect.width < threshold - 0.5 || rect.height < threshold - 0.5) {
        const label = (
          el.getAttribute('aria-label') ||
          el.textContent?.trim() ||
          el.getAttribute('title') ||
          ''
        ).slice(0, 40);
        bad.push({
          tag: el.tagName.toLowerCase(),
          label,
          w: Math.round(rect.width * 10) / 10,
          h: Math.round(rect.height * 10) / 10,
        });
      }
    }
    return bad;
  }, minSize);

  expect(
    offenders,
    `Undersized interactive targets (<${minSize}px) on ${contextLabel}: ${JSON.stringify(offenders)}`,
  ).toEqual([]);
}

test.describe.serial('Clocktower End-to-End Verification', () => {
  let tmpDir = '';
  let binaries: EmbeddedBinaries;
  let fixtures: PreparedFixtures;
  let mockServer: ManagedServer | null = null;

  test.beforeAll(async () => {
    test.setTimeout(180_000);
    tmpDir = createTempWorkspace();
    fixtures = prepareTempFixtures(tmpDir);
    binaries = buildEmbeddedBinaries(tmpDir);

    const mockPort = await allocatePort();
    mockServer = await startMockServer({
      binPath: binaries.mockserverBin,
      port: mockPort,
      widgetToken: 'e2e-widget-secret',
    });
    rewriteMockWidgetOrigin(
      fixtures.servicesYamlPath,
      fixtures.widgetsDir,
      mockServer.containerBaseUrl,
    );
  });

  test.afterAll(async () => {
    if (mockServer) {
      await mockServer.stop();
      mockServer = null;
    }
    if (tmpDir) {
      cleanupTempWorkspace(tmpDir);
      tmpDir = '';
    }
  });

  test('Scenario 1 — Admin Persona (alice): slim rail, Home/Apps split, pinning, avatar menu & System/Ops tabs + refresh cooldown', async ({
    browser,
  }) => {
    if (!mockServer) {
      throw new Error('mockserver was not started');
    }

    const ctPort = await allocatePort();
    const triggerDir = path.join(tmpDir, 'triggers-s1');
    const prefsDir = path.join(tmpDir, 'prefs-s1');
    fs.mkdirSync(triggerDir, { recursive: true });
    fs.mkdirSync(prefsDir, { recursive: true });
    const triggerFile = path.join(triggerDir, 'updates-refresh.trigger');

    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: fixtures.servicesYamlPath,
      iconsDir: fixtures.iconsDir,
      dockerProxyUrl: mockServer.containerBaseUrl,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      telemetryExtraJsonPath: fixtures.telemetryExtraJsonPath,
      triggersDir: triggerDir,
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      securityStatusPath: fixtures.securityOkPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.degradedUpdatesPendingPath,
      updatesTriggerPath: triggerFile,
      updatesTriggerCooldown: '60s',
      prefsDir,
      extraEnv: {
        CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE:
          'https://logs.home.example.test/container/{container}',
      },
    });

    const context = await browser.newContext({
      extraHTTPHeaders: ALICE_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);
    const aliceRequests: string[] = [];
    page.on('request', (req) => aliceRequests.push(req.url()));

    try {
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      // Smart polling: zero /api/v1/telemetry requests while on Home
      expect(aliceRequests.filter((u) => u.includes('/api/v1/telemetry'))).toEqual([]);
      await expect(page).toHaveTitle(/— Home$/);

      // Slim Left Tower Hero, Chronometer SVG & Home Workspace
      const shell = page.locator('[data-ct-shell]');
      await expect(shell).toBeVisible();
      await expect(shell).toHaveAttribute('data-ct-privacy-mode', 'false');
      const hero = page.locator('[data-ct-hero]');
      await expect(hero).toBeVisible();
      await expect(hero.locator('svg').first()).toBeVisible();
      await expect(hero).toContainText('Alice');

      // Privacy Mode eye toggle persists across reload
      await page.locator('[data-ct-privacy-toggle]').click();
      await expect(shell).toHaveAttribute('data-ct-privacy-mode', 'true');

      await expect(page.locator('[data-ct-home-view]')).toBeVisible();
      await expect(page.locator('[data-ct-widget-canvas]')).toBeVisible();

      const weather = page.locator('[data-ct-weather-widget]');
      await expect(weather).toBeVisible();
      await expect(weather).toContainText('Partly cloudy');

      const mediaStrip = page.locator('[data-ct-media-strip]');
      await expect(mediaStrip).toBeVisible();
      await expect(mediaStrip).toContainText('42.5h');

      // Customize widgets (hide Weather, then reset defaults)
      await page.getByRole('button', { name: 'Customize widgets' }).click();
      const customizeModal = page.locator('[data-ct-widget-customize-modal]');
      await expect(customizeModal).toBeVisible();
      await customizeModal.getByRole('checkbox', { name: 'Show Weather widget' }).click();
      await expect(page.locator('[data-ct-widget="weather"]')).toHaveCount(0);
      await customizeModal.getByRole('button', { name: /Reset defaults/i }).click();
      await expect(page.locator('[data-ct-widget="weather"]')).toHaveCount(1);
      await customizeModal.getByRole('button', { name: 'Done' }).click();
      await expect(customizeModal).toBeHidden();

      // Navigate to Apps catalog via primary rail nav
      await page.locator('[data-ct-nav-item="apps"]').click();
      await expect(page).toHaveURL(/\/apps$/);
      await expect(page).toHaveTitle(/— Apps$/);

      await expect(page.locator('[data-ct-service-groups]')).toBeVisible();
      const jellyfinCard = page.locator(
        '[data-ct-service-groups] [data-ct-service-card="jellyfin"]',
      );
      await expect(jellyfinCard).toBeVisible();
      await expect(jellyfinCard).toHaveAttribute('data-ct-card-density', 'standard');
      // Healthy cards omit status badge clutter
      await expect(jellyfinCard.locator('[data-ct-status]')).toHaveCount(0);
      await expect(page.locator('[data-ct-service-card="restic-browser"]')).toBeVisible();

      // Templated admin container log deep-link renders on cards with container field
      const jellyfinLogsLink = page
        .locator('[data-ct-service-groups] [data-ct-container-logs="jellyfin"]')
        .first();
      await expect(jellyfinLogsLink).toHaveAttribute(
        'href',
        'https://logs.home.example.test/container/jellyfin',
      );

      // Pin Jellyfin -> persists via PATCH /api/v1/preferences and syncs to a fresh second context
      const pinPatchPromise = page.waitForResponse(
        (res) =>
          res.url().includes('/api/v1/preferences') &&
          res.request().method() === 'PATCH' &&
          res.status() === 200,
      );
      await jellyfinCard.hover();
      await page
        .locator('[data-ct-service-groups] [data-ct-pin-service="jellyfin"]')
        .first()
        .click();
      await pinPatchPromise;

      const secondContext = await browser.newContext({
        extraHTTPHeaders: ALICE_HEADERS,
        viewport: { width: 1440, height: 900 },
      });
      const secondTab = await secondContext.newPage();
      try {
        await secondTab.goto(ct.baseUrl, { waitUntil: 'networkidle' });
        await expect(
          secondTab.locator('[data-ct-quick-launch] [data-ct-service-card="jellyfin"]'),
        ).toBeVisible();
      } finally {
        await secondContext.close();
      }

      // Standard / Compact card density toggle
      const densityGroup = page.getByRole('group', { name: /card density/i });
      await densityGroup.getByRole('button', { name: /compact/i }).click();
      await expect(jellyfinCard).toHaveAttribute('data-ct-card-density', 'compact');
      await densityGroup.getByRole('button', { name: /standard/i }).click();
      await expect(jellyfinCard).toHaveAttribute('data-ct-card-density', 'standard');

      // Collapsible ArtCraft Creative Suite Studio Bay shelf
      const artcraftGroup = page.locator('[data-ct-group="artcraft-creative-suite"]');
      await expect(artcraftGroup).toBeVisible();
      await expect(artcraftGroup.locator('[data-ct-service-card]')).toHaveCount(0);
      await artcraftGroup.locator('button[aria-expanded="false"]').click();
      await expect(artcraftGroup.locator('[data-ct-service-card]')).toHaveCount(16);

      // Reload verifies Privacy Mode & ArtCraft collapse override persist on /apps
      await page.reload({ waitUntil: 'networkidle' });
      await expect(page.locator('[data-ct-shell]')).toHaveAttribute('data-ct-privacy-mode', 'true');
      await expect(
        page.locator('[data-ct-group="artcraft-creative-suite"] [data-ct-service-card]'),
      ).toHaveCount(16);

      // Go to Home -> Quick Launch shows pinned Jellyfin
      await page.locator('[data-ct-nav-item="home"]').click();
      await expect(
        page.locator('[data-ct-quick-launch] [data-ct-service-card="jellyfin"]'),
      ).toBeVisible();

      // Turn Privacy Mode back off
      await page.locator('[data-ct-privacy-toggle]').click();
      await expect(page.locator('[data-ct-shell]')).toHaveAttribute(
        'data-ct-privacy-mode',
        'false',
      );

      // Cmd/Ctrl+K Command Palette with ranked fuzzy search ("pnp" -> Penpot)
      await page.keyboard.press('Control+k');
      const palette = page.locator('[data-ct-command-palette]');
      await expect(palette).toBeVisible();
      const paletteInput = palette.getByRole('textbox', { name: /search services and actions/i });
      await paletteInput.fill('pnp');
      await expect(palette.getByRole('option', { name: /Penpot/i })).toBeVisible();
      await paletteInput.fill('Security');
      await expect(palette.getByRole('option', { name: /Security & IPS Monitor/i })).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(palette).toBeHidden();

      // Switch to unified System & Ops view via primary nav -> starts telemetry fetch
      const telemetryPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/telemetry') && res.status() === 200,
      );
      await page.locator('[data-ct-nav-item="ops"]').click();
      await telemetryPromise;
      await expect(page).toHaveURL(/\/ops\/vitals$/);
      await expect(page).toHaveTitle(/— Host Vitals$/);

      const opsView = page.locator('[data-ct-ops-view]');
      await expect(opsView).toBeVisible();
      await expect(opsView.locator('[data-ct-telemetry-bar]')).toBeVisible();
      await expect(opsView.locator('[data-ct-telemetry-smart]')).toBeVisible();
      await expect(opsView.locator('[data-ct-telemetry-gpu]')).toBeVisible();
      await expect(opsView.locator('[data-ct-telemetry-smart]')).toContainText('Storage Bay 1');
      await expect(opsView.locator('[data-ct-telemetry-gpu]')).toContainText('Intel iGPU (QSV)');

      // Phase 11: Generalized Admin Trigger Actions (rescan-media 202 -> file -> 429; verify-backups confirm dialog)
      const actionsPanel = opsView.locator('[data-ct-admin-actions]');
      await expect(actionsPanel).toBeVisible();
      await actionsPanel.locator('[data-ct-admin-action="rescan-media"]').click();
      await expect(actionsPanel.locator('[data-ct-action-feedback="accepted"]')).toBeVisible();
      const rescanTriggerFile = path.join(triggerDir, 'media-rescan.trigger');
      expect(fs.existsSync(rescanTriggerFile)).toBe(true);
      expect(readTriggerFile(ct, rescanTriggerFile)).toContain('"actionId":"rescan-media"');

      // Confirm dialog for confirm: true action (cancel first, then accept)
      await actionsPanel.locator('[data-ct-admin-action="verify-backups"]').click();
      const confirmDialog = page.locator('[data-ct-admin-action-confirm]');
      await expect(confirmDialog).toBeVisible();
      await confirmDialog.getByRole('button', { name: 'Cancel', exact: true }).click();
      await expect(confirmDialog).toBeHidden();
      expect(fs.existsSync(path.join(triggerDir, 'backup-verify.trigger'))).toBe(false);

      await actionsPanel.locator('[data-ct-admin-action="verify-backups"]').click();
      await expect(confirmDialog).toBeVisible();
      await confirmDialog.locator('[data-ct-admin-action-confirm-btn]').click();
      await expect(actionsPanel.locator('[data-ct-action-feedback="accepted"]')).toBeVisible();
      expect(fs.existsSync(path.join(triggerDir, 'backup-verify.trigger'))).toBe(true);

      // Immediate second click on rescan-media within 15s cooldown -> 429 cooldown feedback
      // (verify-backups switched burstActionId, so rescan-media is immediately clickable).
      expect(errors.pageErrors).toEqual([]);
      expect(errors.consoleErrors).toEqual([]);
      const preActionCooldownCount = errors.consoleErrors.length;
      await actionsPanel.locator('[data-ct-admin-action="rescan-media"]').click();
      await expect(actionsPanel.locator('[data-ct-action-feedback="cooldown"]')).toBeVisible();
      for (const msg of errors.consoleErrors.slice(preActionCooldownCount)) {
        expect(msg).toMatch(/429|Too Many Requests/i);
      }

      // Admin summary strip + inline external admin shortcuts at 1440px
      const adminBar = opsView.locator('[data-ct-admin-bar]');
      await expect(adminBar).toBeVisible();
      await expect(
        opsView.locator('.ct-ops-shortcuts-inline [data-ct-admin-shortcut="metrics"]'),
      ).toContainText('Host Metrics');
      await expect(
        opsView.locator('.ct-ops-shortcuts-inline [data-ct-admin-shortcut="logs"]'),
      ).toContainText('Container Logs');

      // Security & IPS tab
      await adminBar.locator('[data-ct-admin-pill="security"]').click();
      await expect(page).toHaveURL(/\/ops\/security$/);
      await expect(page).toHaveTitle(/— Security & IPS$/);
      const securityPanel = opsView.locator('[data-ct-admin-panel="security"]');
      await expect(securityPanel).toBeVisible();
      await expect(securityPanel).toContainText('sshd');
      await expect(securityPanel).toContainText('npm-auth');
      await expect(securityPanel).toContainText(/connected/i);
      await expect(securityPanel).toContainText('118');

      // Backup & DR tab
      await adminBar.locator('[data-ct-admin-pill="backups"]').click();
      await expect(page).toHaveURL(/\/ops\/backups$/);
      await expect(page).toHaveTitle(/— Backup & DR$/);
      const backupsPanel = opsView.locator('[data-ct-admin-panel="backups"]');
      await expect(backupsPanel).toBeVisible();
      await expect(backupsPanel).toContainText('hdd-archive');
      await expect(backupsPanel).toContainText('nvme-fast');
      await expect(backupsPanel).toContainText(/Weekly Verify Drill/i);
      await expect(backupsPanel.locator('[data-ct-status="ok"]')).toHaveCount(5);

      // Service Updates tab + reload stays on /ops/updates + Refresh Now (202 -> trigger file -> 429 cooldown)
      await adminBar.locator('[data-ct-admin-pill="updates"]').click();
      await expect(page).toHaveURL(/\/ops\/updates$/);
      await page.reload({ waitUntil: 'networkidle' });
      await expect(page).toHaveURL(/\/ops\/updates$/);
      await expect(page).toHaveTitle(/— Service Updates$/);
      const updatesPanel = page.locator('[data-ct-ops-view] [data-ct-admin-panel="updates"]');
      await expect(updatesPanel).toBeVisible();
      await expect(updatesPanel).toContainText('jellyfin');
      await expect(updatesPanel).toContainText('immich-server');
      await expect(updatesPanel).toContainText('streamystats');
      await expect(updatesPanel.getByRole('link', { name: /Release/i })).toHaveCount(3);

      const refreshBtn = updatesPanel.locator('[data-ct-updates-refresh]');
      await refreshBtn.click();
      await expect(updatesPanel.locator('[data-ct-refresh-feedback="accepted"]')).toBeVisible();
      expect(fs.existsSync(triggerFile)).toBe(true);
      expect(readTriggerFile(ct, triggerFile)).toContain('"requestedBy":"alice"');

      expect(errors.pageErrors).toEqual([]);
      const preReloadConsoleCount = errors.consoleErrors.length;

      // Second immediate click -> 429 cooldown feedback
      await refreshBtn.click();
      await expect(updatesPanel.locator('[data-ct-refresh-feedback="cooldown"]')).toBeVisible();

      expect(errors.pageErrors).toEqual([]);
      const postCooldownErrors = errors.consoleErrors.slice(preReloadConsoleCount);
      for (const msg of postCooldownErrors) {
        expect(msg).toMatch(/429|Too Many Requests/i);
      }
    } finally {
      await context.close();
      await ct.stop();
    }
  });

  test('Scenario 2 — Standard (bob) & Telemetry-Group (carol) RBAC: strict isolation on /api/v1/telemetry and /api/v1/admin/*', async ({
    browser,
  }) => {
    if (!mockServer) {
      throw new Error('mockserver was not started');
    }

    const ctPort = await allocatePort();
    const triggerFile = path.join(tmpDir, 'triggers-s2', 'updates-refresh.trigger');

    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: fixtures.servicesYamlPath,
      iconsDir: fixtures.iconsDir,
      dockerProxyUrl: mockServer.containerBaseUrl,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      telemetryExtraJsonPath: fixtures.telemetryExtraJsonPath,
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      securityStatusPath: fixtures.securityOkPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.updatesOkPath,
      updatesTriggerPath: triggerFile,
      extraEnv: {
        CLOCKTOWER_TELEMETRY_GROUPS: 'ops',
        CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE:
          'https://logs.home.example.test/container/{container}',
      },
    });

    const bobContext = await browser.newContext({
      extraHTTPHeaders: BOB_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const bobPage = await bobContext.newPage();
    const bobErrors = attachErrorTracker(bobPage);
    const bobUrls: string[] = [];
    bobPage.on('request', (req) => bobUrls.push(req.url()));

    const carolContext = await browser.newContext({
      extraHTTPHeaders: CAROL_OPS_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const carolPage = await carolContext.newPage();
    const carolErrors = attachErrorTracker(carolPage);
    const carolUrls: string[] = [];
    carolPage.on('request', (req) => carolUrls.push(req.url()));

    try {
      // 1) Standard user (bob): navigating directly to /ops/security normalizes to / with zero ops nav/telemetry/admin DOM & traffic
      await bobPage.goto(`${ct.baseUrl}/ops/security`, { waitUntil: 'networkidle' });
      await expect(bobPage).toHaveURL(/\/$/);

      await expect(bobPage.locator('[data-ct-hero]')).toContainText('Bob');
      await expect(bobPage.locator('[data-ct-home-view]')).toBeVisible();
      await expect(bobPage.locator('[data-ct-media-strip]')).toHaveCount(0);

      await bobPage.locator('[data-ct-nav-item="apps"]').click();
      await expect(bobPage.locator('[data-ct-service-card]')).toHaveCount(8);
      await expect(bobPage.locator('[data-ct-group="artcraft-creative-suite"]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-service-card="restic-browser"]')).toHaveCount(0);

      await expect(bobPage.locator('[data-ct-nav-item="ops"]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-ops-view]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-telemetry-bar]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-admin-bar]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-admin-actions]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-container-logs]')).toHaveCount(0);

      await bobPage.keyboard.press('Control+k');
      const bobPalette = bobPage.locator('[data-ct-command-palette]');
      await expect(bobPalette).toBeVisible();
      await expect(bobPalette).not.toContainText('Host Vitals Monitor');
      await expect(bobPalette).not.toContainText('Security & IPS Monitor');
      await bobPage.keyboard.press('Escape');
      await expect(bobPalette).toBeHidden();

      // Refresh via Avatar Account Menu
      const refreshPromise = bobPage.waitForResponse(
        (res) => res.url().endsWith('/api/v1/services') && res.status() === 200,
      );
      await bobPage.locator('[data-ct-account-menu]').click();
      await bobPage.getByRole('menuitem', { name: 'Refresh dashboard' }).click();
      await refreshPromise;

      expect(bobUrls.filter((u) => u.includes('/api/v1/telemetry'))).toEqual([]);
      expect(bobUrls.filter((u) => u.includes('/api/v1/admin/'))).toEqual([]);
      expect(bobErrors.pageErrors).toEqual([]);
      expect(bobErrors.consoleErrors).toEqual([]);

      // Direct backend RBAC verification for bob: 403 on telemetry AND all 5 admin endpoints
      const bobTelRes = await bobPage.request.get(`${ct.baseUrl}/api/v1/telemetry`, {
        headers: BOB_HEADERS,
      });
      expect(bobTelRes.status()).toBe(403);

      for (const endpoint of ['security', 'backups', 'updates', 'shortcuts', 'actions']) {
        const res = await bobPage.request.get(`${ct.baseUrl}/api/v1/admin/${endpoint}`, {
          headers: BOB_HEADERS,
        });
        expect(res.status()).toBe(403);
      }
      const bobActionTriggerRes = await bobPage.request.post(
        `${ct.baseUrl}/api/v1/admin/actions/rescan-media`,
        { headers: BOB_HEADERS },
      );
      expect(bobActionTriggerRes.status()).toBe(403);
      const bobRefreshRes = await bobPage.request.post(
        `${ct.baseUrl}/api/v1/admin/updates/refresh`,
        { headers: BOB_HEADERS },
      );
      expect(bobRefreshRes.status()).toBe(403);

      // 2) Optional telemetry group member (carol in "ops"): sees Host Vitals only, zero admin access
      await carolPage.goto(ct.baseUrl, { waitUntil: 'networkidle' });
      await expect(carolPage.locator('[data-ct-nav-item="ops"]')).toBeVisible();
      await carolPage.locator('[data-ct-nav-item="ops"]').click();

      await expect(carolPage.locator('[data-ct-ops-view]')).toBeVisible();
      await expect(carolPage.locator('[data-ct-telemetry-bar]')).toBeVisible();
      await expect(carolPage.locator('[data-ct-admin-bar]')).toHaveCount(0);
      await expect(carolPage.locator('[data-ct-admin-actions]')).toHaveCount(0);
      await expect(carolPage.locator('[data-ct-admin-pill="security"]')).toHaveCount(0);

      expect(carolUrls.filter((u) => u.includes('/api/v1/admin/'))).toEqual([]);
      expect(carolErrors.pageErrors).toEqual([]);
      expect(carolErrors.consoleErrors).toEqual([]);

      const carolSecRes = await carolPage.request.get(`${ct.baseUrl}/api/v1/admin/security`, {
        headers: CAROL_OPS_HEADERS,
      });
      expect(carolSecRes.status()).toBe(403);
    } finally {
      await bobContext.close();
      await carolContext.close();
      await ct.stop();
    }
  });

  test('Scenario 3 — Degraded State Persona: unreachable backends, stale backups, active bans & malformed security JSON', async ({
    browser,
  }) => {
    const ctPort = await allocatePort();
    const closedPort = await allocatePort();

    const emptyMediaDir = path.join(tmpDir, 'empty-media-s3');
    fs.mkdirSync(emptyMediaDir, { recursive: true });

    const mutableSecurityDir = path.join(tmpDir, 'mutable-security-s3');
    fs.mkdirSync(mutableSecurityDir, { recursive: true });
    const mutableSecurityPath = path.join(mutableSecurityDir, 'security.json');
    fs.cpSync(fixtures.degradedSecurityActiveBansPath, mutableSecurityPath);

    const triggerFile = path.join(tmpDir, 'triggers-s3', 'updates-refresh.trigger');

    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: fixtures.servicesYamlPath,
      iconsDir: fixtures.iconsDir,
      dockerProxyUrl: `http://127.0.0.1:${closedPort}`,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      weatherUrl: `http://127.0.0.1:${closedPort}/v1/forecast`,
      mediaHighlightsDir: emptyMediaDir,
      securityStatusPath: mutableSecurityPath,
      backupStatusPath: fixtures.degradedBackupsStalePath,
      updatesStatusPath: fixtures.updatesOkPath,
      updatesTriggerPath: triggerFile,
    });

    const context = await browser.newContext({
      extraHTTPHeaders: ALICE_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);

    try {
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      // Missing per-user media collapses calmly; unreachable weather degrades calmly
      await expect(page.locator('[data-ct-media-strip]')).toHaveCount(0);
      const weather = page.locator('[data-ct-weather-widget]');
      await expect(weather).toBeVisible();
      await expect(weather.locator('[data-ct-status]')).toBeVisible();

      // Open unified System & Ops view via primary nav
      await page.locator('[data-ct-nav-item="ops"]').click();
      const opsView = page.locator('[data-ct-ops-view]');
      await expect(opsView).toBeVisible();

      const backupsPill = opsView.locator('[data-ct-admin-pill="backups"]');
      await backupsPill.click();
      await expect(backupsPill).toHaveAttribute('data-ct-status', 'stale');
      const backupsPanel = opsView.locator('[data-ct-admin-panel="backups"]');
      await expect(backupsPanel.getByRole('status')).toContainText(/stale/i);

      // Switch to Security & IPS tab -> active bans & CrowdSec decisions
      const securityPill = opsView.locator('[data-ct-admin-pill="security"]');
      await expect(securityPill).toHaveAttribute('data-ct-status', 'warn');
      await expect(securityPill).toContainText('3 bans');
      await securityPill.click();

      const securityPanel = opsView.locator('[data-ct-admin-panel="security"]');
      await expect(securityPanel).toContainText('sshd');
      await expect(securityPanel).toContainText('npm-auth');
      await expect(securityPanel).toContainText('Active decisions: 4');
      await expect(securityPanel).toContainText('942');

      // Overwrite security status JSON on disk with malformed JSON -> live degrade to error state
      fs.cpSync(fixtures.degradedSecurityMalformedPath, mutableSecurityPath);
      const bumpedTime = new Date(Date.now() + 2_000);
      fs.utimesSync(mutableSecurityPath, bumpedTime, bumpedTime);

      await page.goto(`${ct.baseUrl}/ops/security`, { waitUntil: 'networkidle' });

      await expect(page.locator('[data-ct-admin-pill="security"]')).toHaveAttribute(
        'data-ct-status',
        'error',
      );
      await expect(page.locator('[data-ct-admin-panel="security"]')).toContainText(/error state/i);

      expect(errors.pageErrors).toEqual([]);
      expect(errors.consoleErrors).toEqual([]);
    } finally {
      await context.close();
      await ct.stop();
    }
  });

  test('Scenario 4 — Zero-Rebuild Extensibility & Runtime Custom CSS Override (+ 512 KiB safety cap)', async ({
    browser,
  }) => {
    if (!mockServer) {
      throw new Error('mockserver was not started');
    }

    const liveDir = path.join(tmpDir, 'live');
    const liveIconsDir = path.join(liveDir, 'icons');
    const liveServicesPath = path.join(liveDir, 'services.yaml');
    const liveCustomCssPath = path.join(liveDir, 'custom.css');
    const triggerFile = path.join(tmpDir, 'triggers-s4', 'updates-refresh.trigger');

    fs.mkdirSync(liveDir, { recursive: true });
    fs.cpSync(fixtures.servicesYamlPath, liveServicesPath);
    fs.cpSync(fixtures.iconsDir, liveIconsDir, { recursive: true });
    fs.rmSync(liveCustomCssPath, { force: true });

    const ctPort = await allocatePort();
    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: liveServicesPath,
      iconsDir: liveIconsDir,
      customCssPath: liveCustomCssPath,
      dockerProxyUrl: mockServer.containerBaseUrl,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      telemetryExtraJsonPath: fixtures.telemetryExtraJsonPath,
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      securityStatusPath: fixtures.securityOkPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.updatesOkPath,
      updatesTriggerPath: triggerFile,
    });

    const context = await browser.newContext({
      extraHTTPHeaders: ALICE_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);

    try {
      await page.goto(`${ct.baseUrl}/apps`, { waitUntil: 'networkidle' });

      const initialAccent = await readRootCssVariable(page, '--ct-accent-primary');
      expect(initialAccent).toBe('#7eb39a');
      await expect(page.locator('[data-ct-service-card="e2e-live-service"]')).toHaveCount(0);

      const liveSvg = [
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">',
        '  <circle cx="16" cy="16" r="14" fill="#2dd4bf" />',
        '  <path d="M10 16h12M16 10v12" stroke="#061016" stroke-width="2.5" stroke-linecap="round" />',
        '</svg>',
        '',
      ].join('\n');
      fs.writeFileSync(path.join(liveIconsDir, 'e2e-live-icon.svg'), liveSvg, 'utf8');

      const originalYaml = fs.readFileSync(liveServicesPath, 'utf8');
      const insertionMarker = '  - id: "cloud-storage"';
      expect(originalYaml).toContain(insertionMarker);

      const newServiceBlock = [
        '      - id: "e2e-live-service"',
        '        name: "E2E Live Signal"',
        '        description: "Hot-reloaded service verified without rebuilding Clocktower."',
        '        url: "https://signal.home.example.test"',
        '        icon: "e2e-live-icon.svg"',
        '        allowed_groups: []',
        '        open_in_new_tab: true',
        '',
        insertionMarker,
      ].join('\n');

      fs.writeFileSync(
        liveServicesPath,
        originalYaml.replace(insertionMarker, newServiceBlock),
        'utf8',
      );
      const servicesTouchTime = new Date(Date.now() + 2_000);
      fs.utimesSync(liveServicesPath, servicesTouchTime, servicesTouchTime);

      fs.cpSync(fixtures.customCssPath, liveCustomCssPath);
      const cssTouchTime = new Date(Date.now() + 2_000);
      fs.utimesSync(liveCustomCssPath, cssTouchTime, cssTouchTime);

      await page.reload({ waitUntil: 'networkidle' });

      const liveCard = page.locator('[data-ct-service-card="e2e-live-service"]');
      await expect(liveCard).toBeVisible();
      await expect(liveCard).toContainText('E2E Live Signal');

      const iconRes = await page.request.get(`${ct.baseUrl}/icons/e2e-live-icon.svg`);
      expect(iconRes.status()).toBe(200);

      const iconLoaded = await liveCard.locator('img').evaluate((el) => {
        const img = el as unknown as { complete: boolean; naturalWidth: number };
        return img.complete && img.naturalWidth > 0;
      });
      expect(iconLoaded).toBe(true);

      const cssRes = await page.request.get(`${ct.baseUrl}/custom.css`);
      expect(cssRes.status()).toBe(200);
      expect(await cssRes.text()).toContain('Midnight Teal');

      const overriddenAccent = await readRootCssVariable(page, '--ct-accent-primary');
      expect(overriddenAccent).toBe('#2dd4bf');

      // 512 KiB safety cap verification
      const oversizedHeader = ':root { --ct-accent-primary: #ff00ff; }\n/* ';
      const targetBytes = 530 * 1024;
      const padding = 'x'.repeat(Math.max(0, targetBytes - oversizedHeader.length - 4));
      fs.writeFileSync(liveCustomCssPath, `${oversizedHeader}${padding} */\n`, 'utf8');
      const oversizedTouchTime = new Date(Date.now() + 4_000);
      fs.utimesSync(liveCustomCssPath, oversizedTouchTime, oversizedTouchTime);

      const fallbackCssRes = await page.request.get(`${ct.baseUrl}/custom.css`);
      expect(fallbackCssRes.status()).toBe(200);
      expect(await fallbackCssRes.text()).toContain('/* clocktower: no custom.css mounted */');

      await page.reload({ waitUntil: 'networkidle' });

      const revertedAccent = await readRootCssVariable(page, '--ct-accent-primary');
      expect(revertedAccent).toBe('#7eb39a');

      expect(errors.pageErrors).toEqual([]);
      expect(errors.consoleErrors).toEqual([]);
    } finally {
      await context.close();
      await ct.stop();
    }
  });

  test('Scenario 5 — Pluggable Widgets: Home Widget Canvas, RBAC isolation, HTTP micro-badge, proxied PNG media, sensitive blur/reveal & Cmd/Ctrl+K', async ({
    browser,
  }) => {
    if (!mockServer) {
      throw new Error('mockserver was not started');
    }

    const ctPort = await allocatePort();
    const triggerFile = path.join(tmpDir, 'triggers-s5', 'updates-refresh.trigger');

    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: fixtures.servicesYamlPath,
      iconsDir: fixtures.iconsDir,
      dockerProxyUrl: mockServer.containerBaseUrl,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      telemetryExtraJsonPath: fixtures.telemetryExtraJsonPath,
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      widgetsDir: fixtures.widgetsDir,
      securityStatusPath: fixtures.securityOkPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.updatesOkPath,
      updatesTriggerPath: triggerFile,
      extraEnv: {
        CLOCKTOWER_MOCK_WIDGET_BASE_URL: mockServer.containerBaseUrl,
        CLOCKTOWER_MOCK_WIDGET_TOKEN: 'e2e-widget-secret',
      },
    });

    const aliceContext = await browser.newContext({
      extraHTTPHeaders: ALICE_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const alicePage = await aliceContext.newPage();
    const aliceErrors = attachErrorTracker(alicePage);

    const bobContext = await browser.newContext({
      extraHTTPHeaders: BOB_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const bobPage = await bobContext.newPage();
    const bobErrors = attachErrorTracker(bobPage);

    try {
      // 1) Admin (alice): all standalone widget placements consolidated onto Home Widget Canvas
      await alicePage.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      const canvas = alicePage.locator('[data-ct-widget-canvas]');
      await expect(canvas).toBeVisible();

      const storageWidget = canvas.locator('[data-ct-widget-card="homelab-storage"]');
      await expect(storageWidget).toBeVisible();
      await expect(storageWidget).toHaveAttribute('data-ct-widget-template', 'progress');
      await expect(storageWidget).toContainText('13.6 / 20 TB');

      // Expand multi-bar progress widget if collapsible toggle is rendered
      const progressToggle = storageWidget.locator('[data-ct-progress-toggle="homelab-storage"]');
      if ((await progressToggle.count()) > 0) {
        await expect(progressToggle).toHaveAttribute('aria-expanded', 'false');
        await progressToggle.click();
        await expect(progressToggle).toHaveAttribute('aria-expanded', 'true');
      }

      const adminQueue = canvas.locator('[data-ct-widget-card="admin-ops-queue"]');
      await expect(adminQueue).toBeVisible();
      await expect(adminQueue).toHaveAttribute('data-ct-widget-template', 'list');
      await expect(adminQueue).toContainText('Verify Offsite Restic Repo');

      // Per-user media-row widget on Home Canvas with proxied raster PNG thumbnails
      const continueWidget = canvas.locator('[data-ct-widget-card="jellyfin-continue"]');
      await expect(continueWidget).toBeVisible();
      await expect(continueWidget).toHaveAttribute('data-ct-widget-template', 'media-row');
      await expect(continueWidget).toContainText('Andor');
      await expect(continueWidget).toContainText('Severance');

      const mediaImgs = continueWidget.locator('img');
      await expect(mediaImgs).toHaveCount(2);
      for (let i = 0; i < 2; i++) {
        const img = mediaImgs.nth(i);
        const src = await img.getAttribute('src');
        expect(src).toMatch(/^\/api\/v1\/widgets\/jellyfin-continue\/media\?ref=/);
        expect(src).not.toContain('mockserver');
        const imgRes = await alicePage.request.get(`${ct.baseUrl}${src}`, {
          headers: ALICE_HEADERS,
        });
        expect(imgRes.status()).toBe(200);
        expect(imgRes.headers()['content-type']).toBe('image/png');
        const loaded = await img.evaluate((el) => {
          const imageEl = el as unknown as { complete: boolean; naturalWidth: number };
          return imageEl.complete && imageEl.naturalWidth > 0;
        });
        expect(loaded).toBe(true);
      }

      // Sensitive kv widget (finance-snapshot): default blur, zero attribute leakage, reveal, global Privacy Mode re-blur
      const financeCard = canvas.locator('[data-ct-widget-card="finance-snapshot"]');
      await expect(financeCard).toBeVisible();
      await expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');
      const sensitiveSpan = financeCard.locator('[data-ct-sensitive="hidden"]').first();
      const blurredFilter = await sensitiveSpan.evaluate((el) => {
        const browserGlobal = globalThis as unknown as {
          getComputedStyle: (node: unknown) => { filter: string };
        };
        return browserGlobal.getComputedStyle(el).filter;
      });
      expect(blurredFilter).toMatch(/blur\(/);

      const leakedAttrs = await financeCard.evaluate((root) => {
        const bad: string[] = [];
        const nodes = root.querySelectorAll('*');
        nodes.forEach((node) => {
          const t = node.getAttribute('title') ?? '';
          const a = node.getAttribute('aria-label') ?? '';
          if (/3,?420|9,?029|12,?450|640/.test(`${t} ${a}`)) {
            bad.push(`${t}|${a}`);
          }
        });
        return bad;
      });
      expect(leakedAttrs).toEqual([]);

      await alicePage.locator('[data-ct-widget-reveal="finance-snapshot"]').click();
      await expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'false');
      await expect
        .poll(() =>
          financeCard
            .locator('[data-ct-sensitive="revealed"]')
            .first()
            .evaluate((el) => {
              const browserGlobal = globalThis as unknown as {
                getComputedStyle: (node: unknown) => { filter: string };
              };
              return browserGlobal.getComputedStyle(el).filter;
            }),
        )
        .toBe('none');

      await alicePage.locator('[data-ct-privacy-toggle]').click();
      await expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');
      await alicePage.locator('[data-ct-privacy-toggle]').click();
      await expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');

      // Cmd/Ctrl+K fuzzy search surfaces widget items (Andor)
      await alicePage.keyboard.press('Control+k');
      const palette = alicePage.locator('[data-ct-command-palette]');
      await expect(palette).toBeVisible();
      await palette.getByRole('textbox', { name: /search services and actions/i }).fill('Andor');
      await expect(palette.getByRole('option', { name: /Andor/i })).toBeVisible();
      await alicePage.keyboard.press('Escape');
      await expect(palette).toBeHidden();

      // Service card micro-badges remain on /apps in both standard & compact densities
      await alicePage.locator('[data-ct-nav-item="apps"]').click();
      const paperlessCard = alicePage.locator(
        '[data-ct-service-groups] [data-ct-service-card="paperless"]',
      );
      await expect(
        paperlessCard.locator('[data-ct-service-widget="paperless-inbox"]'),
      ).toBeVisible();
      await expect(paperlessCard).toContainText('Inbox');
      await expect(paperlessCard).toContainText('4');

      const densityGroup = alicePage.getByRole('group', { name: /card density/i });
      await densityGroup.getByRole('button', { name: /compact/i }).click();
      await expect(
        paperlessCard.locator('[data-ct-service-widget="paperless-inbox"]'),
      ).toBeVisible();
      await densityGroup.getByRole('button', { name: /standard/i }).click();

      const resticCard = alicePage.locator(
        '[data-ct-service-groups] [data-ct-service-card="restic-browser"]',
      );
      await expect(resticCard.locator('[data-ct-service-widget="restic-summary"]')).toBeVisible();
      await expect(resticCard).toContainText('Snapshots');
      await expect(resticCard).toContainText('42');

      expect(aliceErrors.pageErrors).toEqual([]);
      expect(aliceErrors.consoleErrors).toEqual([]);

      // 2) Standard user (bob): RBAC isolation + quietly collapsed missing per-user widget + HTTP widget on /apps
      await bobPage.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      await expect(bobPage.locator('[data-ct-widget-card="admin-ops-queue"]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-widget-card="jellyfin-continue"]')).toHaveCount(0);

      await bobPage.locator('[data-ct-nav-item="apps"]').click();
      await expect(bobPage.locator('[data-ct-service-widget="restic-summary"]')).toHaveCount(0);
      await expect(
        bobPage.locator(
          '[data-ct-service-card="paperless"] [data-ct-service-widget="paperless-inbox"]',
        ),
      ).toBeVisible();

      const bobListRes = await bobPage.request.get(`${ct.baseUrl}/api/v1/widgets`, {
        headers: BOB_HEADERS,
      });
      expect(bobListRes.status()).toBe(200);
      const bobListJson = (await bobListRes.json()) as {
        widgets: Array<{ id: string; sourceState: string; items: unknown[] }>;
      };
      const bobWidgetIds = bobListJson.widgets.map((w) => w.id);
      expect(bobWidgetIds).not.toContain('admin-ops-queue');
      expect(bobWidgetIds).not.toContain('restic-summary');
      const bobJellyfin = bobListJson.widgets.find((w) => w.id === 'jellyfin-continue');
      expect(bobJellyfin?.sourceState).toBe('missing');
      expect(bobJellyfin?.items).toEqual([]);

      const bobAdminWidgetRes = await bobPage.request.get(
        `${ct.baseUrl}/api/v1/widgets/admin-ops-queue`,
        { headers: BOB_HEADERS },
      );
      expect(bobAdminWidgetRes.status()).toBe(403);

      const bobResticWidgetRes = await bobPage.request.get(
        `${ct.baseUrl}/api/v1/widgets/restic-summary`,
        { headers: BOB_HEADERS },
      );
      expect(bobResticWidgetRes.status()).toBe(403);

      expect(bobErrors.pageErrors).toEqual([]);
      expect(bobErrors.consoleErrors).toEqual([]);
    } finally {
      await aliceContext.close();
      await bobContext.close();
      await ct.stop();
    }
  });

  test('Scenario 6 — Zero-Rebuild Live Widget Addition & Runtime custom.css Compatibility', async ({
    browser,
  }) => {
    if (!mockServer) {
      throw new Error('mockserver was not started');
    }

    const liveDir = path.join(tmpDir, 'live-s6');
    const liveIconsDir = path.join(liveDir, 'icons');
    const liveWidgetsDir = path.join(liveDir, 'widgets');
    const liveServicesPath = path.join(liveDir, 'services.yaml');
    const liveCustomCssPath = path.join(liveDir, 'custom.css');
    const triggerFile = path.join(tmpDir, 'triggers-s6', 'updates-refresh.trigger');

    fs.mkdirSync(liveDir, { recursive: true });
    fs.cpSync(fixtures.servicesYamlPath, liveServicesPath);
    fs.cpSync(fixtures.iconsDir, liveIconsDir, { recursive: true });
    fs.cpSync(fixtures.widgetsDir, liveWidgetsDir, { recursive: true });

    const ctPort = await allocatePort();
    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: liveServicesPath,
      iconsDir: liveIconsDir,
      customCssPath: liveCustomCssPath,
      dockerProxyUrl: mockServer.containerBaseUrl,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      telemetryExtraJsonPath: fixtures.telemetryExtraJsonPath,
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      widgetsDir: liveWidgetsDir,
      securityStatusPath: fixtures.securityOkPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.updatesOkPath,
      updatesTriggerPath: triggerFile,
      extraEnv: {
        CLOCKTOWER_MOCK_WIDGET_BASE_URL: mockServer.containerBaseUrl,
        CLOCKTOWER_MOCK_WIDGET_TOKEN: 'e2e-widget-secret',
      },
    });

    const context = await browser.newContext({
      extraHTTPHeaders: ALICE_HEADERS,
      viewport: { width: 1440, height: 900 },
    });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);

    try {
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });
      await expect(page.locator('[data-ct-widget-card="live-e2e-kpi"]')).toHaveCount(0);

      fs.writeFileSync(
        path.join(liveWidgetsDir, 'live-e2e-kpi.json'),
        JSON.stringify(
          {
            updatedAt: new Date().toISOString(),
            sourceState: 'ok',
            metrics: [
              {
                id: 'active-streams',
                label: 'Active Streams',
                value: '7',
                numericValue: 7,
                format: 'number',
                tone: 'ok',
              },
            ],
          },
          null,
          2,
        ),
        'utf8',
      );

      const originalYaml = fs.readFileSync(liveServicesPath, 'utf8');
      const newWidgetYaml = [
        '  - id: "live-e2e-kpi"',
        '    title: "Live E2E KPI"',
        '    type: "file"',
        '    template: "stat-badges"',
        '    placement: "top"',
        '    stale_after: "24h"',
        '    allowed_groups: []',
        '',
      ].join('\n');
      fs.writeFileSync(
        liveServicesPath,
        originalYaml.replace('widgets:\n', `widgets:\n${newWidgetYaml}`),
        'utf8',
      );
      const bumped = new Date(Date.now() + 2_000);
      fs.utimesSync(liveServicesPath, bumped, bumped);

      fs.cpSync(fixtures.customCssPath, liveCustomCssPath);
      fs.utimesSync(liveCustomCssPath, bumped, bumped);

      await page.reload({ waitUntil: 'networkidle' });

      const liveWidget = page.locator(
        '[data-ct-widget-canvas] [data-ct-widget-card="live-e2e-kpi"]',
      );
      await expect(liveWidget).toBeVisible();
      await expect(liveWidget).toHaveAttribute('data-ct-widget-template', 'stat-badges');
      await expect(liveWidget).toContainText('Active Streams');
      await expect(liveWidget).toContainText('7');

      const overriddenAccent = await readRootCssVariable(page, '--ct-accent-primary');
      expect(overriddenAccent).toBe('#2dd4bf');

      expect(errors.pageErrors).toEqual([]);
      expect(errors.consoleErrors).toEqual([]);
    } finally {
      await context.close();
      await ct.stop();
    }
  });

  test('Scenario 7 — Phase 10 UI/UX Audit Gate: 1440×900, 1256×900, 390×844 overflow, hit targets, 2/3-col grid, Tools menu, auto-fallback & P2 polish', async ({
    browser,
  }) => {
    if (!mockServer) {
      throw new Error('mockserver was not started');
    }

    const ctPort = await allocatePort();
    const triggerFile = path.join(tmpDir, 'triggers-s7', 'updates-refresh.trigger');
    const s7PrefsDir = path.join(tmpDir, 'prefs-s7');
    fs.mkdirSync(s7PrefsDir, { recursive: true });

    // Create a mutable widgets dir with a broken 404 image ref in jellyfin-continue
    const s7WidgetsDir = path.join(tmpDir, 'widgets-s7');
    fs.cpSync(fixtures.widgetsDir, s7WidgetsDir, { recursive: true });
    const aliceContinuePath = path.join(s7WidgetsDir, 'jellyfin-continue', 'alice.json');
    const aliceContinue = JSON.parse(fs.readFileSync(aliceContinuePath, 'utf8')) as {
      items: Array<{ imageUrl?: string }>;
    };
    if (aliceContinue.items[0]) {
      aliceContinue.items[0].imageUrl = `${mockServer.containerBaseUrl}/mock/widgets/does-not-exist-404.png`;
    }
    fs.writeFileSync(aliceContinuePath, JSON.stringify(aliceContinue, null, 2), 'utf8');

    // Create a mutable security status file with long Fail2Ban jail name + counters
    const s7StatusDir = path.join(tmpDir, 'status-s7');
    fs.mkdirSync(s7StatusDir, { recursive: true });
    const s7SecurityPath = path.join(s7StatusDir, 'security-s7.json');
    const secData = JSON.parse(fs.readFileSync(fixtures.securityOkPath, 'utf8')) as {
      generatedAt: string;
      fail2ban: {
        jails: Array<{
          name: string;
          currentlyBanned: number;
          totalBanned: number;
          currentlyFailed?: number;
        }>;
      };
    };
    secData.generatedAt = new Date().toISOString();
    secData.fail2ban.jails.push({
      name: 'npm-botsearch',
      currentlyFailed: 70,
      currentlyBanned: 329,
      totalBanned: 400,
    });
    fs.writeFileSync(s7SecurityPath, JSON.stringify(secData, null, 2), 'utf8');

    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: fixtures.servicesYamlPath,
      iconsDir: fixtures.iconsDir,
      dockerProxyUrl: mockServer.containerBaseUrl,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      telemetryExtraJsonPath: fixtures.telemetryExtraJsonPath,
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      widgetsDir: s7WidgetsDir,
      securityStatusPath: s7SecurityPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.degradedUpdatesPendingPath,
      updatesTriggerPath: triggerFile,
      prefsDir: s7PrefsDir,
      extraEnv: {
        CLOCKTOWER_MOCK_WIDGET_BASE_URL: mockServer.containerBaseUrl,
        CLOCKTOWER_MOCK_WIDGET_TOKEN: 'e2e-widget-secret',
      },
    });

    const context = await browser.newContext({
      extraHTTPHeaders: ALICE_HEADERS,
      viewport: { width: 1256, height: 900 },
    });
    const page = await context.newPage();

    try {
      // 1) Check 1256×900: slim rail, 16px sidebar clock/greeting inset, 2-col Apps grid with zero title truncation, Tools menu on Ops, zero overflow & >=36px hit targets
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });
      await assertNoHorizontalOverflow(page, '1256 Home');
      await auditHitTargets(page, 36, '1256 Home');

      const sidebarInset1256 = await page.evaluate(() => {
        const g = globalThis as unknown as {
          document: { querySelector: (s: string) => Element | null };
        };
        const dial = g.document.querySelector('[data-ct-hero] svg[viewBox="0 0 100 100"]');
        const h1 = g.document.querySelector('[data-ct-hero] h1');
        return {
          dialX: dial ? Math.round(dial.getBoundingClientRect().left) : -1,
          h1X: h1 ? Math.round(h1.getBoundingClientRect().left) : -1,
        };
      });
      expect(sidebarInset1256.dialX).toBeGreaterThanOrEqual(15);
      expect(sidebarInset1256.h1X).toBeGreaterThanOrEqual(15);

      const colorScheme = await page.evaluate(() => {
        const g = globalThis as unknown as BrowserCssGlobals;
        return g.getComputedStyle(g.document.documentElement).colorScheme;
      });
      expect(colorScheme).toContain('dark');

      // 404 image inside media-row renders dark-industrial fallback poster
      await expect(page.locator('[data-ct-media-fallback]').first()).toBeVisible();

      // /apps at 1256×900 -> 2 columns with zero service card title truncation
      await page.locator('[data-ct-nav-item="apps"]').click();
      await expect(page).toHaveURL(/\/apps$/);
      await assertNoHorizontalOverflow(page, '1256 Apps');
      await auditHitTargets(page, 36, '1256 Apps');
      const layout1256 = await page.evaluate(() => {
        const g = globalThis as unknown as BrowserCssGlobals;
        const grids = Array.from(g.document.querySelectorAll('.ct-grid-standard')) as Element[];
        const grid = grids[0];
        const cols = grid
          ? g.getComputedStyle(grid).gridTemplateColumns.trim().split(/\s+/).length
          : 0;
        const truncated: string[] = [];
        for (const card of Array.from(g.document.querySelectorAll('[data-ct-service-card]'))) {
          const titleEl = card.querySelector('a > div > div > div > span.truncate') as {
            scrollWidth: number;
            clientWidth: number;
            textContent: string | null;
          } | null;
          if (titleEl && titleEl.scrollWidth > titleEl.clientWidth + 1) {
            truncated.push(titleEl.textContent?.trim() ?? 'unknown');
          }
        }
        return { cols, truncated };
      });
      expect(layout1256.cols).toBe(2);
      expect(layout1256.truncated).toEqual([]);

      // /ops/* at 1256×900 -> single-row Ops bar (<=64px), Tools dropdown visible, zero overflow & >=36px targets
      await page.locator('[data-ct-nav-item="ops"]').click();
      await expect(page).toHaveURL(/\/ops\/vitals$/);
      await assertNoHorizontalOverflow(page, '1256 Ops Vitals');
      await auditHitTargets(page, 36, '1256 Ops Vitals');
      await expect(page.locator('[data-ct-ops-tools-menu]')).toBeVisible();
      const opsBarHeight1256 = await page.locator('[data-ct-admin-bar]').evaluate((el) => {
        return (el as { getBoundingClientRect: () => { height: number } }).getBoundingClientRect()
          .height;
      });
      expect(opsBarHeight1256).toBeLessThanOrEqual(64);

      for (const tab of ['security', 'backups', 'updates'] as const) {
        await page.locator(`[data-ct-admin-pill="${tab}"]`).click();
        await assertNoHorizontalOverflow(page, `1256 Ops ${tab}`);
      }

      // 2) Check 1440×900: sidebar clock/greeting inset, 2-col compact Home row (no empty 3rd col), 3-col Apps grid, Ops tablist zero overflow, inline Ops shortcuts
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.locator('[data-ct-nav-item="home"]').click();
      await assertNoHorizontalOverflow(page, '1440 Home');
      const homeChecks1440 = await page.evaluate(() => {
        const g = globalThis as unknown as BrowserCssGlobals & {
          document: {
            querySelector: (s: string) => Element | null;
            querySelectorAll: (s: string) => NodeListOf<Element>;
          };
        };
        const dial = g.document.querySelector('[data-ct-hero] svg[viewBox="0 0 100 100"]');
        const h1 = g.document.querySelector('[data-ct-hero] h1') as HTMLElement | null;
        const rows = Array.from(g.document.querySelectorAll('.ct-widget-row'));
        const row2 = rows.find((r) => r.children.length === 2);
        const row2Cols = row2
          ? g.getComputedStyle(row2).gridTemplateColumns.trim().split(/\s+/).length
          : 0;
        const unevenRows: number[] = [];
        for (const r of rows) {
          const cards = Array.from(r.children).map((c) =>
            Math.round(c.getBoundingClientRect().height),
          );
          if (cards.length > 1 && Math.max(...cards) - Math.min(...cards) > 1) {
            unevenRows.push(Math.max(...cards) - Math.min(...cards));
          }
        }
        return {
          dialX: dial ? Math.round(dial.getBoundingClientRect().left) : -1,
          h1X: h1 ? Math.round(h1.getBoundingClientRect().left) : -1,
          h1ScrollW: h1?.scrollWidth ?? 0,
          h1ClientW: h1?.clientWidth ?? 0,
          row2Cols,
          unevenRows,
        };
      });
      expect(homeChecks1440.dialX).toBeGreaterThanOrEqual(15);
      expect(homeChecks1440.h1X).toBeGreaterThanOrEqual(15);
      expect(homeChecks1440.h1ScrollW).toBeLessThanOrEqual(homeChecks1440.h1ClientW + 1);
      expect(homeChecks1440.row2Cols).toBe(2);
      expect(homeChecks1440.unevenRows).toEqual([]);

      await page.locator('[data-ct-nav-item="apps"]').click();
      await assertNoHorizontalOverflow(page, '1440 Apps');
      await auditHitTargets(page, 36, '1440 Apps');
      await expect(page.getByRole('heading', { level: 2, name: 'Apps' })).toBeVisible();
      const appsLayout1440 = await page.evaluate(() => {
        const g = globalThis as unknown as BrowserCssGlobals;
        const grids = Array.from(g.document.querySelectorAll('.ct-grid-standard')) as Element[];
        const grid = grids[0];
        if (!grid) return { cols: 0, unevenCards: [] as number[] };
        const cols = g.getComputedStyle(grid).gridTemplateColumns.trim().split(/\s+/).length;
        const byRow = new Map<number, number[]>();
        for (const card of Array.from(grid.querySelectorAll('[data-ct-service-card]'))) {
          const rect = card.getBoundingClientRect();
          const rowKey = Math.round(rect.top);
          const list = byRow.get(rowKey) ?? [];
          list.push(Math.round(rect.height));
          byRow.set(rowKey, list);
        }
        const unevenCards: number[] = [];
        for (const heights of byRow.values()) {
          if (heights.length > 1 && Math.max(...heights) - Math.min(...heights) > 1) {
            unevenCards.push(Math.max(...heights) - Math.min(...heights));
          }
        }
        return { cols, unevenCards };
      });
      expect(appsLayout1440.cols).toBe(3);
      expect(appsLayout1440.unevenCards).toEqual([]);

      await page.locator('[data-ct-nav-item="ops"]').click();
      await assertNoHorizontalOverflow(page, '1440 Ops Vitals');
      await expect(page.locator('.ct-ops-shortcuts-inline')).toBeVisible();
      const opsBarChecks1440 = await page.locator('[data-ct-admin-bar]').evaluate((el) => {
        const bar = el as Element;
        const tablist = bar.querySelector('[role="tablist"]') as HTMLElement | null;
        return {
          barHeight: bar.getBoundingClientRect().height,
          tablistScrollW: tablist?.scrollWidth ?? 0,
          tablistClientW: tablist?.clientWidth ?? 0,
        };
      });
      expect(opsBarChecks1440.barHeight).toBeLessThanOrEqual(64);
      expect(opsBarChecks1440.tablistScrollW).toBeLessThanOrEqual(
        opsBarChecks1440.tablistClientW + 1,
      );

      // 3) Check 390×844 mobile: compact sticky top bar, zero overflow, >=44px hit targets, top-aligned Ops panels, hidden tab strip scrollbars, readable Fail2Ban jail name, accessible collapse button
      await page.setViewportSize({ width: 390, height: 844 });
      await page.locator('[data-ct-nav-item="home"]').click();
      await assertNoHorizontalOverflow(page, '390 Home');
      await auditHitTargets(page, 44, '390 Home');

      const homeTopY = await page.locator('[data-ct-home-view]').evaluate((el) => {
        return (el as { getBoundingClientRect: () => { top: number } }).getBoundingClientRect().top;
      });
      expect(homeTopY).toBeLessThan(260);

      await page.locator('[data-ct-nav-item="apps"]').click();
      await assertNoHorizontalOverflow(page, '390 Apps');
      await auditHitTargets(page, 44, '390 Apps');
      const allPillBox = await page
        .getByRole('group', { name: 'Filter by service group' })
        .getByRole('button', { name: /^All\s/ })
        .boundingBox();
      expect(allPillBox).not.toBeNull();
      expect(allPillBox?.width ?? 0).toBeGreaterThanOrEqual(44);
      expect(allPillBox?.height ?? 0).toBeGreaterThanOrEqual(44);
      await expect(page.locator('[data-ct-card-menu="jellyfin"]').first()).toBeVisible();
      await expect(page.getByRole('heading', { level: 2, name: 'Apps' })).toBeVisible();
      await expect(
        page.getByRole('button', { name: /^(Collapse|Expand) all groups$/ }),
      ).toBeVisible();
      const appsStripScrollbar = await page
        .getByRole('group', { name: 'Filter by service group' })
        .evaluate((el) => {
          const g = globalThis as unknown as {
            getComputedStyle: (n: unknown) => { scrollbarWidth: string };
          };
          return g.getComputedStyle(el).scrollbarWidth;
        });
      expect(appsStripScrollbar).toBe('none');

      await page.locator('[data-ct-nav-item="ops"]').click();
      await assertNoHorizontalOverflow(page, '390 Ops Vitals');
      await auditHitTargets(page, 44, '390 Ops Vitals');
      const opsStripScrollbar = await page
        .getByRole('tablist', { name: 'Operations sections' })
        .evaluate((el) => {
          const g = globalThis as unknown as {
            getComputedStyle: (n: unknown) => { scrollbarWidth: string };
          };
          return g.getComputedStyle(el).scrollbarWidth;
        });
      expect(opsStripScrollbar).toBe('none');

      // Short /ops/* views must sit flush below mobile <aside> header (no vertical centering void)
      const measureOpsTopGap = async () =>
        page.evaluate(() => {
          const g = globalThis as unknown as {
            document: { querySelector: (s: string) => Element | null };
          };
          const aside = g.document.querySelector('aside.ct-tower');
          const main = g.document.querySelector('main.ct-courtyard');
          if (!aside || !main) return { gap: -1, asideBottom: -1, mainTop: -1 };
          const asideBottom = aside.getBoundingClientRect().bottom;
          const mainTop = main.getBoundingClientRect().top;
          return { gap: Math.round(mainTop - asideBottom), asideBottom, mainTop };
        });

      const vitalsGap = await measureOpsTopGap();
      expect(vitalsGap.gap).toBeLessThanOrEqual(2);
      await page.locator('[data-ct-admin-pill="updates"]').click();
      await expect(page.locator('[data-ct-admin-panel="updates"]')).toBeVisible();
      await assertNoHorizontalOverflow(page, '390 Ops Updates');
      const updatesGap = await measureOpsTopGap();
      expect(updatesGap.gap).toBeLessThanOrEqual(2);

      // Fail2Ban jail name "npm-botsearch" must be fully readable (not truncated) on 390×844
      await page.locator('[data-ct-admin-pill="security"]').click();
      await expect(page.locator('[data-ct-admin-panel="security"]')).toBeVisible();
      const jailMetrics = await page
        .locator('[data-ct-admin-panel="security"]')
        .getByText('npm-botsearch', { exact: true })
        .evaluate((el) => ({
          scrollW: (el as HTMLElement).scrollWidth,
          clientW: (el as HTMLElement).clientWidth,
        }));
      expect(jailMetrics.scrollW).toBeLessThanOrEqual(jailMetrics.clientW + 1);

      // 4) Zero-widget auto-fallback: disable all widgets -> / renders Apps & hides empty Home nav
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.locator('[data-ct-account-menu]').click();
      await page.getByRole('menuitem', { name: 'Customize Widgets' }).click();
      const modal = page.locator('[data-ct-widget-customize-modal]');
      await expect(modal).toBeVisible();
      const checkboxes = modal.getByRole('checkbox');
      const count = await checkboxes.count();
      for (let i = 0; i < count; i++) {
        const cb = checkboxes.nth(i);
        if (await cb.isChecked()) {
          await cb.click();
        }
      }
      await modal.getByRole('button', { name: 'Done' }).click();

      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });
      await expect(page.locator('[data-ct-nav-item="home"]')).toHaveCount(0);
      await expect(page.locator('[data-ct-home-view]')).toHaveCount(0);
      await expect(page.locator('[data-ct-apps-view]')).toBeVisible();
      await expect(page).toHaveTitle(/— Apps$/);

      // Re-enable widgets via Avatar Menu -> Customize Widgets
      await page.locator('[data-ct-account-menu]').click();
      await page.getByRole('menuitem', { name: 'Customize Widgets' }).click();
      await page.getByRole('button', { name: /Reset defaults/i }).click();
      await page.getByRole('button', { name: 'Done' }).click();
      await expect(page.locator('[data-ct-nav-item="home"]')).toBeVisible();
    } finally {
      await context.close();
      await ct.stop();
    }
  });
});
