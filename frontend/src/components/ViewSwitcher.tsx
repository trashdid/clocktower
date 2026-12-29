import * as DropdownMenu from '@radix-ui/react-dropdown-menu';
import { Activity, Check, ChevronDown, HardDrive, LayoutGrid, Package, Shield } from 'lucide-react';
import type { AdminPillStatus } from '../utils/adminStatus';
import { ClocktowerMark } from './ClocktowerMark';

export type WorkspaceView = 'dashboard' | 'ops';
export type OpsTabId = 'vitals' | 'security' | 'backups' | 'updates';

export interface ViewSwitcherProps {
  activeView: WorkspaceView;
  activeOpsTab: OpsTabId;
  isAdmin: boolean;
  opsStatus?: AdminPillStatus;
  onSelectDashboard: () => void;
  onSelectOps: (tab: OpsTabId) => void;
}

function resolveStatusDotColor(status: AdminPillStatus | undefined): string | null {
  switch (status) {
    case 'error':
      return 'var(--ct-status-error)';
    case 'warn':
    case 'stale':
      return 'var(--ct-status-warn)';
    default:
      return null;
  }
}

export function ViewSwitcher({
  activeView,
  activeOpsTab,
  isAdmin,
  opsStatus,
  onSelectDashboard,
  onSelectOps,
}: ViewSwitcherProps) {
  const alertColor = resolveStatusDotColor(opsStatus);

  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <button
          type="button"
          data-ct-view-switcher=""
          aria-label="Switch Clocktower view"
          style={{ color: 'var(--ct-text-primary)' }}
          className="ct-view-switcher-trigger inline-flex min-w-0 cursor-pointer items-center gap-2 px-2 py-1 text-left"
        >
          <ClocktowerMark className="h-[18px] w-[18px]" />
          <span
            data-ct-mono=""
            style={{ color: 'var(--ct-text-primary)' }}
            className="truncate text-[10px] font-semibold tracking-[0.16em] uppercase"
          >
            {activeView === 'ops' ? 'SYSTEM & OPS' : 'CLOCKTOWER'}
          </span>
          {alertColor && (
            <span
              aria-hidden="true"
              style={{ backgroundColor: alertColor }}
              className="inline-block h-1.5 w-1.5 shrink-0 rounded-full"
            />
          )}
          <ChevronDown
            className="h-3 w-3 shrink-0"
            style={{ color: 'var(--ct-text-muted)' }}
            aria-hidden="true"
          />
        </button>
      </DropdownMenu.Trigger>

      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="start"
          sideOffset={6}
          data-ct-view-switcher-menu=""
          className="ct-dropdown-menu z-50 min-w-[236px] p-1.5"
        >
          <div
            data-ct-mono=""
            style={{ color: 'var(--ct-text-muted)' }}
            className="px-2.5 pt-1 pb-1.5 text-[9.5px] font-medium tracking-[0.14em] uppercase"
          >
            WORKSPACE VIEW
          </div>

          <DropdownMenu.Item
            onSelect={onSelectDashboard}
            data-ct-view-option="dashboard"
            className="ct-dropdown-item flex cursor-pointer items-center justify-between gap-3 px-2.5 py-2 text-xs outline-none"
          >
            <span className="flex min-w-0 items-center gap-2.5">
              <LayoutGrid
                className="h-3.5 w-3.5 shrink-0"
                style={{ color: 'var(--ct-accent-primary)' }}
                aria-hidden="true"
              />
              <span className="flex min-w-0 flex-col">
                <span style={{ color: 'var(--ct-text-primary)' }} className="font-medium">
                  Dashboard
                </span>
                <span style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
                  Services &amp; personal widgets
                </span>
              </span>
            </span>
            {activeView === 'dashboard' && (
              <Check
                className="h-3.5 w-3.5 shrink-0"
                style={{ color: 'var(--ct-accent-primary)' }}
                aria-hidden="true"
              />
            )}
          </DropdownMenu.Item>

          <DropdownMenu.Separator
            style={{ backgroundColor: 'var(--ct-border-subtle)' }}
            className="my-1.5 h-px"
          />

          <div
            data-ct-mono=""
            style={{ color: 'var(--ct-text-muted)' }}
            className="px-2.5 pt-1 pb-1.5 text-[9.5px] font-medium tracking-[0.14em] uppercase"
          >
            {isAdmin ? 'SYSTEM & OPERATIONS' : 'SYSTEM TELEMETRY'}
          </div>

          <DropdownMenu.Item
            onSelect={() => onSelectOps('vitals')}
            data-ct-view-option="ops-vitals"
            className="ct-dropdown-item flex cursor-pointer items-center justify-between gap-3 px-2.5 py-2 text-xs outline-none"
          >
            <span className="flex min-w-0 items-center gap-2.5">
              <Activity
                className="h-3.5 w-3.5 shrink-0"
                style={{ color: 'var(--ct-accent-primary)' }}
                aria-hidden="true"
              />
              <span className="flex min-w-0 flex-col">
                <span style={{ color: 'var(--ct-text-primary)' }} className="font-medium">
                  Host Vitals
                </span>
                <span style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
                  CPU, memory, storage &amp; network
                </span>
              </span>
            </span>
            {activeView === 'ops' && activeOpsTab === 'vitals' && (
              <Check
                className="h-3.5 w-3.5 shrink-0"
                style={{ color: 'var(--ct-accent-primary)' }}
                aria-hidden="true"
              />
            )}
          </DropdownMenu.Item>

          {isAdmin && (
            <>
              <DropdownMenu.Item
                onSelect={() => onSelectOps('security')}
                data-ct-view-option="ops-security"
                className="ct-dropdown-item flex cursor-pointer items-center justify-between gap-3 px-2.5 py-2 text-xs outline-none"
              >
                <span className="flex min-w-0 items-center gap-2.5">
                  <Shield
                    className="h-3.5 w-3.5 shrink-0"
                    style={{ color: 'var(--ct-accent-primary)' }}
                    aria-hidden="true"
                  />
                  <span className="flex min-w-0 flex-col">
                    <span style={{ color: 'var(--ct-text-primary)' }} className="font-medium">
                      Security &amp; IPS
                    </span>
                    <span style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
                      Fail2Ban, CrowdSec &amp; GeoIP2
                    </span>
                  </span>
                </span>
                {activeView === 'ops' && activeOpsTab === 'security' && (
                  <Check
                    className="h-3.5 w-3.5 shrink-0"
                    style={{ color: 'var(--ct-accent-primary)' }}
                    aria-hidden="true"
                  />
                )}
              </DropdownMenu.Item>

              <DropdownMenu.Item
                onSelect={() => onSelectOps('backups')}
                data-ct-view-option="ops-backups"
                className="ct-dropdown-item flex cursor-pointer items-center justify-between gap-3 px-2.5 py-2 text-xs outline-none"
              >
                <span className="flex min-w-0 items-center gap-2.5">
                  <HardDrive
                    className="h-3.5 w-3.5 shrink-0"
                    style={{ color: 'var(--ct-accent-tertiary)' }}
                    aria-hidden="true"
                  />
                  <span className="flex min-w-0 flex-col">
                    <span style={{ color: 'var(--ct-text-primary)' }} className="font-medium">
                      Backup &amp; DR
                    </span>
                    <span style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
                      Restic repos &amp; verify drill
                    </span>
                  </span>
                </span>
                {activeView === 'ops' && activeOpsTab === 'backups' && (
                  <Check
                    className="h-3.5 w-3.5 shrink-0"
                    style={{ color: 'var(--ct-accent-primary)' }}
                    aria-hidden="true"
                  />
                )}
              </DropdownMenu.Item>

              <DropdownMenu.Item
                onSelect={() => onSelectOps('updates')}
                data-ct-view-option="ops-updates"
                className="ct-dropdown-item flex cursor-pointer items-center justify-between gap-3 px-2.5 py-2 text-xs outline-none"
              >
                <span className="flex min-w-0 items-center gap-2.5">
                  <Package
                    className="h-3.5 w-3.5 shrink-0"
                    style={{ color: 'var(--ct-accent-secondary)' }}
                    aria-hidden="true"
                  />
                  <span className="flex min-w-0 flex-col">
                    <span style={{ color: 'var(--ct-text-primary)' }} className="font-medium">
                      Service Updates
                    </span>
                    <span style={{ color: 'var(--ct-text-muted)' }} className="text-[11px]">
                      Pending releases &amp; refresh check
                    </span>
                  </span>
                </span>
                {activeView === 'ops' && activeOpsTab === 'updates' && (
                  <Check
                    className="h-3.5 w-3.5 shrink-0"
                    style={{ color: 'var(--ct-accent-primary)' }}
                    aria-hidden="true"
                  />
                )}
              </DropdownMenu.Item>
            </>
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}
