import React from 'react';
import { Bot, Clock, Maximize2 } from 'lucide-react';
import { formatAgentLabel, formatAgentTooltip, formatCount } from '../lib/format';
import type { Todo } from '../types/todo';
import { QuickCreateBar } from './QuickCreateBar';

interface MiniStickyViewProps {
  todos: Todo[];
  knownAgents: string[];
  agentRemarks: Record<string, string>;
  currentAgentId: string;
  busy: boolean;
  quickInputRef: React.RefObject<HTMLInputElement | null>;
  onCreate: (title: string, notes: string, ownerAgent: string, status: string) => Promise<boolean>;
  onComplete: (todo: Todo) => Promise<void>;
  onExpand: () => void;
}

export const MiniStickyView: React.FC<MiniStickyViewProps> = ({
  todos,
  knownAgents,
  agentRemarks,
  currentAgentId,
  busy,
  quickInputRef,
  onCreate,
  onComplete,
  onExpand,
}) => {
  const incomplete = todos.filter((t) => t.status !== 'done');
  const sorted = [...incomplete].sort((a, b) => {
    const rank = (s: Todo['status']) => (s === 'waiting' ? 0 : s === 'in_progress' ? 1 : 2);
    const diff = rank(a.status) - rank(b.status);
    if (diff !== 0) return diff;
    return a.created_at.localeCompare(b.created_at);
  });
  const topThree = sorted.slice(0, 3);
  const remaining = Math.max(0, sorted.length - topThree.length);

  return (
    <div className="sticky-scroll flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto px-2.5 py-2">
      <QuickCreateBar
        inputRef={quickInputRef}
        knownAgents={knownAgents}
        agentRemarks={agentRemarks}
        busy={busy}
        compact
        onCreate={onCreate}
      />

      {topThree.length === 0 ? (
        <div
          className="flex flex-1 items-center justify-between gap-2 rounded-lg border border-dashed px-2.5 py-1.5 text-[11px]"
          style={{
            borderColor: 'var(--paper-border-strong)',
            backgroundColor: 'var(--paper-card)',
            color: 'var(--paper-ink-muted)',
          }}
        >
          <span>当前无未完成待办</span>
          <button
            type="button"
            onClick={onExpand}
            className="pressable no-drag inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-0.5 text-[10.5px] font-medium"
            style={{
              backgroundColor: 'var(--paper-accent-soft)',
              color: 'var(--paper-accent)',
            }}
          >
            <Maximize2 className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
            <span>展开</span>
          </button>
        </div>
      ) : (
        <ul className="space-y-1">
          {topThree.map((todo) => {
            const isOwnedByOther = Boolean(todo.owner_agent && todo.owner_agent !== currentAgentId);
            const isWaiting = todo.status === 'waiting';
            const isInProgress = todo.status === 'in_progress';
            const accentLeft = isWaiting
              ? 'var(--paper-waiting)'
              : isInProgress
                ? 'var(--paper-accent)'
                : 'var(--paper-border-strong)';
            return (
              <li
                key={todo.id}
                className="flex items-center gap-2 rounded-lg border py-1 pr-2 pl-2 text-[11.5px]"
                style={{
                  backgroundColor: 'var(--paper-card)',
                  borderColor: isWaiting
                    ? 'var(--paper-waiting-ring)'
                    : 'var(--paper-border-strong)',
                  borderLeftWidth: '2.5px',
                  borderLeftColor: accentLeft,
                }}
              >
                <button
                  type="button"
                  disabled={busy || isOwnedByOther}
                  onClick={() => void onComplete(todo)}
                  title={
                    isOwnedByOther
                      ? `由 ${todo.owner_agent} 认领，不可直接完成`
                      : '点击标记完成'
                  }
                  aria-label={`完成 ${todo.title}`}
                  className="hover-surface pressable-icon no-drag flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px] border disabled:cursor-not-allowed disabled:opacity-45"
                  style={{
                    borderColor: isWaiting
                      ? 'var(--paper-waiting)'
                      : isInProgress
                        ? 'var(--paper-accent)'
                        : 'var(--paper-border-strong)',
                  }}
                />
                <span
                  className="min-w-0 flex-1 truncate font-medium"
                  style={{ color: 'var(--paper-ink)' }}
                  title={todo.title}
                >
                  {todo.title}
                </span>
                {isWaiting && (
                  <span
                    className="inline-flex shrink-0 items-center gap-0.5 rounded-full px-1.5 py-0.5 text-[9.5px] font-medium whitespace-nowrap"
                    style={{
                      backgroundColor: 'var(--paper-waiting-soft)',
                      color: 'var(--paper-waiting)',
                    }}
                  >
                    <Clock className="h-2.5 w-2.5 shrink-0" strokeWidth={2.2} aria-hidden="true" />
                    <span>待确认</span>
                  </span>
                )}
                {todo.owner_agent && (
                  <span
                    className="inline-flex max-w-[96px] shrink-0 items-center gap-0.5 truncate rounded px-1 py-0.5 text-[9.5px]"
                    style={{
                      backgroundColor: 'var(--paper-elevated)',
                      color: 'var(--paper-ink-muted)',
                    }}
                    title={formatAgentTooltip(todo.owner_agent, agentRemarks)}
                  >
                    <Bot className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
                    <span className="truncate">
                      {formatAgentLabel(todo.owner_agent, agentRemarks)}
                    </span>
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      )}

      {remaining > 0 && (
        <div className="flex items-center justify-end">
          <button
            type="button"
            onClick={onExpand}
            className="pressable no-drag inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10.5px] font-medium hover:underline"
            style={{ color: 'var(--paper-accent)' }}
          >
            <Maximize2 className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
            <span className="font-mono-tabular">还有 {formatCount(remaining)} 条待办，展开查看</span>
          </button>
        </div>
      )}
    </div>
  );
};
