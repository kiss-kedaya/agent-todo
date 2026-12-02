import React, { useState } from 'react';
import {
  Bot,
  CalendarClock,
  Check,
  CheckCheck,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Circle,
  CircleDot,
  Clock,
  Copy,
  Hand,
  History,
  PenLine,
  Pencil,
  Play,
  RotateCcw,
  ShieldAlert,
  Trash2,
} from 'lucide-react';
import { formatTimestamp, getStaleInfo } from '../lib/format';
import type { Todo, TodoEvent } from '../types/todo';

interface TimelineItemProps {
  todo: Todo;
  isFirst: boolean;
  isLast: boolean;
  currentAgentId: string;
  busy: boolean;
  onClaim: (todo: Todo, force: boolean) => Promise<void>;
  onConfirmWaiting: (todo: Todo) => Promise<void>;
  onToggleWaiting: (todo: Todo) => Promise<void>;
  onComplete: (todo: Todo, force: boolean) => Promise<void>;
  onReopen: (todo: Todo, force: boolean) => Promise<void>;
  onUpdate: (todo: Todo, title: string, notes: string) => Promise<void>;
  onDelete: (todo: Todo) => void;
  onCopyItem: (todo: Todo) => void;
  onLoadEvents: (todoId: string) => Promise<TodoEvent[]>;
}

const ACTION_LABELS: Record<string, string> = {
  create: '创建',
  claim: '认领',
  update: '更新',
  complete: '完成',
  reopen: '重开',
  delete: '删除',
};

export const TimelineItem: React.FC<TimelineItemProps> = ({
  todo,
  isFirst,
  isLast,
  currentAgentId,
  busy,
  onClaim,
  onConfirmWaiting,
  onToggleWaiting,
  onComplete,
  onReopen,
  onUpdate,
  onDelete,
  onCopyItem,
  onLoadEvents,
}) => {
  const [editing, setEditing] = useState(false);
  const [editTitle, setEditTitle] = useState(todo.title);
  const [editNotes, setEditNotes] = useState(todo.notes);
  const [confirmTakeover, setConfirmTakeover] = useState(false);
  const [eventsOpen, setEventsOpen] = useState(false);
  const [eventsLoading, setEventsLoading] = useState(false);
  const [events, setEvents] = useState<TodoEvent[] | null>(null);
  const [copiedId, setCopiedId] = useState(false);

  const isDone = todo.status === 'done';
  const isWaiting = todo.status === 'waiting';
  const isInProgress = todo.status === 'in_progress';
  const isUnclaimed = !todo.owner_agent;
  const isOwnedByMe = Boolean(todo.owner_agent && todo.owner_agent === currentAgentId);
  const isOwnedByOther = Boolean(todo.owner_agent && todo.owner_agent !== currentAgentId);
  const canModify = isUnclaimed || isOwnedByMe;

  const staleInfo = getStaleInfo(todo);

  const handleToggleEvents = async () => {
    if (eventsOpen) {
      setEventsOpen(false);
      return;
    }
    setEventsOpen(true);
    setEventsLoading(true);
    try {
      const list = await onLoadEvents(todo.id);
      setEvents(list);
    } finally {
      setEventsLoading(false);
    }
  };

  const handleSaveEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = editTitle.trim();
    if (!trimmed) return;
    await onUpdate(todo, trimmed, editNotes.trim());
    setEditing(false);
  };

  const handleCopy = () => {
    onCopyItem(todo);
    setCopiedId(true);
    window.setTimeout(() => setCopiedId(false), 1200);
  };

  const statusBadge = isDone
    ? { label: '已完成', bg: 'var(--paper-done-soft)', color: 'var(--paper-done)' }
    : isWaiting
      ? { label: '待确认', bg: 'var(--paper-waiting-soft)', color: 'var(--paper-waiting)' }
      : isInProgress
        ? { label: '进行中', bg: 'var(--paper-accent-soft)', color: 'var(--paper-accent)' }
        : { label: '待办', bg: 'var(--paper-elevated)', color: 'var(--paper-ink-muted)' };

  return (
    <div
      className="relative flex items-stretch gap-2"
      data-testid={`timeline-item-${todo.id}`}
      data-status={todo.status}
    >
      {/* Left Vertical Timeline Rail & Node */}
      <div className="relative flex w-6 shrink-0 flex-col items-center">
        <div
          className="w-0.5 flex-none"
          style={{
            height: '14px',
            backgroundColor: isFirst ? 'transparent' : 'var(--paper-rail)',
          }}
        />
        <div
          className="relative z-10 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border-2 transition-colors"
          style={
            isDone
              ? {
                  backgroundColor: 'var(--paper-done)',
                  borderColor: 'var(--paper-done)',
                  color: '#ffffff',
                }
              : isWaiting
                ? {
                    backgroundColor: 'var(--paper-waiting-soft)',
                    borderColor: 'var(--paper-waiting)',
                    color: 'var(--paper-waiting)',
                  }
                : isInProgress
                  ? {
                      backgroundColor: 'var(--paper-card)',
                      borderColor: 'var(--paper-accent)',
                    }
                  : {
                      backgroundColor: 'var(--paper-card)',
                      borderColor: 'var(--paper-border-strong)',
                    }
          }
          title={statusBadge.label}
        >
          {isDone ? (
            <Check
              className="animate-check-pop h-3 w-3"
              strokeWidth={2.75}
              aria-hidden="true"
              data-testid="timeline-done-check"
            />
          ) : isWaiting ? (
            <Clock className="h-2.5 w-2.5" strokeWidth={2.5} aria-hidden="true" />
          ) : isInProgress ? (
            <span
              className="h-2 w-2 rounded-full"
              style={{ backgroundColor: 'var(--paper-accent)' }}
            />
          ) : (
            <span
              className="h-1.5 w-1.5 rounded-full"
              style={{ backgroundColor: 'var(--paper-border-strong)' }}
            />
          )}
        </div>
        <div
          className="w-0.5 flex-1"
          style={{
            backgroundColor: isLast ? 'transparent' : 'var(--paper-rail)',
          }}
        />
      </div>

      {/* Sticky-Note Timeline Card */}
      <article
        className={`todo-card group mb-2.5 min-w-0 flex-1 rounded-xl border px-3 py-2.5 ${
          isDone ? 'opacity-60' : 'opacity-100'
        }`}
        style={{
          backgroundColor: isDone ? 'var(--paper-card-done)' : 'var(--paper-card)',
          borderColor: isDone
            ? 'var(--paper-border)'
            : isWaiting
              ? 'var(--paper-waiting-ring)'
              : 'var(--paper-border-strong)',
          boxShadow: isDone ? 'none' : undefined,
        }}
      >
        {/* Top Row: Clickable Checkbox + Title + Status & Stale Pills */}
        <div className="flex items-start gap-2">
          <button
            type="button"
            disabled={busy || (isOwnedByOther && !isDone)}
            onClick={() => {
              if (isDone) {
                void onReopen(todo, isOwnedByOther);
              } else {
                void onComplete(todo, false);
              }
            }}
            title={
              isDone
                ? isOwnedByOther
                  ? `点击重新打开（当前归属 ${todo.owner_agent}）`
                  : '点击重新打开'
                : isOwnedByOther
                  ? `该任务由 ${todo.owner_agent} 认领，不可直接完成`
                  : '点击标记完成'
            }
            aria-label={isDone ? '重新打开待办' : '标记待办完成'}
            className="no-drag mt-0.5 flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-[5px] border transition-all hover:scale-105 active:scale-95 disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:scale-100"
            style={
              isDone
                ? {
                    backgroundColor: 'var(--paper-done)',
                    borderColor: 'var(--paper-done)',
                    color: '#ffffff',
                  }
                : {
                    backgroundColor: 'transparent',
                    borderColor: isWaiting
                      ? 'var(--paper-waiting)'
                      : isInProgress
                        ? 'var(--paper-accent)'
                        : 'var(--paper-border-strong)',
                  }
            }
          >
            {isDone && (
              <Check className="animate-check-pop h-3 w-3" strokeWidth={2.75} aria-hidden="true" />
            )}
          </button>

          <div className="min-w-0 flex-1">
            {editing ? (
              <form onSubmit={(e) => void handleSaveEdit(e)} className="space-y-1.5">
                <input
                  type="text"
                  value={editTitle}
                  onChange={(e) => setEditTitle(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Escape') {
                      e.stopPropagation();
                      setEditTitle(todo.title);
                      setEditNotes(todo.notes);
                      setEditing(false);
                    }
                  }}
                  className="w-full rounded-md border px-2 py-1 text-xs font-medium outline-none"
                  style={{
                    backgroundColor: 'var(--paper-bg)',
                    borderColor: 'var(--paper-accent)',
                    color: 'var(--paper-ink)',
                  }}
                  placeholder="待办标题"
                  autoFocus
                />
                <textarea
                  rows={2}
                  value={editNotes}
                  onChange={(e) => setEditNotes(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Escape') {
                      e.stopPropagation();
                      setEditTitle(todo.title);
                      setEditNotes(todo.notes);
                      setEditing(false);
                    }
                  }}
                  className="w-full resize-none rounded-md border px-2 py-1 text-[11px] outline-none"
                  style={{
                    backgroundColor: 'var(--paper-bg)',
                    borderColor: 'var(--paper-border-strong)',
                    color: 'var(--paper-ink)',
                  }}
                  placeholder="备注（可选）"
                />
                <div className="flex flex-wrap gap-1.5">
                  <button
                    type="submit"
                    disabled={busy || !editTitle.trim()}
                    className="rounded-md px-2 py-0.5 text-[11px] font-medium text-white disabled:opacity-50"
                    style={{ backgroundColor: 'var(--paper-accent)' }}
                  >
                    保存
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setEditTitle(todo.title);
                      setEditNotes(todo.notes);
                      setEditing(false);
                    }}
                    className="rounded-md border px-2 py-0.5 text-[11px]"
                    style={{
                      borderColor: 'var(--paper-border-strong)',
                      color: 'var(--paper-ink-muted)',
                    }}
                  >
                    取消
                  </button>
                </div>
              </form>
            ) : (
              <>
                <div className="flex flex-wrap items-start justify-between gap-1.5">
                  <h3
                    className={`min-w-0 flex-1 break-words text-[13px] font-semibold leading-snug ${
                      isDone ? 'line-through decoration-2' : ''
                    }`}
                    style={{
                      color: isDone ? 'var(--paper-ink-muted)' : 'var(--paper-ink)',
                      textDecorationColor: isDone ? 'var(--paper-ink-muted)' : undefined,
                    }}
                  >
                    {todo.title}
                  </h3>
                  <div className="flex shrink-0 flex-wrap items-center gap-1">
                    {staleInfo && (
                      <span
                        title={staleInfo.tooltip}
                        className="inline-flex items-center gap-1 rounded-full px-1.5 py-0.5 text-[9.5px] font-medium leading-none"
                        style={{
                          backgroundColor: 'var(--paper-amber-soft)',
                          color: 'var(--paper-amber)',
                        }}
                      >
                        <span
                          className="h-1.5 w-1.5 rounded-full"
                          style={{ backgroundColor: 'var(--paper-amber)' }}
                        />
                        <span>{staleInfo.label}</span>
                      </span>
                    )}
                    <span
                      className="inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-0.5 text-[10px] font-medium leading-none"
                      style={{
                        backgroundColor: statusBadge.bg,
                        color: statusBadge.color,
                      }}
                    >
                      {isDone ? (
                        <CheckCircle2 className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
                      ) : isWaiting ? (
                        <Clock className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
                      ) : isInProgress ? (
                        <CircleDot className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
                      ) : (
                        <Circle className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
                      )}
                      <span>{statusBadge.label}</span>
                    </span>
                  </div>
                </div>
                {todo.notes && (
                  <p
                    className={`mt-1 break-words text-[11.5px] leading-relaxed ${
                      isDone ? 'line-through' : ''
                    }`}
                    style={{ color: 'var(--paper-ink-muted)' }}
                  >
                    {todo.notes}
                  </p>
                )}
              </>
            )}
          </div>
        </div>

        {/* Required 4 Metadata Fields Grid — Always visible, zero truncation, zero overlap */}
        <div
          className="mt-2 grid grid-cols-2 gap-x-2.5 gap-y-1.5 rounded-lg border px-2 py-1.5 text-[10.5px]"
          style={{
            backgroundColor: 'var(--paper-bg)',
            borderColor: 'var(--paper-border)',
          }}
        >
          <div className="min-w-0">
            <div
              className="flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <PenLine className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>写入者</span>
            </div>
            <div
              className="font-mono-tabular mt-0.5 break-all font-medium leading-tight"
              style={{ color: 'var(--paper-ink)' }}
            >
              {todo.created_by}
            </div>
          </div>

          <div className="min-w-0">
            <div
              className="flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <Bot className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>归属 Agent</span>
            </div>
            <div className="mt-0.5">
              {todo.owner_agent ? (
                <span
                  className="font-mono-tabular inline-block max-w-full break-all rounded px-1.5 py-0.5 text-[10px] font-medium leading-tight"
                  style={{
                    backgroundColor: isOwnedByMe
                      ? 'var(--paper-accent-soft)'
                      : 'var(--paper-elevated)',
                    color: isOwnedByMe ? 'var(--paper-accent)' : 'var(--paper-ink)',
                  }}
                >
                  {todo.owner_agent}
                </span>
              ) : (
                <span
                  className="inline-block rounded border border-dashed px-1.5 py-0.5 text-[10px] leading-tight"
                  style={{
                    borderColor: 'var(--paper-border-strong)',
                    color: 'var(--paper-ink-faint)',
                  }}
                >
                  待认领
                </span>
              )}
            </div>
          </div>

          <div className="min-w-0">
            <div
              className="flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <CalendarClock className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>创建时间</span>
            </div>
            <div
              className="font-mono-tabular mt-0.5 break-all leading-tight"
              style={{ color: 'var(--paper-ink-muted)' }}
              title={todo.created_at}
            >
              {formatTimestamp(todo.created_at)}
            </div>
          </div>

          <div className="min-w-0">
            <div
              className="flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <CheckCheck className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>完成时间</span>
            </div>
            <div
              className="font-mono-tabular mt-0.5 break-all leading-tight"
              style={{
                color: todo.completed_at ? 'var(--paper-done)' : 'var(--paper-ink-faint)',
                fontWeight: todo.completed_at ? 500 : 400,
              }}
              title={todo.completed_at ?? '未完成'}
            >
              {formatTimestamp(todo.completed_at)}
            </div>
          </div>
        </div>

        {/* Quiet Hover/Focus Action Strip — fixed min-height so cards never jump */}
        <div className="mt-2 flex min-h-[26px] items-center justify-between gap-1.5">
          <div className="flex flex-wrap items-center gap-1">
            {isDone ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => void onReopen(todo, isOwnedByOther)}
                className="no-drag inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium transition-opacity hover:opacity-85 disabled:opacity-50"
                style={{
                  borderColor: 'var(--paper-border-strong)',
                  color: 'var(--paper-ink-muted)',
                }}
              >
                <RotateCcw className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
                <span>重开</span>
              </button>
            ) : isOwnedByOther ? (
              confirmTakeover ? (
                <div className="flex flex-wrap items-center gap-1">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => {
                      setConfirmTakeover(false);
                      void onClaim(todo, true);
                    }}
                    className="no-drag inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10.5px] font-medium text-white disabled:opacity-50"
                    style={{ backgroundColor: 'var(--paper-danger)' }}
                  >
                    <ShieldAlert className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
                    <span>确认接管</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => setConfirmTakeover(false)}
                    className="no-drag rounded-md border px-1.5 py-0.5 text-[10.5px]"
                    style={{
                      borderColor: 'var(--paper-border-strong)',
                      color: 'var(--paper-ink-muted)',
                    }}
                  >
                    取消
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setConfirmTakeover(true)}
                  className="no-drag inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[10.5px] transition-colors disabled:opacity-50"
                  style={{
                    borderColor: 'var(--paper-border-strong)',
                    color: 'var(--paper-ink-muted)',
                  }}
                  title="由其他 Agent 认领，点击可申请接管"
                >
                  <ShieldAlert className="h-3 w-3 shrink-0" strokeWidth={1.9} aria-hidden="true" />
                  <span>接管</span>
                </button>
              )
            ) : isWaiting ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => void onConfirmWaiting(todo)}
                className="no-drag inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-medium transition-opacity hover:opacity-85 disabled:opacity-50"
                style={{
                  backgroundColor: 'var(--paper-waiting-soft)',
                  color: 'var(--paper-waiting)',
                }}
              >
                <Play className="h-3 w-3 shrink-0" strokeWidth={2.2} aria-hidden="true" />
                <span>确认推进</span>
              </button>
            ) : isUnclaimed ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => void onClaim(todo, false)}
                className="no-drag inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-medium transition-opacity hover:opacity-85 disabled:opacity-50"
                style={{
                  backgroundColor: 'var(--paper-accent-soft)',
                  color: 'var(--paper-accent)',
                }}
              >
                <Hand className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
                <span>认领</span>
              </button>
            ) : (
              <button
                type="button"
                disabled={busy}
                onClick={() => void onComplete(todo, false)}
                className="no-drag inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-medium transition-opacity hover:opacity-85 disabled:opacity-50"
                style={{
                  backgroundColor: 'var(--paper-done-soft)',
                  color: 'var(--paper-done)',
                }}
              >
                <CheckCircle2 className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
                <span>完成</span>
              </button>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-0.5 opacity-45 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100">
            <button
              type="button"
              onClick={handleCopy}
              title="复制单条待办文本"
              aria-label="复制单条待办文本"
              className="no-drag inline-flex h-6 w-6 items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/5"
              style={{ color: copiedId ? 'var(--paper-done)' : 'var(--paper-ink-muted)' }}
            >
              {copiedId ? (
                <Check className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
              ) : (
                <Copy className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
              )}
            </button>

            {!isDone && canModify && (
              <button
                type="button"
                disabled={busy}
                onClick={() => void onToggleWaiting(todo)}
                title={isWaiting ? '取消待确认并恢复推进' : '标记为待确认'}
                aria-label={isWaiting ? '取消待确认' : '标记为待确认'}
                className="no-drag inline-flex h-6 w-6 items-center justify-center rounded-md transition-colors hover:bg-black/5 disabled:opacity-40"
                style={{
                  color: isWaiting ? 'var(--paper-waiting)' : 'var(--paper-ink-muted)',
                  backgroundColor: isWaiting ? 'var(--paper-waiting-soft)' : 'transparent',
                }}
              >
                <Clock className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
              </button>
            )}

            {!isDone && canModify && !editing && (
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setEditTitle(todo.title);
                  setEditNotes(todo.notes);
                  setEditing(true);
                }}
                title="编辑待办"
                aria-label="编辑待办"
                className="no-drag inline-flex h-6 w-6 items-center justify-center rounded-md transition-colors hover:bg-black/5 disabled:opacity-40"
                style={{ color: 'var(--paper-ink-muted)' }}
              >
                <Pencil className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
              </button>
            )}

            <button
              type="button"
              onClick={() => void handleToggleEvents()}
              title="查看操作审计记录"
              aria-label="查看操作审计记录"
              className="no-drag inline-flex h-6 items-center gap-0.5 rounded-md px-1 text-[10px] font-medium transition-colors hover:bg-black/5"
              style={{ color: eventsOpen ? 'var(--paper-accent)' : 'var(--paper-ink-faint)' }}
            >
              <History className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
              <span className="font-mono-tabular">v{todo.version}</span>
              {eventsOpen ? (
                <ChevronUp className="h-2.5 w-2.5" strokeWidth={2} aria-hidden="true" />
              ) : (
                <ChevronDown className="h-2.5 w-2.5" strokeWidth={2} aria-hidden="true" />
              )}
            </button>

            <button
              type="button"
              disabled={busy || isOwnedByOther}
              onClick={() => onDelete(todo)}
              title={
                isOwnedByOther
                  ? `由 ${todo.owner_agent} 认领，请先接管后再删除`
                  : '删除待办（支持 4.5 秒内撤销）'
              }
              aria-label="删除待办"
              className="no-drag inline-flex h-6 w-6 items-center justify-center rounded-md transition-colors hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-35"
              style={{ color: 'var(--paper-danger)' }}
            >
              <Trash2 className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
            </button>
          </div>
        </div>

        {/* Expandable Audit Trail */}
        {eventsOpen && (
          <div
            className="mt-2 rounded-lg border px-2 py-1.5 text-[10.5px]"
            style={{
              backgroundColor: 'var(--paper-bg)',
              borderColor: 'var(--paper-border)',
            }}
          >
            {eventsLoading ? (
              <div style={{ color: 'var(--paper-ink-faint)' }}>正在加载操作记录...</div>
            ) : !events || events.length === 0 ? (
              <div style={{ color: 'var(--paper-ink-faint)' }}>暂无审计记录</div>
            ) : (
              <ul className="space-y-1">
                {events.map((ev) => (
                  <li
                    key={ev.event_id}
                    className="flex flex-wrap items-baseline justify-between gap-1 border-b pb-1 last:border-b-0 last:pb-0"
                    style={{ borderColor: 'var(--paper-border)' }}
                  >
                    <span className="min-w-0 break-all" style={{ color: 'var(--paper-ink)' }}>
                      <strong className="font-medium">
                        {ACTION_LABELS[ev.action] || ev.action}
                      </strong>
                      {' · '}
                      <span className="font-mono-tabular">{ev.actor_agent}</span>
                      {ev.new_owner && ev.prev_owner !== ev.new_owner && (
                        <span style={{ color: 'var(--paper-ink-muted)' }}>
                          {' '}
                          (→ {ev.new_owner})
                        </span>
                      )}
                    </span>
                    <span
                      className="font-mono-tabular shrink-0 text-[9.5px]"
                      style={{ color: 'var(--paper-ink-faint)' }}
                    >
                      {formatTimestamp(ev.created_at)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </article>
    </div>
  );
};
