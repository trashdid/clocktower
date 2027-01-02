import { execFileSync, spawn, type ChildProcess } from 'node:child_process';
import crypto from 'node:crypto';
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
  widgetsDir: string;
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
  telemetryExtraJsonPath: string;
}

export interface ManagedServer {
  baseUrl: string;
  containerBaseUrl: string;
  port: number;
  process: ChildProcess | null;
  containerId?: string;
  getLogs: () => string;
  stop: () => Promise<void>;
}

export interface StartMockServerOptions {
  binPath: string;
  port: number;
  fixturesRoot?: string;
  widgetToken?: string;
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
  telemetryExtraJsonPath?: string;
  triggersDir?: string;
  weatherUrl: string;
  weatherLat?: string;
  weatherLon?: string;
  weatherLocationName?: string;
  mediaHighlightsDir: string;
  widgetsDir?: string;
  mediaStatsUrl?: string;
  mediaWrappedUrl?: string;
  securityStatusPath: string;
  backupStatusPath: string;
  updatesStatusPath: string;
  updatesTriggerPath: string;
  updatesTriggerCooldown?: string;
  prefsDir?: string;
  adminMetricsUrl?: string;
  adminLogsUrl?: string;
  adminGroup?: string;
  extraEnv?: Record<string, string>;
}

interface DockerOutsideOfDockerContext {
  hostWorkspaceRoot: string;
  bridgeIp: string;
}

let cachedDoodContext: DockerOutsideOfDockerContext | null | undefined;

export function getE2EContainerImage(): string | undefined {
  const image = process.env.CLOCKTOWER_E2E_IMAGE?.trim();
  return image ? image : undefined;
}

function detectDockerOutsideOfDocker(): DockerOutsideOfDockerContext | null {
  if (cachedDoodContext !== undefined) {
    return cachedDoodContext;
  }

  try {
    const selfId = os.hostname();
    const raw = execFileSync('docker', ['inspect', selfId], {
      stdio: ['ignore', 'pipe', 'ignore'],
      encoding: 'utf8',
    });
    const parsed = JSON.parse(raw) as Array<{
      Mounts?: Array<{ Source?: string; Destination?: string; Type?: string }>;
      NetworkSettings?: {
        Networks?: Record<string, { IPAddress?: string }>;
      };
    }>;
    const info = parsed[0];
    if (!info) {
      cachedDoodContext = null;
      return null;
    }

    const repoMount = (info.Mounts ?? []).find(
      (m) => m.Type === 'bind' && m.Destination === REPO_ROOT && Boolean(m.Source),
    );
    const bridgeIp = info.NetworkSettings?.Networks?.bridge?.IPAddress?.trim();

    if (repoMount?.Source && bridgeIp) {
      cachedDoodContext = {
        hostWorkspaceRoot: repoMount.Source,
        bridgeIp,
      };
      return cachedDoodContext;
    }
  } catch {
    // Running directly on host (e.g. GitHub Actions ubuntu-latest), not inside a devcontainer.
  }

  cachedDoodContext = null;
  return null;
}

function toDockerHostPath(localPath: string): string {
  const resolved = path.resolve(localPath);
  const dood = detectDockerOutsideOfDocker();
  if (!dood) {
    return resolved;
  }

  const rel = path.relative(REPO_ROOT, resolved);
  if (rel.startsWith('..') || path.isAbsolute(rel)) {
    throw new Error(
      `Container E2E bind path ${resolved} must live under ${REPO_ROOT} when running in Docker-outside-of-Docker`,
    );
  }

  const hostRoot = dood.hostWorkspaceRoot.replaceAll('\\', '/').replace(/\/+$/, '');
  const posixRel = rel.split(path.sep).join('/');
  return posixRel ? `${hostRoot}/${posixRel}` : hostRoot;
}

function chmodRecursiveWorldReadable(targetPath: string): void {
  const stat = fs.statSync(targetPath);
  if (stat.isDirectory()) {
    try {
      fs.chmodSync(targetPath, 0o755);
    } catch (err: unknown) {
      if ((err as { code?: string }).code !== 'EPERM') {
        throw err;
      }
      return;
    }
    for (const entry of fs.readdirSync(targetPath)) {
      chmodRecursiveWorldReadable(path.join(targetPath, entry));
    }
    return;
  }
  try {
    fs.chmodSync(targetPath, 0o644);
  } catch (err: unknown) {
    // Files written atomically by the nonroot container (UID 65532, mode 0600),
    // such as /triggers/* or /data/prefs/*.json, cannot be chmod'd by the test runner.
    if ((err as { code?: string }).code !== 'EPERM') {
      throw err;
    }
  }
}

export function readTriggerFile(server: ManagedServer, localPath: string): string {
  try {
    return fs.readFileSync(localPath, 'utf8');
  } catch (err: unknown) {
    const code = (err as { code?: string }).code;
    if (code !== 'EACCES' || !server.containerId) {
      throw err;
    }
    // Container runs as nonroot (UID 65532) writing 0600 atomic trigger files;
    // read via `docker cp` stream (512-byte POSIX tar header + file payload).
    const containerPath = `${server.containerId}:/triggers/${path.basename(localPath)}`;
    const tarBuf = execFileSync('docker', ['cp', containerPath, '-'], {
      cwd: REPO_ROOT,
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    if (tarBuf.length < 512) {
      throw new Error(`Unexpected short tar stream reading ${containerPath}`);
    }
    const sizeOctal = tarBuf.subarray(124, 136).toString('ascii').replace(/\0.*$/, '').trim();
    const size = Number.parseInt(sizeOctal, 8);
    if (!Number.isFinite(size) || size < 0 || 512 + size > tarBuf.length) {
      throw new Error(`Invalid tar size ${sizeOctal} reading ${containerPath}`);
    }
    return tarBuf.subarray(512, 512 + size).toString('utf8');
  }
}

export function createTempWorkspace(prefix = 'clocktower-e2e-'): string {
  if (getE2EContainerImage() && detectDockerOutsideOfDocker()) {
    const baseDir = path.join(REPO_ROOT, 'test-results');
    fs.mkdirSync(baseDir, { recursive: true });
    const dir = fs.mkdtempSync(path.join(baseDir, prefix));
    fs.chmodSync(dir, 0o755);
    return dir;
  }

  const dir = fs.mkdtempSync(path.join(os.tmpdir(), prefix));
  if (getE2EContainerImage()) {
    fs.chmodSync(dir, 0o755);
  }
  return dir;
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

function runCommandSync(cmd: string, args: string[], cwd: string): string {
  try {
    return execFileSync(cmd, args, {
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
  const binDir = path.join(tmpDir, 'bin');
  const clocktowerBin = path.join(binDir, 'clocktower');
  const mockserverBin = path.join(binDir, 'mockserver');

  fs.mkdirSync(binDir, { recursive: true });

  if (getE2EContainerImage()) {
    // Container-backed E2E tests the already-built Docker image; only build local mockserver.
    runCommandSync('go', ['build', '-o', mockserverBin, './cmd/mockserver'], BACKEND_DIR);
    return { clocktowerBin: '', mockserverBin };
  }

  const frontendDistDir = path.join(FRONTEND_DIR, 'dist');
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
  const telemetryDir = path.join(fixturesRoot, 'telemetry');

  fs.cpSync(path.join(FIXTURES_DIR, 'services.yaml'), servicesYamlPath);
  fs.cpSync(path.join(FIXTURES_DIR, 'icons'), iconsDir, { recursive: true });
  fs.cpSync(path.join(FIXTURES_DIR, 'custom.css'), customCssPath);
  fs.cpSync(path.join(FIXTURES_DIR, 'status'), statusDir, { recursive: true });
  fs.cpSync(path.join(FIXTURES_DIR, 'telemetry'), telemetryDir, { recursive: true });

  const nowIso = new Date().toISOString();
  const mediaDir = path.join(statusDir, 'media');
  const widgetsDir = path.join(statusDir, 'widgets');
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
  const telemetryJsonPath = path.join(telemetryDir, 'host-metrics.json');
  const telemetryExtraJsonPath = path.join(telemetryDir, 'host-metrics-extra.json');

  // Refresh timestamps on happy-path & active-alert fixtures so tests remain date-independent.
  // Intentionally leave degraded/backups-stale.json untouched to exercise sourceState: "stale".
  updateJsonTimestamp(telemetryExtraJsonPath, 'collectedAt', nowIso);
  updateJsonTimestamp(path.join(mediaDir, 'alice.json'), 'lastUpdated', nowIso);
  updateJsonTimestamp(securityOkPath, 'generatedAt', nowIso);
  updateJsonTimestamp(backupsOkPath, 'generatedAt', nowIso);
  updateJsonTimestamp(updatesOkPath, 'generatedAt', nowIso);
  updateJsonTimestamp(degradedSecurityActiveBansPath, 'generatedAt', nowIso);
  updateJsonTimestamp(degradedUpdatesPendingPath, 'generatedAt', nowIso);

  // Refresh timestamps on happy-path widget fixtures; leave stale-sample.json untouched.
  for (const rel of [
    'homelab-storage.json',
    path.join('jellyfin-continue', 'alice.json'),
    path.join('finance-snapshot', 'alice.json'),
    'admin-ops-queue.json',
    'restic-summary.json',
  ]) {
    const widgetFile = path.join(widgetsDir, rel);
    if (fs.existsSync(widgetFile)) {
      updateJsonTimestamp(widgetFile, 'updatedAt', nowIso);
    }
  }

  if (getE2EContainerImage()) {
    chmodRecursiveWorldReadable(fixturesRoot);
  }

  return {
    rootDir: fixturesRoot,
    servicesYamlPath,
    iconsDir,
    customCssPath,
    statusDir,
    mediaDir,
    widgetsDir,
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
    telemetryJsonPath,
    telemetryExtraJsonPath,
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
  child: ChildProcess | null,
  getLogs: () => string,
  timeoutMs = 15_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs;

  while (Date.now() < deadline) {
    if (child && (child.exitCode !== null || child.signalCode !== null)) {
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

  if (child) {
    await stopChildProcess(child);
  }
  throw new Error(
    `${name} did not become healthy at ${healthzUrl} within ${timeoutMs}ms\n${getLogs()}`,
  );
}

export async function startMockServer(opts: StartMockServerOptions): Promise<ManagedServer> {
  const fixturesRoot = opts.fixturesRoot ?? FIXTURES_DIR;
  const containerMode = Boolean(getE2EContainerImage());
  const dood = containerMode ? detectDockerOutsideOfDocker() : null;

  const listenAddr = containerMode ? `0.0.0.0:${opts.port}` : `127.0.0.1:${opts.port}`;
  const baseUrl = `http://127.0.0.1:${opts.port}`;
  let containerBaseUrl = baseUrl;
  if (containerMode) {
    containerBaseUrl = dood
      ? `http://${dood.bridgeIp}:${opts.port}`
      : `http://host.docker.internal:${opts.port}`;
  }

  const args = [
    '--addr',
    listenAddr,
    '--issuer-url',
    containerBaseUrl,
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
    ...(opts.widgetToken ? ['--widget-token', opts.widgetToken] : []),
  ];

  const child = spawn(opts.binPath, args, {
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  const getLogs = attachLogCollector(child);

  await waitForHealthz('mockserver', `${baseUrl}/healthz`, child, getLogs);

  return {
    baseUrl,
    containerBaseUrl,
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

async function startClocktowerContainer(
  image: string,
  opts: StartClocktowerOptions,
): Promise<ManagedServer> {
  const dood = detectDockerOutsideOfDocker();
  const containerName = `clocktower-e2e-${crypto.randomBytes(6).toString('hex')}`;

  // Deduplicate read-only parent directory mounts so live edits & not-yet-created files
  // (e.g. Scenario 4 custom.css, Scenario 3 mutable security.json) reload cleanly.
  const roDirToContainer = new Map<string, string>();
  const mountArgs: string[] = [];

  const mountRoDir = (localDir: string): string => {
    const resolvedDir = path.resolve(localDir);
    const existing = roDirToContainer.get(resolvedDir);
    if (existing) {
      return existing;
    }
    fs.mkdirSync(resolvedDir, { recursive: true });
    chmodRecursiveWorldReadable(resolvedDir);
    const target = `/ct-ro-${roDirToContainer.size}`;
    roDirToContainer.set(resolvedDir, target);
    mountArgs.push(
      '--mount',
      `type=bind,source=${toDockerHostPath(resolvedDir)},target=${target},readonly`,
    );
    return target;
  };

  const mountRoFile = (localFilePath: string): string => {
    const resolvedFile = path.resolve(localFilePath);
    const containerDir = mountRoDir(path.dirname(resolvedFile));
    return path.posix.join(containerDir, path.basename(resolvedFile));
  };

  const triggerHostDir = path.resolve(path.dirname(opts.updatesTriggerPath));
  fs.mkdirSync(triggerHostDir, { recursive: true });
  fs.chmodSync(triggerHostDir, 0o777);
  mountArgs.push(
    '--mount',
    `type=bind,source=${toDockerHostPath(triggerHostDir)},target=/triggers`,
  );

  let containerPrefsDir: string | undefined;
  if (opts.prefsDir) {
    const prefsHostDir = path.resolve(opts.prefsDir);
    fs.mkdirSync(prefsHostDir, { recursive: true });
    fs.chmodSync(prefsHostDir, 0o777);
    mountArgs.push(
      '--mount',
      `type=bind,source=${toDockerHostPath(prefsHostDir)},target=/data/prefs`,
    );
    containerPrefsDir = '/data/prefs';
  }

  const containerServicesPath = mountRoFile(opts.servicesConfigPath);
  const containerIconsDir = mountRoDir(opts.iconsDir);
  const containerTelemetryPath = mountRoFile(opts.telemetryJsonPath);
  const containerTelemetryExtraPath = opts.telemetryExtraJsonPath
    ? mountRoFile(opts.telemetryExtraJsonPath)
    : undefined;
  const containerMediaDir = mountRoDir(opts.mediaHighlightsDir);
  const containerWidgetsDir = opts.widgetsDir ? mountRoDir(opts.widgetsDir) : undefined;
  const containerSecurityPath = mountRoFile(opts.securityStatusPath);
  const containerBackupPath = mountRoFile(opts.backupStatusPath);
  const containerUpdatesPath = mountRoFile(opts.updatesStatusPath);
  const containerTriggerPath = path.posix.join('/triggers', path.basename(opts.updatesTriggerPath));
  const containerCustomCssPath =
    opts.customCssPath !== undefined ? mountRoFile(opts.customCssPath) : undefined;

  const containerEnv: Record<string, string> = {
    CLOCKTOWER_ADDR: ':3000',
    CLOCKTOWER_AUTH_MODE: 'forward_auth',
    CLOCKTOWER_ADMIN_GROUP: opts.adminGroup ?? 'admins',
    CLOCKTOWER_SERVICES_CONFIG_PATH: containerServicesPath,
    CLOCKTOWER_ICONS_DIR: containerIconsDir,
    CLOCKTOWER_DOCKER_PROXY_URL: opts.dockerProxyUrl,
    CLOCKTOWER_DOCKER_CACHE_TTL: opts.dockerCacheTtl ?? '15s',
    CLOCKTOWER_TELEMETRY_JSON_PATH: containerTelemetryPath,
    ...(containerTelemetryExtraPath
      ? { CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH: containerTelemetryExtraPath }
      : {}),
    CLOCKTOWER_TRIGGERS_DIR: '/triggers',
    CLOCKTOWER_WEATHER_URL: opts.weatherUrl,
    CLOCKTOWER_WEATHER_LAT: opts.weatherLat ?? '40.7128',
    CLOCKTOWER_WEATHER_LON: opts.weatherLon ?? '-74.0060',
    CLOCKTOWER_WEATHER_LOCATION_NAME: opts.weatherLocationName ?? 'Home Server',
    CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR: containerMediaDir,
    ...(containerWidgetsDir ? { CLOCKTOWER_WIDGETS_DIR: containerWidgetsDir } : {}),
    CLOCKTOWER_MEDIA_STATS_URL: opts.mediaStatsUrl ?? 'https://stats.home.example.test',
    CLOCKTOWER_MEDIA_WRAPPED_URL: opts.mediaWrappedUrl ?? 'https://stats.home.example.test/wrapped',
    CLOCKTOWER_SECURITY_STATUS_PATH: containerSecurityPath,
    CLOCKTOWER_BACKUP_STATUS_PATH: containerBackupPath,
    CLOCKTOWER_UPDATES_STATUS_PATH: containerUpdatesPath,
    CLOCKTOWER_UPDATES_TRIGGER_PATH: containerTriggerPath,
    CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN: opts.updatesTriggerCooldown ?? '60s',
    ...(containerPrefsDir ? { CLOCKTOWER_PREFS_DIR: containerPrefsDir } : {}),
    CLOCKTOWER_ADMIN_METRICS_URL: opts.adminMetricsUrl ?? 'https://metrics.home.example.test',
    CLOCKTOWER_ADMIN_LOGS_URL: opts.adminLogsUrl ?? 'https://logs.home.example.test',
    ...(containerCustomCssPath !== undefined
      ? { CLOCKTOWER_CUSTOM_CSS_PATH: containerCustomCssPath }
      : {}),
    ...(opts.extraEnv ?? {}),
  };

  const dockerArgs = [
    'run',
    '-d',
    '--rm',
    '--name',
    containerName,
    '--read-only',
    '--cap-drop',
    'ALL',
    '--security-opt',
    'no-new-privileges:true',
    '--tmpfs',
    '/tmp:noexec,nosuid,size=16m',
  ];

  if (!dood) {
    dockerArgs.push('--add-host', 'host.docker.internal:host-gateway');
    dockerArgs.push('-p', `127.0.0.1:${opts.port}:3000`);
  }

  dockerArgs.push(...mountArgs);

  for (const [key, value] of Object.entries(containerEnv)) {
    dockerArgs.push('-e', `${key}=${value}`);
  }

  dockerArgs.push(image);

  const containerId = runCommandSync('docker', dockerArgs, REPO_ROOT).trim();

  const getLogs = (): string => {
    try {
      return execFileSync('docker', ['logs', containerName], {
        stdio: ['ignore', 'pipe', 'pipe'],
        encoding: 'utf8',
      });
    } catch {
      return '';
    }
  };

  const stop = async (): Promise<void> => {
    try {
      execFileSync('docker', ['rm', '-f', containerName], {
        stdio: 'ignore',
      });
    } catch {
      // Container already stopped/removed
    }
  };

  let baseUrl = `http://127.0.0.1:${opts.port}`;
  let targetPort = opts.port;

  try {
    if (dood) {
      const containerIp = runCommandSync(
        'docker',
        [
          'inspect',
          '--format',
          '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}',
          containerName,
        ],
        REPO_ROOT,
      ).trim();
      if (!containerIp) {
        throw new Error(`Could not determine bridge IP for container ${containerName}`);
      }
      baseUrl = `http://${containerIp}:3000`;
      targetPort = 3000;
    }

    await waitForHealthz(`clocktower(${image})`, `${baseUrl}/healthz`, null, getLogs);

    // Also verify built-in distroless --healthcheck probe succeeds inside container.
    runCommandSync(
      'docker',
      ['exec', containerName, '/usr/local/bin/clocktower', '--healthcheck'],
      REPO_ROOT,
    );
  } catch (err) {
    await stop();
    throw err;
  }

  return {
    baseUrl,
    containerBaseUrl: baseUrl,
    port: targetPort,
    process: null,
    containerId,
    getLogs,
    stop,
  };
}

export async function startClocktower(opts: StartClocktowerOptions): Promise<ManagedServer> {
  const containerImage = getE2EContainerImage();
  if (containerImage) {
    return startClocktowerContainer(containerImage, opts);
  }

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
    ...(opts.telemetryExtraJsonPath
      ? { CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH: opts.telemetryExtraJsonPath }
      : {}),
    CLOCKTOWER_TRIGGERS_DIR: opts.triggersDir ?? path.dirname(opts.updatesTriggerPath),
    CLOCKTOWER_WEATHER_URL: opts.weatherUrl,
    CLOCKTOWER_WEATHER_LAT: opts.weatherLat ?? '40.7128',
    CLOCKTOWER_WEATHER_LON: opts.weatherLon ?? '-74.0060',
    CLOCKTOWER_WEATHER_LOCATION_NAME: opts.weatherLocationName ?? 'Home Server',
    CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR: opts.mediaHighlightsDir,
    ...(opts.widgetsDir ? { CLOCKTOWER_WIDGETS_DIR: opts.widgetsDir } : {}),
    CLOCKTOWER_MEDIA_STATS_URL: opts.mediaStatsUrl ?? 'https://stats.home.example.test',
    CLOCKTOWER_MEDIA_WRAPPED_URL: opts.mediaWrappedUrl ?? 'https://stats.home.example.test/wrapped',
    CLOCKTOWER_SECURITY_STATUS_PATH: opts.securityStatusPath,
    CLOCKTOWER_BACKUP_STATUS_PATH: opts.backupStatusPath,
    CLOCKTOWER_UPDATES_STATUS_PATH: opts.updatesStatusPath,
    CLOCKTOWER_UPDATES_TRIGGER_PATH: opts.updatesTriggerPath,
    CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN: opts.updatesTriggerCooldown ?? '60s',
    ...(opts.prefsDir ? { CLOCKTOWER_PREFS_DIR: opts.prefsDir } : {}),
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
    containerBaseUrl: baseUrl,
    port: opts.port,
    process: child,
    getLogs,
    stop: () => stopChildProcess(child),
  };
}

export function rewriteMockWidgetOrigin(
  servicesYamlPath: string,
  widgetsDir: string,
  mockBaseUrl: string,
): void {
  const servicesRaw = fs.readFileSync(servicesYamlPath, 'utf8');
  fs.writeFileSync(
    servicesYamlPath,
    servicesRaw.replaceAll('http://mockserver:18080', mockBaseUrl),
    'utf8',
  );

  const jellyfinAlicePath = path.join(widgetsDir, 'jellyfin-continue', 'alice.json');
  if (fs.existsSync(jellyfinAlicePath)) {
    const aliceRaw = fs.readFileSync(jellyfinAlicePath, 'utf8');
    fs.writeFileSync(
      jellyfinAlicePath,
      aliceRaw.replaceAll('http://mockserver:18080', mockBaseUrl),
      'utf8',
    );
  }
}
