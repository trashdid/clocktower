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
  document: { documentElement: unknown };
  getComputedStyle: (el: unknown) => { getPropertyValue: (prop: string) => string };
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

  test('Scenario 1 — Admin Persona (alice): widget sidebar, pinning, masthead dropdown & merged System/Ops tabs + refresh cooldown', async ({
    browser,
  }) => {
    if (!mockServer) {
      throw new Error('mockserver was not started');
    }

    const ctPort = await allocatePort();
    const triggerDir = path.join(tmpDir, 'triggers-s1');
    fs.mkdirSync(triggerDir, { recursive: true });
    const triggerFile = path.join(triggerDir, 'updates-refresh.trigger');

    const ct = await startClocktower({
      binPath: binaries.clocktowerBin,
      port: ctPort,
      servicesConfigPath: fixtures.servicesYamlPath,
      iconsDir: fixtures.iconsDir,
      dockerProxyUrl: mockServer.containerBaseUrl,
      telemetryJsonPath: fixtures.telemetryJsonPath,
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      securityStatusPath: fixtures.securityOkPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.degradedUpdatesPendingPath,
      updatesTriggerPath: triggerFile,
      updatesTriggerCooldown: '60s',
      extraEnv: {
        CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE:
          'https://logs.home.example.test/container/{container}',
      },
    });

    const context = await browser.newContext({ extraHTTPHeaders: ALICE_HEADERS });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);
    const aliceRequests: string[] = [];
    page.on('request', (req) => aliceRequests.push(req.url()));

    try {
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      // Smart polling: zero /api/v1/telemetry requests while on Dashboard
      expect(aliceRequests.filter((u) => u.includes('/api/v1/telemetry'))).toEqual([]);

      // Tower Hero, Chronometer SVG & Personal Widget Rail (Weather, Personal Media, Pinned)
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

      await expect(page.locator('[data-ct-widget-rail]')).toBeVisible();

      const weather = page.locator('[data-ct-weather-widget]');
      await expect(weather).toBeVisible();
      await expect(weather).toContainText('Partly cloudy');

      const mediaStrip = page.locator('[data-ct-media-strip]');
      await expect(mediaStrip).toBeVisible();
      await expect(mediaStrip).toContainText('42.5h');

      // Customize sidebar widgets (hide Weather, then reset defaults)
      await page.getByRole('button', { name: 'Customize sidebar widgets' }).click();
      const customizeModal = page.locator('[data-ct-widget-customize-modal]');
      await expect(customizeModal).toBeVisible();
      await customizeModal.getByRole('checkbox', { name: 'Show Weather widget' }).click();
      await expect(page.locator('[data-ct-widget="weather"]')).toHaveCount(0);
      await customizeModal.getByRole('button', { name: /Reset defaults/i }).click();
      await expect(page.locator('[data-ct-widget="weather"]')).toHaveCount(1);
      await customizeModal.getByRole('button', { name: 'Done' }).click();
      await expect(customizeModal).toBeHidden();

      // Unified service groups (Media + Cloud & Storage including admin-only restic-browser)
      await expect(page.locator('[data-ct-service-groups]')).toBeVisible();
      const jellyfinCard = page.locator(
        '[data-ct-service-groups] [data-ct-service-card="jellyfin"]',
      );
      await expect(jellyfinCard).toBeVisible();
      await expect(jellyfinCard).toHaveAttribute('data-ct-card-density', 'standard');
      await expect(page.locator('[data-ct-service-card="restic-browser"]')).toBeVisible();

      // Templated admin container log deep-link renders on cards with container field
      const jellyfinLogsLink = page
        .locator('[data-ct-service-groups] [data-ct-container-logs="jellyfin"]')
        .first();
      await expect(jellyfinLogsLink).toHaveAttribute(
        'href',
        'https://logs.home.example.test/container/jellyfin',
      );

      // Pin Jellyfin to Quick Launch favorites row
      await page
        .locator('[data-ct-service-groups] [data-ct-pin-service="jellyfin"]')
        .first()
        .click();
      const quickLaunch = page.locator('[data-ct-quick-launch]');
      await expect(quickLaunch).toBeVisible();
      await expect(quickLaunch.locator('[data-ct-service-card="jellyfin"]')).toBeVisible();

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

      // Reload verifies Quick Launch, expanded ArtCraft collapse override, and Privacy Mode persist
      await page.reload({ waitUntil: 'networkidle' });
      await expect(page.locator('[data-ct-shell]')).toHaveAttribute('data-ct-privacy-mode', 'true');
      await expect(
        page.locator('[data-ct-quick-launch] [data-ct-service-card="jellyfin"]'),
      ).toBeVisible();
      await expect(
        page.locator('[data-ct-group="artcraft-creative-suite"] [data-ct-service-card]'),
      ).toHaveCount(16);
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

      // Switch to unified System & Ops view via Clocktower masthead dropdown -> starts telemetry fetch
      const telemetryPromise = page.waitForResponse(
        (res) => res.url().endsWith('/api/v1/telemetry') && res.status() === 200,
      );
      const viewSwitcher = page.locator('[data-ct-view-switcher]');
      await expect(viewSwitcher).toBeVisible();
      await viewSwitcher.click();
      await page.locator('[data-ct-view-option="ops-vitals"]').click();
      await telemetryPromise;
      await expect(page).toHaveURL(/\/ops\/vitals$/);

      const opsView = page.locator('[data-ct-ops-view]');
      await expect(opsView).toBeVisible();
      await expect(opsView.locator('[data-ct-telemetry-bar]')).toBeVisible();

      // Admin summary strip + external admin tool shortcuts
      const adminBar = opsView.locator('[data-ct-admin-bar]');
      await expect(adminBar).toBeVisible();
      await expect(opsView.locator('[data-ct-admin-shortcut="metrics"]')).toContainText(
        'Host Metrics',
      );
      await expect(opsView.locator('[data-ct-admin-shortcut="logs"]')).toContainText(
        'Container Logs',
      );

      // Security & IPS tab
      await adminBar.locator('[data-ct-admin-pill="security"]').click();
      await expect(page).toHaveURL(/\/ops\/security$/);
      const securityPanel = opsView.locator('[data-ct-admin-panel="security"]');
      await expect(securityPanel).toBeVisible();
      await expect(securityPanel).toContainText('sshd');
      await expect(securityPanel).toContainText('npm-auth');
      await expect(securityPanel).toContainText(/connected/i);
      await expect(securityPanel).toContainText('118');

      // Backup & DR tab
      await adminBar.locator('[data-ct-admin-pill="backups"]').click();
      await expect(page).toHaveURL(/\/ops\/backups$/);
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

      // Zero errors through full dashboard render, widget customization, Ops tabs & 202 refresh
      expect(errors.pageErrors).toEqual([]);
      expect(errors.consoleErrors).toEqual([]);

      // Second immediate click -> 429 cooldown feedback
      const preCooldownConsoleCount = errors.consoleErrors.length;
      await refreshBtn.click();
      await expect(updatesPanel.locator('[data-ct-refresh-feedback="cooldown"]')).toBeVisible();

      expect(errors.pageErrors).toEqual([]);
      const postCooldownErrors = errors.consoleErrors.slice(preCooldownConsoleCount);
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

    const bobContext = await browser.newContext({ extraHTTPHeaders: BOB_HEADERS });
    const bobPage = await bobContext.newPage();
    const bobErrors = attachErrorTracker(bobPage);
    const bobUrls: string[] = [];
    bobPage.on('request', (req) => bobUrls.push(req.url()));

    const carolContext = await browser.newContext({ extraHTTPHeaders: CAROL_OPS_HEADERS });
    const carolPage = await carolContext.newPage();
    const carolErrors = attachErrorTracker(carolPage);
    const carolUrls: string[] = [];
    carolPage.on('request', (req) => carolUrls.push(req.url()));

    try {
      // 1) Standard user (bob): navigating directly to /ops/security normalizes to / with zero switcher/telemetry/admin DOM & traffic
      await bobPage.goto(`${ct.baseUrl}/ops/security`, { waitUntil: 'networkidle' });
      await expect(bobPage).toHaveURL(/\/$/);

      await expect(bobPage.locator('[data-ct-hero]')).toContainText('Bob');
      await expect(bobPage.locator('[data-ct-widget-rail]')).toBeVisible();
      await expect(bobPage.locator('[data-ct-service-card]')).toHaveCount(8);
      await expect(bobPage.locator('[data-ct-group="artcraft-creative-suite"]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-service-card="restic-browser"]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-media-strip]')).toBeHidden();

      await expect(bobPage.locator('[data-ct-view-switcher]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-ops-view]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-telemetry-bar]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-admin-bar]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-container-logs]')).toHaveCount(0);

      await bobPage.keyboard.press('Control+k');
      const bobPalette = bobPage.locator('[data-ct-command-palette]');
      await expect(bobPalette).toBeVisible();
      await expect(bobPalette).not.toContainText('Host Vitals Monitor');
      await expect(bobPalette).not.toContainText('Security & IPS Monitor');
      await bobPage.keyboard.press('Escape');

      const refreshPromise = bobPage.waitForResponse(
        (res) => res.url().endsWith('/api/v1/services') && res.status() === 200,
      );
      await bobPage.getByRole('button', { name: /refresh dashboard/i }).click();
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

      for (const endpoint of ['security', 'backups', 'updates', 'shortcuts']) {
        const res = await bobPage.request.get(`${ct.baseUrl}/api/v1/admin/${endpoint}`, {
          headers: BOB_HEADERS,
        });
        expect(res.status()).toBe(403);
      }
      const bobRefreshRes = await bobPage.request.post(
        `${ct.baseUrl}/api/v1/admin/updates/refresh`,
        { headers: BOB_HEADERS },
      );
      expect(bobRefreshRes.status()).toBe(403);

      // 2) Optional telemetry group member (carol in "ops"): sees Host Vitals only, zero admin access
      await carolPage.goto(ct.baseUrl, { waitUntil: 'networkidle' });
      await expect(carolPage.locator('[data-ct-view-switcher]')).toBeVisible();
      await carolPage.locator('[data-ct-view-switcher]').click();
      await expect(carolPage.locator('[data-ct-view-option="ops-vitals"]')).toBeVisible();
      await expect(carolPage.locator('[data-ct-view-option="ops-security"]')).toHaveCount(0);
      await carolPage.locator('[data-ct-view-option="ops-vitals"]').click();

      await expect(carolPage.locator('[data-ct-ops-view]')).toBeVisible();
      await expect(carolPage.locator('[data-ct-telemetry-bar]')).toBeVisible();
      await expect(carolPage.locator('[data-ct-admin-bar]')).toHaveCount(0);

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

    const context = await browser.newContext({ extraHTTPHeaders: ALICE_HEADERS });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);

    try {
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      // Missing per-user media collapses calmly; unreachable weather degrades calmly
      await expect(page.locator('[data-ct-media-strip]')).toBeHidden();
      const weather = page.locator('[data-ct-weather-widget]');
      await expect(weather).toBeVisible();
      await expect(weather.locator('[data-ct-status]')).toBeVisible();

      // Open unified System & Ops view via masthead dropdown
      await page.locator('[data-ct-view-switcher]').click();
      await page.locator('[data-ct-view-option="ops-backups"]').click();

      const opsView = page.locator('[data-ct-ops-view]');
      await expect(opsView).toBeVisible();

      const backupsPill = opsView.locator('[data-ct-admin-pill="backups"]');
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

      await page.reload({ waitUntil: 'networkidle' });
      await page.locator('[data-ct-view-switcher]').click();
      await page.locator('[data-ct-view-option="ops-security"]').click();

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
      weatherUrl: `${mockServer.containerBaseUrl}/v1/forecast`,
      mediaHighlightsDir: fixtures.mediaDir,
      securityStatusPath: fixtures.securityOkPath,
      backupStatusPath: fixtures.backupsOkPath,
      updatesStatusPath: fixtures.updatesOkPath,
      updatesTriggerPath: triggerFile,
    });

    const context = await browser.newContext({ extraHTTPHeaders: ALICE_HEADERS });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);

    try {
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });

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

  test('Scenario 5 — Pluggable Widgets: RBAC isolation, per-user file widgets, HTTP micro-badge, proxied raster PNG media, sensitive blur/reveal & Cmd/Ctrl+K', async ({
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

    const aliceContext = await browser.newContext({ extraHTTPHeaders: ALICE_HEADERS });
    const alicePage = await aliceContext.newPage();
    const aliceErrors = attachErrorTracker(alicePage);

    const bobContext = await browser.newContext({ extraHTTPHeaders: BOB_HEADERS });
    const bobPage = await bobContext.newPage();
    const bobErrors = attachErrorTracker(bobPage);

    try {
      // 1) Admin (alice): all 5 templates, placements, proxied media & sensitive reveal
      await alicePage.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      // Sidebar progress widget
      const storageWidget = alicePage.locator('[data-ct-widget-card="homelab-storage"]');
      await expect(storageWidget).toBeVisible();
      await expect(storageWidget).toHaveAttribute('data-ct-widget-template', 'progress');
      await expect(storageWidget).toContainText('13.6 / 20 TB');

      // Below-groups admin-only list widget
      const adminQueue = alicePage.locator(
        '[data-ct-widget-region="below-groups"] [data-ct-widget-card="admin-ops-queue"]',
      );
      await expect(adminQueue).toBeVisible();
      await expect(adminQueue).toHaveAttribute('data-ct-widget-template', 'list');
      await expect(adminQueue).toContainText('Verify Offsite Restic Repo');

      // Service card HTTP cached micro-badge (paperless) in standard & compact densities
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

      // Service card admin-only file micro-badge (restic-browser)
      const resticCard = alicePage.locator(
        '[data-ct-service-groups] [data-ct-service-card="restic-browser"]',
      );
      await expect(resticCard.locator('[data-ct-service-widget="restic-summary"]')).toBeVisible();
      await expect(resticCard).toContainText('Snapshots');
      await expect(resticCard).toContainText('42');

      // Above-groups per-user media-row widget with proxied raster PNG thumbnails
      const continueWidget = alicePage.locator(
        '[data-ct-widget-region="above-groups"] [data-ct-widget-card="jellyfin-continue"]',
      );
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
      const financeCard = alicePage.locator('[data-ct-widget-card="finance-snapshot"]');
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

      // Verify zero unmasked sensitive values leak via title or aria-label while blurred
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

      // Per-widget reveal toggle unblurs (poll past the 160ms CSS filter transition)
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

      // Enabling global Privacy Mode re-blurs sensitive widget; disabling leaves it safely blurred
      await alicePage.locator('[data-ct-privacy-toggle]').click();
      await expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');
      await alicePage.locator('[data-ct-privacy-toggle]').click();
      await expect(financeCard).toHaveAttribute('data-ct-widget-blurred', 'true');

      // Cmd/Ctrl+K fuzzy search surfaces widget items (Andor from Continue Watching)
      await alicePage.keyboard.press('Control+k');
      const palette = alicePage.locator('[data-ct-command-palette]');
      await expect(palette).toBeVisible();
      await palette.getByRole('textbox', { name: /search services and actions/i }).fill('Andor');
      await expect(palette.getByRole('option', { name: /Andor/i })).toBeVisible();
      await alicePage.keyboard.press('Escape');

      expect(aliceErrors.pageErrors).toEqual([]);
      expect(aliceErrors.consoleErrors).toEqual([]);

      // 2) Standard user (bob): RBAC isolation + missing per-user widget + HTTP widget visibility
      await bobPage.goto(ct.baseUrl, { waitUntil: 'networkidle' });

      await expect(bobPage.locator('[data-ct-widget-card="admin-ops-queue"]')).toHaveCount(0);
      await expect(bobPage.locator('[data-ct-service-widget="restic-summary"]')).toHaveCount(0);

      const bobContinue = bobPage.locator('[data-ct-widget-card="jellyfin-continue"]');
      await expect(bobContinue).toBeVisible();
      await expect(bobContinue).toHaveAttribute('data-ct-status', 'missing');
      await expect(bobContinue).not.toContainText('Andor');
      await expect(bobContinue).not.toContainText('Severance');

      // HTTP cached micro-badge IS allowed on paperless for bob
      await expect(
        bobPage.locator(
          '[data-ct-service-card="paperless"] [data-ct-service-widget="paperless-inbox"]',
        ),
      ).toBeVisible();

      // Direct API RBAC verification for bob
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

    const context = await browser.newContext({ extraHTTPHeaders: ALICE_HEADERS });
    const page = await context.newPage();
    const errors = attachErrorTracker(page);

    try {
      await page.goto(ct.baseUrl, { waitUntil: 'networkidle' });
      await expect(page.locator('[data-ct-widget-card="live-e2e-kpi"]')).toHaveCount(0);

      // Drop a new JSON widget payload under /status/widgets/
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

      // Edit services.yaml to register the new top widget and apply custom.css override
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
        '[data-ct-widget-region="top"] [data-ct-widget-card="live-e2e-kpi"]',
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
});
