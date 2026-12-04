import React, { useEffect, useRef, useState } from 'react';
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
  FolderInput,
  Hash,
  History,
  PenLine,
  Pencil,
  ShieldAlert,
  Tag,
  Trash2,
  UserMinus,
} from 'lucide-react';
import {
  STATUS_LABELS,
  formatAgentLabel,
  formatAgentTooltip,
  formatTimestamp,
  getStaleInfo,
} from '../lib/format';
import type { ProjectSummary, Todo, TodoEvent, TodoStatus } from '../types/todo';

interface TimelineItemProps {
  todo: Todo;
  isFirst: boolean;
  isLast: boolean;
  currentAgentId: string;
  agentRemarks: Record<string, string>;
  projects: ProjectSummary[];
  busy: boolean;
  onClaim: (todo: Todo, force: boolean) => Promise<void>;
  onReleaseOwner: (todo: Todo) => Promise<void>;
  onSetStatus: (todo: Todo, nextStatus: TodoStatus) => Promise<void>;
  onMoveProject: (todo: Todo, targetProjectKey: string) => Promise<void>;
  onComplete: (todo: Todo, force: boolean) => Promise<void>;
  onReopen: (todo: Todo, force: boolean) => Promise<void>;
  onUpdate: (todo: Todo, title: string, notes: string) => Promise<void>;
  onDelete: (todo: Todo) => void;
  onCopyId: (todo: Todo) => void;
  onCopyItem: (todo: Todo) => void;
  onEditAgentRemark: (targetAgentId: string) => void;
  onLoadEvents: (todoId: string) => Promise<TodoEvent[]>;
}

const ACTION_LABELS: Record<string, string> = {
  create: '创建',
  claim: '认领',
  update: '更新',
  move: '移动项目',
  complete: '完成',
  reopen: '重开',
  delete: '删除',
};

const STATUS_MENU_OPTIONS: Array<{
  value: TodoStatus;
  label: string;
  dotColor: string;
}> = [
  { value: 'open', label: '待办', dotColor: 'var(--paper-border-strong)' },
  { value: 'waiting', label: '待确认', dotColor: 'var(--paper-waiting)' },
  { value: 'in_progress', label: '进行中', dotColor: 'var(--paper-accent)' },
  { value: 'done', label: '已完成', dotColor: 'var(--paper-done)' },
];

export const TimelineItem: React.FC<TimelineItemProps> = ({
  todo,
  isFirst,
  isLast,
  currentAgentId,
  agentRemarks,
  projects,
  busy,
  onClaim,
  onReleaseOwner,
  onSetStatus,
  onMoveProject,
  onComplete,
  onReopen,
  onUpdate,
  onDelete,
  onCopyId,
  onCopyItem,
  onEditAgentRemark,
  onLoadEvents,
}) => {
  const [editing, setEditing] = useState(false);
  const [editTitle, setEditTitle] = useState(todo.title);
  const [editNotes, setEditNotes] = useState(todo.notes);
  const [statusMenuOpen, setStatusMenuOpen] = useState(false);
  const [statusMenuUp, setStatusMenuUp] = useState(false);
  const [eventsOpen, setEventsOpen] = useState(false);
  const [eventsLoading, setEventsLoading] = useState(false);
  const [events, setEvents] = useState<TodoEvent[] | null>(null);
  const [copiedId, setCopiedId] = useState(false);
  const [copiedText, setCopiedText] = useState(false);

  const statusMenuRef = useRef<HTMLDivElement | null>(null);

  const isDone = todo.status === 'done';
  const isWaiting = todo.status === 'waiting';
  const isInProgress = todo.status === 'in_progress';
  const isUnclaimed = !todo.owner_agent;
  const isOwnedByMe = Boolean(todo.owner_agent && todo.owner_agent === currentAgentId);
  const isOwnedByOther = Boolean(todo.owner_agent && todo.owner_agent !== currentAgentId);
  const canModify = isUnclaimed || isOwnedByMe;

  const staleInfo = getStaleInfo(todo);

  useEffect(() => {
    if (!statusMenuOpen) return;

    const handlePointerDown = (e: MouseEvent) => {
      if (statusMenuRef.current && !statusMenuRef.current.contains(e.target as Node)) {
        setStatusMenuOpen(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setStatusMenuOpen(false);
      }
    };

    document.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [statusMenuOpen]);

  const handleToggleStatusMenu = () => {
    if (busy) return;
    if (!statusMenuOpen && statusMenuRef.current) {
      const rect = statusMenuRef.current.getBoundingClientRect();
      setStatusMenuUp(window.innerHeight - rect.bottom < 220);
    }
    setStatusMenuOpen((prev) => !prev);
  };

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

  const handleCopyIdClick = () => {
    onCopyId(todo);
    setCopiedId(true);
    window.setTimeout(() => setCopiedId(false), 1400);
  };

  const handleCopyTextClick = () => {
    onCopyItem(todo);
    setCopiedText(true);
    window.setTimeout(() => setCopiedText(false), 1200);
  };

  const statusBadge = isDone
    ? {
        label: STATUS_LABELS.done,
        bg: 'var(--paper-done-soft)',
        color: 'var(--paper-done)',
        dot: 'var(--paper-done)',
      }
    : isWaiting
      ? {
          label: STATUS_LABELS.waiting,
          bg: 'var(--paper-waiting-soft)',
          color: 'var(--paper-waiting)',
          dot: 'var(--paper-waiting)',
        }
      : isInProgress
        ? {
            label: STATUS_LABELS.in_progress,
            bg: 'var(--paper-accent-soft)',
            color: 'var(--paper-accent)',
            dot: 'var(--paper-accent)',
          }
        : {
            label: STATUS_LABELS.open,
            bg: 'var(--paper-elevated)',
            color: 'var(--paper-ink-muted)',
            dot: 'var(--paper-border-strong)',
          };

  const creatorLabel = formatAgentLabel(todo.created_by, agentRemarks);
  const creatorHasRemark = Boolean(agentRemarks[todo.created_by]?.trim());
  const ownerLabel = todo.owner_agent ? formatAgentLabel(todo.owner_agent, agentRemarks) : '';
  const ownerHasRemark = Boolean(todo.owner_agent && agentRemarks[todo.owner_agent]?.trim());

  return (
    <div
      className={`relative flex items-stretch gap-2 ${statusMenuOpen ? 'z-40' : ''}`}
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
        className={`todo-card group mb-2 min-w-0 flex-1 rounded-xl border py-2 pr-2.5 pl-2.5 ${
          isDone && !statusMenuOpen ? 'opacity-72' : 'opacity-100'
        }`}
        style={{
          backgroundColor: isDone ? 'var(--paper-card-done)' : 'var(--paper-card)',
          borderColor: isDone
            ? 'var(--paper-border)'
            : isWaiting
              ? 'var(--paper-waiting-ring)'
              : 'var(--paper-border-strong)',
          borderLeftWidth: '2.5px',
          borderLeftColor: isDone
            ? 'var(--paper-done)'
            : isWaiting
              ? 'var(--paper-waiting)'
              : isInProgress
                ? 'var(--paper-accent)'
                : 'var(--paper-border-strong)',
          boxShadow: isDone ? 'none' : undefined,
        }}
      >
        {/* Top Row: Checkbox + Title + Status & Stale Pills */}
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
                  ? `点击重新打开（当前归属 ${ownerLabel}）`
                  : '点击重新打开'
                : isOwnedByOther
                  ? `该任务由 ${ownerLabel} 认领，可通过左下角状态菜单调整`
                  : '点击标记完成'
            }
            aria-label={isDone ? '重新打开待办' : '标记待办完成'}
            className="pressable-icon no-drag mt-0.5 flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-[5px] border disabled:cursor-not-allowed disabled:opacity-50"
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
                <div className="flex flex-wrap items-start justify-between gap-x-2 gap-y-1">
                  <h3
                    className={`type-title wrap-anywhere min-w-[140px] flex-1 text-[13px] font-semibold ${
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
                        className="inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-0.5 text-[9.5px] font-medium leading-none whitespace-nowrap"
                        style={{
                          backgroundColor: 'var(--paper-amber-soft)',
                          color: 'var(--paper-amber)',
                        }}
                      >
                        <span
                          className="h-1.5 w-1.5 shrink-0 rounded-full"
                          style={{ backgroundColor: 'var(--paper-amber)' }}
                        />
                        <span>{staleInfo.label}</span>
                      </span>
                    )}
                    <span
                      className="inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-0.5 text-[10px] font-medium leading-none whitespace-nowrap"
                      style={{
                        backgroundColor: statusBadge.bg,
                        color: statusBadge.color,
                      }}
                    >
                      {isDone ? (
                        <CheckCircle2 className="h-2.5 w-2.5 shrink-0" strokeWidth={2.2} aria-hidden="true" />
                      ) : isWaiting ? (
                        <Clock className="h-2.5 w-2.5 shrink-0" strokeWidth={2.2} aria-hidden="true" />
                      ) : isInProgress ? (
                        <CircleDot className="h-2.5 w-2.5 shrink-0" strokeWidth={2.2} aria-hidden="true" />
                      ) : (
                        <Circle className="h-2.5 w-2.5 shrink-0" strokeWidth={2.2} aria-hidden="true" />
                      )}
                      <span>{statusBadge.label}</span>
                    </span>
                  </div>
                </div>
                {todo.notes && (
                  <p
                    className={`wrap-anywhere mt-0.5 text-[11.5px] leading-relaxed ${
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

        {/* Required 4 Metadata Fields Grid — Clickable Agent Badges to Set Remarks */}
        <div
          className="mt-1.5 grid grid-cols-2 gap-x-2.5 gap-y-1 rounded-lg border px-2 py-1.5 text-[10.5px]"
          style={{
            backgroundColor: 'var(--paper-meta-bg)',
            borderColor: 'var(--paper-border)',
          }}
        >
          <div className="min-w-0">
            <div
              className="type-meta-label flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <PenLine className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>写入者</span>
            </div>
            <div className="mt-0.5">
              <button
                type="button"
                onClick={() => onEditAgentRemark(todo.created_by)}
                title={formatAgentTooltip(todo.created_by, agentRemarks)}
                className="no-drag hover-surface inline-flex max-w-full items-center gap-1 rounded px-1 py-0.5 text-left text-[10px] font-medium leading-tight"
                style={{ color: 'var(--paper-ink)' }}
              >
                {creatorHasRemark && (
                  <Tag
                    className="h-2.5 w-2.5 shrink-0"
                    strokeWidth={2}
                    style={{ color: 'var(--paper-accent)' }}
                    aria-hidden="true"
                  />
                )}
                <span className={creatorHasRemark ? 'truncate' : 'font-mono-tabular truncate'}>
                  {creatorLabel}
                </span>
              </button>
            </div>
          </div>

          <div className="min-w-0">
            <div
              className="type-meta-label flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <Bot className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>归属 Agent</span>
            </div>
            <div className="mt-0.5">
              {todo.owner_agent ? (
                <button
                  type="button"
                  onClick={() => onEditAgentRemark(todo.owner_agent)}
                  title={formatAgentTooltip(todo.owner_agent, agentRemarks)}
                  className="no-drag pressable inline-flex max-w-full items-center gap-1 rounded px-1.5 py-0.5 text-left text-[10px] font-medium leading-tight"
                  style={{
                    backgroundColor: isOwnedByMe
                      ? 'var(--paper-accent-soft)'
                      : 'var(--paper-elevated)',
                    color: isOwnedByMe ? 'var(--paper-accent)' : 'var(--paper-ink)',
                  }}
                >
                  {ownerHasRemark && (
                    <Tag
                      className="h-2.5 w-2.5 shrink-0"
                      strokeWidth={2}
                      style={{ color: 'var(--paper-accent)' }}
                      aria-hidden="true"
                    />
                  )}
                  <span className={ownerHasRemark ? 'truncate' : 'font-mono-tabular truncate'}>
                    {ownerLabel}
                  </span>
                </button>
              ) : (
                <span
                  className="inline-block rounded border border-dashed px-1.5 py-0.5 text-[10px] leading-tight whitespace-nowrap"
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
              className="type-meta-label flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <CalendarClock className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>创建时间</span>
            </div>
            <div
              className="font-mono-tabular wrap-anywhere mt-0.5 text-[10px] leading-tight"
              style={{ color: 'var(--paper-ink-muted)' }}
              title={todo.created_at}
            >
              {formatTimestamp(todo.created_at)}
            </div>
          </div>

          <div className="min-w-0">
            <div
              className="type-meta-label flex items-center gap-1 text-[9.5px] font-medium"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <CheckCheck className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>完成时间</span>
            </div>
            <div
              className="font-mono-tabular wrap-anywhere mt-0.5 text-[10px] leading-tight"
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

        {/* Bottom Strip: Anti-Misclick Status Dropdown + Copy ID + Right Utilities */}
        <div className="mt-1.5 flex h-6 items-center justify-between gap-1.5">
          <div className="flex min-w-0 items-center gap-1">
            {/* Anti-misclick Status Dropdown */}
            <div ref={statusMenuRef} className="no-drag relative flex shrink-0 items-center">
              <button
                type="button"
                disabled={busy}
                onClick={handleToggleStatusMenu}
                aria-haspopup="menu"
                aria-expanded={statusMenuOpen}
                aria-label={`设置待办状态（当前：${statusBadge.label}）`}
                title="点击展开菜单自由切换状态或归属（防误触）"
                className="hover-surface pressable flex h-6 items-center gap-1 rounded-md border px-1.5 text-[10.5px] leading-none font-medium whitespace-nowrap disabled:opacity-50"
                style={{
                  borderColor: statusMenuOpen
                    ? 'var(--paper-accent)'
                    : 'var(--paper-border-strong)',
                  backgroundColor: statusMenuOpen ? 'var(--paper-accent-soft)' : 'var(--paper-bg)',
                  color: statusMenuOpen ? 'var(--paper-accent)' : statusBadge.color,
                  boxShadow: statusMenuOpen ? '0 0 0 2px var(--paper-accent-soft)' : undefined,
                }}
              >
                <span
                  className="h-1.5 w-1.5 shrink-0 rounded-full"
                  style={{ backgroundColor: statusBadge.dot }}
                />
                <span>{statusBadge.label}</span>
                <ChevronDown
                  className={`h-2.5 w-2.5 shrink-0 transition-transform duration-150 ${
                    statusMenuOpen ? 'rotate-180' : 'rotate-0'
                  }`}
                  strokeWidth={2.2}
                  aria-hidden="true"
                />
              </button>

              {statusMenuOpen && (
                <div
                  role="menu"
                  aria-label="切换待办状态"
                  className={`popover-enter popover-surface absolute left-0 z-50 w-36 rounded-xl border p-1 ${
                    statusMenuUp ? 'bottom-[calc(100%+4px)]' : 'top-[calc(100%+4px)]'
                  }`}
                  style={{
                    borderColor: 'var(--paper-border-strong)',
                    transformOrigin: statusMenuUp ? 'bottom left' : 'top left',
                  }}
                >
                  <div
                    className="px-2 py-0.5 text-[9.5px] font-medium"
                    style={{ color: 'var(--paper-ink-faint)' }}
                  >
                    切换状态
                  </div>
                  {STATUS_MENU_OPTIONS.map((opt) => {
                    const selected = opt.value === todo.status;
                    return (
                      <button
                        key={opt.value}
                        type="button"
                        role="menuitemradio"
                        aria-checked={selected}
                        disabled={busy}
                        onClick={() => {
                          setStatusMenuOpen(false);
                          if (!selected) {
                            void onSetStatus(todo, opt.value);
                          }
                        }}
                        className="hover-surface pressable flex w-full items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-[11px]"
                        style={{
                          backgroundColor: selected ? 'var(--paper-accent-soft)' : 'transparent',
                          color: selected ? 'var(--paper-accent)' : 'var(--paper-ink)',
                          fontWeight: selected ? 600 : 500,
                        }}
                      >
                        <span className="flex items-center gap-1.5">
                          <span
                            className="h-1.5 w-1.5 shrink-0 rounded-full"
                            style={{ backgroundColor: opt.dotColor }}
                          />
                          <span>{opt.label}</span>
                        </span>
                        {selected && (
                          <Check className="h-3 w-3 shrink-0" strokeWidth={2.4} aria-hidden="true" />
                        )}
                      </button>
                    );
                  })}

                  <div
                    className="my-1 h-px w-full"
                    style={{ backgroundColor: 'var(--paper-border)' }}
                  />
                  <div
                    className="px-2 py-0.5 text-[9.5px] font-medium"
                    style={{ color: 'var(--paper-ink-faint)' }}
                  >
                    归属操作
                  </div>

                  {!isOwnedByMe && (
                    <button
                      type="button"
                      role="menuitem"
                      disabled={busy}
                      onClick={() => {
                        setStatusMenuOpen(false);
                        void onClaim(todo, isOwnedByOther);
                      }}
                      className="hover-surface pressable flex w-full items-center gap-1.5 rounded-lg px-2 py-1 text-left text-[10.5px] font-medium"
                      style={{ color: 'var(--paper-ink)' }}
                    >
                      <ShieldAlert
                        className="h-3 w-3 shrink-0"
                        strokeWidth={2}
                        style={{ color: 'var(--paper-accent)' }}
                        aria-hidden="true"
                      />
                      <span>{isOwnedByOther ? '由当前身份接管' : '由当前身份认领'}</span>
                    </button>
                  )}

                  {todo.owner_agent && (
                    <button
                      type="button"
                      role="menuitem"
                      disabled={busy}
                      onClick={() => {
                        setStatusMenuOpen(false);
                        void onReleaseOwner(todo);
                      }}
                      className="hover-surface pressable flex w-full items-center gap-1.5 rounded-lg px-2 py-1 text-left text-[10.5px] font-medium"
                      style={{ color: 'var(--paper-ink-muted)' }}
                    >
                      <UserMinus className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
                      <span>释放为待认领</span>
                    </button>
                  )}

                  {projects.filter((p) => p.project_key !== todo.project_key).length > 0 && (
                    <>
                      <div
                        className="my-1 h-px w-full"
                        style={{ backgroundColor: 'var(--paper-border)' }}
                      />
                      <div
                        className="px-2 py-0.5 text-[9.5px] font-medium"
                        style={{ color: 'var(--paper-ink-faint)' }}
                      >
                        移至其他项目
                      </div>
                      <div className="sticky-scroll max-h-28 overflow-y-auto">
                        {projects
                          .filter((p) => p.project_key !== todo.project_key)
                          .map((p) => (
                            <button
                              key={p.project_key}
                              type="button"
                              role="menuitem"
                              disabled={busy}
                              onClick={() => {
                                setStatusMenuOpen(false);
                                void onMoveProject(todo, p.project_key);
                              }}
                              title={`移至 ${p.project_key}`}
                              className="hover-surface pressable flex w-full items-center gap-1.5 rounded-lg px-2 py-1 text-left text-[10.5px] font-medium"
                              style={{ color: 'var(--paper-ink)' }}
                            >
                              <FolderInput
                                className="h-3 w-3 shrink-0"
                                strokeWidth={2}
                                style={{ color: 'var(--paper-accent)' }}
                                aria-hidden="true"
                              />
                              <span className="truncate">{p.project_name || p.project_key}</span>
                            </button>
                          ))}
                      </div>
                    </>
                  )}
                </div>
              )}
            </div>

            {/* One-Click Copy Todo ID Button (for handoff to any Agent) */}
            <button
              type="button"
              onClick={handleCopyIdClick}
              title={`复制任务 ID：${todo.id}（粘贴发给任意 Agent 即可让其认领接手）`}
              aria-label={`复制任务 ID ${todo.id}`}
              className="hover-surface pressable no-drag font-mono-tabular flex h-6 shrink-0 items-center gap-1 rounded-md border px-1.5 text-[10.5px] leading-none font-medium whitespace-nowrap"
              style={{
                borderColor: copiedId ? 'var(--paper-done)' : 'var(--paper-border-strong)',
                backgroundColor: copiedId ? 'var(--paper-done-soft)' : 'var(--paper-bg)',
                color: copiedId ? 'var(--paper-done)' : 'var(--paper-ink-muted)',
              }}
            >
              {copiedId ? (
                <>
                  <Check className="h-2.5 w-2.5 shrink-0" strokeWidth={2.4} aria-hidden="true" />
                  <span>已复制 ID</span>
                </>
              ) : (
                <>
                  <Hash className="h-2.5 w-2.5 shrink-0" strokeWidth={2.1} aria-hidden="true" />
                  <span>复制 ID</span>
                </>
              )}
            </button>
          </div>

          <div className="card-actions-reveal flex h-6 shrink-0 items-center gap-0.5">
            <button
              type="button"
              onClick={handleCopyTextClick}
              title="复制单条待办文本"
              aria-label="复制单条待办文本"
              className="hover-surface pressable-icon no-drag flex h-6 w-6 items-center justify-center rounded-md leading-none"
              style={{ color: copiedText ? 'var(--paper-done)' : 'var(--paper-ink-muted)' }}
            >
              {copiedText ? (
                <Check className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
              ) : (
                <Copy className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
              )}
            </button>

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
                className="hover-surface pressable-icon no-drag flex h-6 w-6 items-center justify-center rounded-md leading-none disabled:opacity-40"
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
              className="hover-surface pressable no-drag flex h-6 items-center gap-0.5 rounded-md px-1 text-[10px] leading-none font-medium whitespace-nowrap"
              style={{ color: eventsOpen ? 'var(--paper-accent)' : 'var(--paper-ink-faint)' }}
            >
              <History className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span className="font-mono-tabular">v{todo.version}</span>
              {eventsOpen ? (
                <ChevronUp className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              ) : (
                <ChevronDown className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              )}
            </button>

            <button
              type="button"
              disabled={busy || isOwnedByOther}
              onClick={() => onDelete(todo)}
              title={
                isOwnedByOther
                  ? `由 ${ownerLabel} 认领，请先在左下角状态菜单接管或释放后再删除`
                  : '删除待办（支持 4.5 秒内撤销）'
              }
              aria-label="删除待办"
              className="hover-danger pressable-icon no-drag flex h-6 w-6 items-center justify-center rounded-md leading-none disabled:cursor-not-allowed disabled:opacity-35"
              style={{ color: 'var(--paper-danger)' }}
            >
              <Trash2 className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
            </button>
          </div>
        </div>

        {/* Expandable Audit Trail */}
        {eventsOpen && (
          <div
            className="mt-1.5 rounded-lg border px-2 py-1.5 text-[10.5px]"
            style={{
              backgroundColor: 'var(--paper-meta-bg)',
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
                    <span className="wrap-anywhere min-w-0" style={{ color: 'var(--paper-ink)' }}>
                      <strong className="font-medium">
                        {ACTION_LABELS[ev.action] || ev.action}
                      </strong>
                      {' · '}
                      <span className="font-mono-tabular" title={ev.actor_agent}>
                        {formatAgentLabel(ev.actor_agent, agentRemarks)}
                      </span>
                      {ev.new_owner && ev.prev_owner !== ev.new_owner && (
                        <span style={{ color: 'var(--paper-ink-muted)' }} title={ev.new_owner}>
                          {' '}
                          (→ {formatAgentLabel(ev.new_owner, agentRemarks)})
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
