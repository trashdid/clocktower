import { execFileSync, spawn, type ChildProcess } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

export const REPO_ROOT = path.resolve(__dirname, '../..');
export const FRONTEND_DIR = path.join(REPO_ROOT, 'frontend');
export const BACKEND_DIR = path.join(REPO_ROOT, 'backend');
export const FIXTURES_DIR = path.join(REPO_ROOT, 'fixtures');
export const WEBUI_DIST_DIR = path.join(BACKEND_DIR, 'internal', 'webui', 'dist');

export interface EmbeddedBinaries {
  clocktowerBin: string;
  mockserverBin: string;
}

export interface PreparedFixtures {
  rootDir: string;
  servicesYamlPath: string;
  iconsDir: string;
  customCssPath: string;
  statusDir: string;
  mediaDir: string;
  securityOkPath: string;
  backupsOkPath: string;
  updatesOkPath: string;
  degradedSecurityActiveBansPath: string;
  degradedSecurityMalformedPath: string;
  degradedBackupsStalePath: string;
  degradedUpdatesPendingPath: string;
  authDir: string;
  dockerContainersPath: string;
  weatherFilePath: string;
  telemetryJsonPath: string;
}

export interface ManagedServer {
  baseUrl: string;
  port: number;
  process: ChildProcess;
  getLogs: () => string;
  stop: () => Promise<void>;
}

export interface StartMockServerOptions {
  binPath: string;
  port: number;
  fixturesRoot?: string;
}

export interface StartClocktowerOptions {
  binPath: string;
  port: number;
  servicesConfigPath: string;
  iconsDir: string;
  customCssPath?: string;
  dockerProxyUrl: string;
  dockerCacheTtl?: string;
  telemetryJsonPath: string;
  weatherUrl: string;
  weatherLat?: string;
  weatherLon?: string;
  weatherLocationName?: string;
  mediaHighlightsDir: string;
  mediaStatsUrl?: string;
  mediaWrappedUrl?: string;
  securityStatusPath: string;
  backupStatusPath: string;
  updatesStatusPath: string;
  updatesTriggerPath: string;
  updatesTriggerCooldown?: string;
  adminMetricsUrl?: string;
  adminLogsUrl?: string;
  adminGroup?: string;
  extraEnv?: Record<string, string>;
}

export function createTempWorkspace(prefix = 'clocktower-e2e-'): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), prefix));
}

export function cleanupTempWorkspace(tmpDir: string): void {
  fs.rmSync(tmpDir, { recursive: true, force: true });
}

export function restoreWebuiDist(webuiDistDir = WEBUI_DIST_DIR): void {
  fs.mkdirSync(webuiDistDir, { recursive: true });
  for (const entry of fs.readdirSync(webuiDistDir)) {
    if (entry === '.gitkeep') {
      continue;
    }
    fs.rmSync(path.join(webuiDistDir, entry), { recursive: true, force: true });
  }
  const gitkeepPath = path.join(webuiDistDir, '.gitkeep');
  if (!fs.existsSync(gitkeepPath)) {
    fs.writeFileSync(gitkeepPath, '');
  }
}

function runCommandSync(cmd: string, args: string[], cwd: string): void {
  try {
    execFileSync(cmd, args, {
      cwd,
      stdio: 'pipe',
      encoding: 'utf8',
    });
  } catch (err: unknown) {
    const execErr = err as {
      message?: string;
      stdout?: string | Buffer;
      stderr?: string | Buffer;
    };
    const stdout = execErr.stdout ? String(execErr.stdout).trim() : '';
    const stderr = execErr.stderr ? String(execErr.stderr).trim() : '';
    throw new Error(
      [
        `Command failed: ${cmd} ${args.join(' ')} (cwd=${cwd})`,
        execErr.message ?? '',
        stdout ? `--- stdout ---\n${stdout}` : '',
        stderr ? `--- stderr ---\n${stderr}` : '',
      ]
        .filter(Boolean)
        .join('\n'),
    );
  }
}

export function buildEmbeddedBinaries(tmpDir: string): EmbeddedBinaries {
  const frontendDistDir = path.join(FRONTEND_DIR, 'dist');
  const binDir = path.join(tmpDir, 'bin');
  const clocktowerBin = path.join(binDir, 'clocktower');
  const mockserverBin = path.join(binDir, 'mockserver');

  fs.mkdirSync(binDir, { recursive: true });

  runCommandSync('npm', ['run', 'build'], FRONTEND_DIR);

  if (!fs.existsSync(path.join(frontendDistDir, 'index.html'))) {
    throw new Error(`Expected built frontend at ${path.join(frontendDistDir, 'index.html')}`);
  }

  restoreWebuiDist(WEBUI_DIST_DIR);
  try {
    for (const entry of fs.readdirSync(frontendDistDir)) {
      fs.cpSync(path.join(frontendDistDir, entry), path.join(WEBUI_DIST_DIR, entry), {
        recursive: true,
      });
    }

    runCommandSync('go', ['build', '-o', clocktowerBin, './cmd/clocktower'], BACKEND_DIR);
    runCommandSync('go', ['build', '-o', mockserverBin, './cmd/mockserver'], BACKEND_DIR);
  } finally {
    restoreWebuiDist(WEBUI_DIST_DIR);
  }

  return { clocktowerBin, mockserverBin };
}

export function allocatePort(): Promise<number> {
  return new Promise<number>((resolve, reject) => {
    const server = net.createServer();
    server.unref();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const address = server.address();
      if (!address || typeof address === 'string') {
        server.close(() => reject(new Error('Failed to allocate ephemeral TCP port')));
        return;
      }
      const { port } = address;
      server.close((closeErr) => {
        if (closeErr) {
          reject(closeErr);
          return;
        }
        resolve(port);
      });
    });
  });
}

function updateJsonTimestamp(filePath: string, field: string, isoTimestamp: string): void {
  const raw = fs.readFileSync(filePath, 'utf8');
  const parsed = JSON.parse(raw) as Record<string, unknown>;
  parsed[field] = isoTimestamp;
  fs.writeFileSync(filePath, `${JSON.stringify(parsed, null, 2)}\n`, 'utf8');
}

export function prepareTempFixtures(tmpDir: string): PreparedFixtures {
  const fixturesRoot = path.join(tmpDir, 'fixtures');
  fs.mkdirSync(fixturesRoot, { recursive: true });

  const servicesYamlPath = path.join(fixturesRoot, 'services.yaml');
  const iconsDir = path.join(fixturesRoot, 'icons');
  const customCssPath = path.join(fixturesRoot, 'custom.css');
  const statusDir = path.join(fixturesRoot, 'status');

  fs.cpSync(path.join(FIXTURES_DIR, 'services.yaml'), servicesYamlPath);
  fs.cpSync(path.join(FIXTURES_DIR, 'icons'), iconsDir, { recursive: true });
  fs.cpSync(path.join(FIXTURES_DIR, 'custom.css'), customCssPath);
  fs.cpSync(path.join(FIXTURES_DIR, 'status'), statusDir, { recursive: true });

  const nowIso = new Date().toISOString();
  const mediaDir = path.join(statusDir, 'media');
  const securityOkPath = path.join(statusDir, 'security-ok.json');
  const backupsOkPath = path.join(statusDir, 'backups-ok.json');
  const updatesOkPath = path.join(statusDir, 'updates-ok.json');
  const degradedSecurityActiveBansPath = path.join(
    statusDir,
    'degraded',
    'security-active-bans.json',
  );
  const degradedSecurityMalformedPath = path.join(statusDir, 'degraded', 'security-malformed.json');
  const degradedBackupsStalePath = path.join(statusDir, 'degraded', 'backups-stale.json');
  const degradedUpdatesPendingPath = path.join(statusDir, 'degraded', 'updates-pending.json');

  // Refresh timestamps on happy-path & active-alert fixtures so tests remain date-independent.
  // Intentionally leave degraded/backups-stale.json untouched to exercise sourceState: "stale".
  updateJsonTimestamp(path.join(mediaDir, 'alice.json'), 'lastUpdated', nowIso);
  updateJsonTimestamp(securityOkPath, 'generatedAt', nowIso);
  updateJsonTimestamp(backupsOkPath, 'generatedAt', nowIso);
  updateJsonTimestamp(updatesOkPath, 'generatedAt', nowIso);
  updateJsonTimestamp(degradedSecurityActiveBansPath, 'generatedAt', nowIso);
  updateJsonTimestamp(degradedUpdatesPendingPath, 'generatedAt', nowIso);

  return {
    rootDir: fixturesRoot,
    servicesYamlPath,
    iconsDir,
    customCssPath,
    statusDir,
    mediaDir,
    securityOkPath,
    backupsOkPath,
    updatesOkPath,
    degradedSecurityActiveBansPath,
    degradedSecurityMalformedPath,
    degradedBackupsStalePath,
    degradedUpdatesPendingPath,
    authDir: path.join(FIXTURES_DIR, 'auth'),
    dockerContainersPath: path.join(FIXTURES_DIR, 'docker', 'containers.json'),
    weatherFilePath: path.join(FIXTURES_DIR, 'weather', 'openmeteo-forecast.json'),
    telemetryJsonPath: path.join(FIXTURES_DIR, 'telemetry', 'host-metrics.json'),
  };
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, ms);
  });
}

function attachLogCollector(child: ChildProcess): () => string {
  const chunks: string[] = [];
  const append = (label: string, data: Buffer | string) => {
    const text = String(data);
    chunks.push(`[${label}] ${text}`);
    if (chunks.length > 400) {
      chunks.splice(0, chunks.length - 400);
    }
  };
  child.stdout?.on('data', (data: Buffer) => append('stdout', data));
  child.stderr?.on('data', (data: Buffer) => append('stderr', data));
  return () => chunks.join('');
}

async function stopChildProcess(child: ChildProcess, timeoutMs = 5_000): Promise<void> {
  if (child.exitCode !== null || child.signalCode !== null) {
    return;
  }

  await new Promise<void>((resolve) => {
    let settled = false;
    const finish = () => {
      if (!settled) {
        settled = true;
        clearTimeout(killTimer);
        resolve();
      }
    };

    child.once('exit', finish);
    child.once('close', finish);

    const killTimer = setTimeout(() => {
      if (child.exitCode === null && child.signalCode === null) {
        child.kill('SIGKILL');
      }
    }, timeoutMs);

    child.kill('SIGTERM');
  });
}

async function waitForHealthz(
  name: string,
  healthzUrl: string,
  child: ChildProcess,
  getLogs: () => string,
  timeoutMs = 15_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs;

  while (Date.now() < deadline) {
    if (child.exitCode !== null || child.signalCode !== null) {
      throw new Error(
        `${name} exited prematurely (code=${String(child.exitCode)}, signal=${String(child.signalCode)})\n${getLogs()}`,
      );
    }

    try {
      const res = await fetch(healthzUrl, { signal: AbortSignal.timeout(1_500) });
      if (res.status === 200) {
        return;
      }
    } catch {
      // Server still starting up
    }

    await sleep(100);
  }

  await stopChildProcess(child);
  throw new Error(
    `${name} did not become healthy at ${healthzUrl} within ${timeoutMs}ms\n${getLogs()}`,
  );
}

export async function startMockServer(opts: StartMockServerOptions): Promise<ManagedServer> {
  const fixturesRoot = opts.fixturesRoot ?? FIXTURES_DIR;
  const baseUrl = `http://127.0.0.1:${opts.port}`;
  const args = [
    '--addr',
    `127.0.0.1:${opts.port}`,
    '--issuer-url',
    baseUrl,
    '--auth-dir',
    path.join(fixturesRoot, 'auth'),
    '--docker-containers',
    path.join(fixturesRoot, 'docker', 'containers.json'),
    '--weather-file',
    path.join(fixturesRoot, 'weather', 'openmeteo-forecast.json'),
    '--client-id',
    'clocktower-oidc',
    '--redirect-uri',
    'http://127.0.0.1:1/auth/callback',
  ];

  const child = spawn(opts.binPath, args, {
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  const getLogs = attachLogCollector(child);

  await waitForHealthz('mockserver', `${baseUrl}/healthz`, child, getLogs);

  return {
    baseUrl,
    port: opts.port,
    process: child,
    getLogs,
    stop: () => stopChildProcess(child),
  };
}

function buildSanitizedBaseEnv(): NodeJS.ProcessEnv {
  const cleanEnv: NodeJS.ProcessEnv = {};
  for (const [key, value] of Object.entries(process.env)) {
    if (!key.startsWith('CLOCKTOWER_') && value !== undefined) {
      cleanEnv[key] = value;
    }
  }
  return cleanEnv;
}

export async function startClocktower(opts: StartClocktowerOptions): Promise<ManagedServer> {
  const baseUrl = `http://127.0.0.1:${opts.port}`;
  const env: NodeJS.ProcessEnv = {
    ...buildSanitizedBaseEnv(),
    CLOCKTOWER_ADDR: `127.0.0.1:${opts.port}`,
    CLOCKTOWER_AUTH_MODE: 'forward_auth',
    CLOCKTOWER_ADMIN_GROUP: opts.adminGroup ?? 'admins',
    CLOCKTOWER_SERVICES_CONFIG_PATH: opts.servicesConfigPath,
    CLOCKTOWER_ICONS_DIR: opts.iconsDir,
    CLOCKTOWER_DOCKER_PROXY_URL: opts.dockerProxyUrl,
    CLOCKTOWER_DOCKER_CACHE_TTL: opts.dockerCacheTtl ?? '15s',
    CLOCKTOWER_TELEMETRY_JSON_PATH: opts.telemetryJsonPath,
    CLOCKTOWER_WEATHER_URL: opts.weatherUrl,
    CLOCKTOWER_WEATHER_LAT: opts.weatherLat ?? '40.7128',
    CLOCKTOWER_WEATHER_LON: opts.weatherLon ?? '-74.0060',
    CLOCKTOWER_WEATHER_LOCATION_NAME: opts.weatherLocationName ?? 'Home Server',
    CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR: opts.mediaHighlightsDir,
    CLOCKTOWER_MEDIA_STATS_URL: opts.mediaStatsUrl ?? 'https://stats.home.example.test',
    CLOCKTOWER_MEDIA_WRAPPED_URL: opts.mediaWrappedUrl ?? 'https://stats.home.example.test/wrapped',
    CLOCKTOWER_SECURITY_STATUS_PATH: opts.securityStatusPath,
    CLOCKTOWER_BACKUP_STATUS_PATH: opts.backupStatusPath,
    CLOCKTOWER_UPDATES_STATUS_PATH: opts.updatesStatusPath,
    CLOCKTOWER_UPDATES_TRIGGER_PATH: opts.updatesTriggerPath,
    CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN: opts.updatesTriggerCooldown ?? '60s',
    CLOCKTOWER_ADMIN_METRICS_URL: opts.adminMetricsUrl ?? 'https://metrics.home.example.test',
    CLOCKTOWER_ADMIN_LOGS_URL: opts.adminLogsUrl ?? 'https://logs.home.example.test',
    ...(opts.customCssPath !== undefined ? { CLOCKTOWER_CUSTOM_CSS_PATH: opts.customCssPath } : {}),
    ...(opts.extraEnv ?? {}),
  };

  const child = spawn(opts.binPath, [], {
    env,
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  const getLogs = attachLogCollector(child);

  await waitForHealthz('clocktower', `${baseUrl}/healthz`, child, getLogs);

  return {
    baseUrl,
    port: opts.port,
    process: child,
    getLogs,
    stop: () => stopChildProcess(child),
  };
}
