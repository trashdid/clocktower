import * as Dialog from '@radix-ui/react-dialog';
import { AlertTriangle, CheckCircle2, Clock, Play, RefreshCw, Terminal, X } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { ApiError } from '../api/client';
import type { AdminAction, AdminActionTriggerResponse } from '../api/types';
import { formatDateTime } from '../utils/formatters';
import { Button, IconButton, SectionHeading } from './ui';

export interface AdminActionsPanelProps {
  actions: AdminAction[];
  onTriggerAction: (id: string) => Promise<AdminActionTriggerResponse>;
  burstActionId?: string | null;
  pendingActionId?: string | null;
  onClearPendingAction?: () => void;
}

type ActionFeedback = {
  actionId: string;
  label: string;
  kind: 'accepted' | 'cooldown' | 'error';
  message: string;
  requestedAt?: string;
};

function formatCooldown(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) {
    return '0s';
  }
  if (seconds % 60 === 0) {
    return `${seconds / 60}m`;
  }
  return `${seconds}s`;
}

export function AdminActionsPanel({
  actions,
  onTriggerAction,
  burstActionId = null,
  pendingActionId = null,
  onClearPendingAction,
}: AdminActionsPanelProps) {
  const [triggeringId, setTriggeringId] = useState<string | null>(null);
  const [confirmAction, setConfirmAction] = useState<AdminAction | null>(null);
  const [feedback, setFeedback] = useState<ActionFeedback | null>(null);

  const executeTrigger = useCallback(
    async (action: AdminAction) => {
      if (triggeringId !== null) {
        return;
      }
      setTriggeringId(action.id);
      try {
        const res = await onTriggerAction(action.id);
        setFeedback({
          actionId: action.id,
          label: action.label,
          kind: 'accepted',
          message: res.message || `${action.label} trigger accepted.`,
          requestedAt: res.requestedAt,
        });
      } catch (err: unknown) {
        if (err instanceof ApiError && err.status === 429) {
          setFeedback({
            actionId: action.id,
            label: action.label,
            kind: 'cooldown',
            message: err.message || 'Action cooldown is active; please wait before retrying.',
          });
        } else {
          setFeedback({
            actionId: action.id,
            label: action.label,
            kind: 'error',
            message: err instanceof Error ? err.message : `Unable to trigger ${action.label}.`,
          });
        }
      } finally {
        setTriggeringId(null);
      }
    },
    [onTriggerAction, triggeringId],
  );

  const handleActionClick = useCallback(
    (action: AdminAction) => {
      if (action.confirm) {
        setConfirmAction(action);
        return;
      }
      void executeTrigger(action);
    },
    [executeTrigger],
  );

  // Support triggering an action selected from CommandPalette while preserving confirm dialogs.
  useEffect(() => {
    if (!pendingActionId) {
      return;
    }
    const matched = actions.find((a) => a.id === pendingActionId);
    onClearPendingAction?.();
    if (!matched) {
      return;
    }
    if (matched.confirm) {
      setConfirmAction(matched);
    } else {
      void executeTrigger(matched);
    }
  }, [pendingActionId, actions, onClearPendingAction, executeTrigger]);

  if (actions.length === 0) {
    return null;
  }

  return (
    <section
      data-ct-admin-actions=""
      aria-label="Admin trigger actions"
      className="flex flex-col gap-3 border-t border-[var(--ct-border-subtle)] pt-5"
    >
      <SectionHeading as="h3" accent="secondary" count={actions.length}>
        Host Actions
      </SectionHeading>

      {feedback && (
        <div
          role={feedback.kind === 'error' ? 'alert' : 'status'}
          data-ct-action-feedback={feedback.kind}
          data-ct-action-feedback-id={feedback.actionId}
          className={`ct-admin-alert flex items-start gap-2.5 p-3 text-xs ${
            feedback.kind === 'accepted'
              ? 'ct-admin-alert-ok'
              : feedback.kind === 'cooldown'
                ? 'ct-admin-alert-warn'
                : 'ct-admin-alert-error'
          }`.trim()}
        >
          {feedback.kind === 'accepted' ? (
            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          ) : feedback.kind === 'cooldown' ? (
            <Clock className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          ) : (
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          )}
          <div className="min-w-0">
            <span className="font-medium">
              {feedback.kind === 'accepted'
                ? `${feedback.label} accepted: `
                : feedback.kind === 'cooldown'
                  ? `${feedback.label} cooldown: `
                  : `${feedback.label} failed: `}
            </span>
            <span>{feedback.message}</span>
            {feedback.kind === 'accepted' && feedback.requestedAt && (
              <span
                data-ct-mono=""
                style={{ color: 'var(--ct-text-muted)' }}
                className="ml-2 text-[11px]"
              >
                ({formatDateTime(feedback.requestedAt)})
              </span>
            )}
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
        {actions.map((action) => {
          const isBusy = triggeringId === action.id || burstActionId === action.id;
          return (
            <div
              key={action.id}
              data-ct-admin-action-card={action.id}
              className="ct-admin-panel flex items-center justify-between gap-3 px-4 py-3"
            >
              <div className="flex min-w-0 items-start gap-2.5">
                <span
                  style={{ color: 'var(--ct-accent-secondary)' }}
                  className="ct-icon-pedestal mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center"
                  aria-hidden="true"
                >
                  <Terminal className="h-3.5 w-3.5" aria-hidden="true" />
                </span>
                <div className="min-w-0">
                  <div
                    style={{ color: 'var(--ct-text-primary)' }}
                    className="truncate text-xs font-semibold"
                  >
                    {action.label}
                  </div>
                  {action.description && (
                    <p
                      style={{ color: 'var(--ct-text-secondary)' }}
                      className="mt-0.5 text-[11px] leading-relaxed"
                    >
                      {action.description}
                    </p>
                  )}
                  <div
                    data-ct-mono=""
                    style={{ color: 'var(--ct-text-muted)' }}
                    className="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-[11px]"
                  >
                    <span>Cooldown {formatCooldown(action.cooldownSeconds)}</span>
                    {action.lastTriggeredAt && (
                      <span>Last {formatDateTime(action.lastTriggeredAt)}</span>
                    )}
                  </div>
                </div>
              </div>

              <Button
                variant="secondary"
                size="sm"
                data-ct-admin-action={action.id}
                onClick={() => handleActionClick(action)}
                disabled={isBusy || triggeringId !== null}
                aria-busy={isBusy}
                className="shrink-0"
              >
                {isBusy ? (
                  <RefreshCw className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                ) : (
                  <Play className="h-3.5 w-3.5" aria-hidden="true" />
                )}
                <span>{isBusy ? 'Checking…' : 'Run'}</span>
              </Button>
            </div>
          );
        })}
      </div>

      {/* Confirmation dialog when action.confirm === true */}
      <Dialog.Root
        open={confirmAction !== null}
        onOpenChange={(open) => {
          if (!open) {
            setConfirmAction(null);
          }
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="ct-admin-modal-overlay fixed inset-0 z-50" />
          <Dialog.Content
            data-ct-admin-action-confirm=""
            className="ct-admin-modal fixed top-1/2 left-1/2 z-50 flex w-[calc(100vw-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 flex-col gap-4 p-5"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <Dialog.Title
                  style={{ color: 'var(--ct-text-primary)' }}
                  className="text-base leading-tight font-semibold"
                >
                  Confirm {confirmAction?.label}
                </Dialog.Title>
                <Dialog.Description
                  style={{ color: 'var(--ct-text-secondary)' }}
                  className="mt-1.5 text-xs leading-relaxed"
                >
                  {confirmAction?.description ||
                    'This will write a scoped host trigger file to start this admin action.'}
                </Dialog.Description>
              </div>
              <Dialog.Close asChild>
                <IconButton aria-label="Cancel action">
                  <X className="h-4 w-4" aria-hidden="true" />
                </IconButton>
              </Dialog.Close>
            </div>

            <div className="flex items-center justify-end gap-2">
              <Dialog.Close asChild>
                <Button variant="secondary" size="sm">
                  Cancel
                </Button>
              </Dialog.Close>
              <Button
                variant="primary"
                size="sm"
                data-ct-admin-action-confirm-btn=""
                onClick={() => {
                  const target = confirmAction;
                  setConfirmAction(null);
                  if (target) {
                    void executeTrigger(target);
                  }
                }}
              >
                <Play className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Run Action</span>
              </Button>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </section>
  );
}
