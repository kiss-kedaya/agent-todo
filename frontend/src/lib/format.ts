import type { DayGroupKey, Todo, TodoStatus } from '../types/todo';

function pad2(n: number): string {
  return n < 10 ? `0${n}` : String(n);
}

/**
 * Formats an RFC3339 UTC timestamp string into crisp tabular YYYY-MM-DD HH:mm:ss
 * in the user's local timezone so desktop sticky-note entries are immediately legible.
 */
export function formatTimestamp(raw: string | null | undefined): string {
  if (!raw) {
    return '未完成';
  }
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) {
    return raw;
  }
  const y = d.getFullYear();
  const m = pad2(d.getMonth() + 1);
  const day = pad2(d.getDate());
  const hh = pad2(d.getHours());
  const mm = pad2(d.getMinutes());
  const ss = pad2(d.getSeconds());
  return `${y}-${m}-${day} ${hh}:${mm}:${ss}`;
}

/**
 * Formats compact timeline rail marker (HH:mm).
 */
export function formatRailTime(raw: string | null | undefined): string {
  if (!raw) {
    return '--:--';
  }
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) {
    return '--:--';
  }
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/**
 * Formats timeline rail date badge (MM-DD).
 */
export function formatRailDate(raw: string | null | undefined): string {
  if (!raw) {
    return '';
  }
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

export function formatError(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  if (typeof err === 'string') {
    return err;
  }
  try {
    return JSON.stringify(err);
  } catch {
    return String(err);
  }
}

/**
 * Truncates long paths or identifiers in the middle so both root context and
 * the distinguishing trailing folder/segment remain legible (break-ui pattern).
 */
export function formatMiddleEllipsis(raw: string, maxLen = 34): string {
  const s = raw.trim();
  if (s.length <= maxLen || maxLen < 10) {
    return s;
  }
  const head = Math.ceil((maxLen - 1) * 0.42);
  const tail = maxLen - 1 - head;
  return `${s.slice(0, head)}…${s.slice(-tail)}`;
}

/**
 * Formats counts compactly with locale grouping for large numbers (e.g. 1,284).
 */
export function formatCount(n: number): string {
  if (!Number.isFinite(n)) return '0';
  return new Intl.NumberFormat('en-US').format(Math.max(0, Math.trunc(n)));
}

export interface ParsedInlineAgent {
  title: string;
  ownerAgent: string;
  activeAtQuery: string | null;
  activeTokenStart: number;
  activeTokenEnd: number;
}

const COMPLETE_AT_TOKEN_RE = /(^|\s)@([A-Za-z0-9_.:/-]+)/;
const TRAILING_AT_QUERY_RE = /(^|\s)@([^\s@]*)$/;

const UUID_SUFFIX_RE = /^([A-Za-z0-9_.-]+):([0-9a-fA-F]{8})-[0-9a-fA-F-]{12,}$/;
const LONG_SUFFIX_RE = /^([A-Za-z0-9_.-]+):([A-Za-z0-9_-]{18,})$/;

/**
 * Compacts long session-UUID agent IDs (e.g. antigravity:6b0be260-935d-...) to
 * a readable prefix + 8-char suffix while leaving short IDs untouched.
 */
export function formatShortAgentId(agentId: string): string {
  const s = agentId.trim();
  if (!s) return '';
  const uuidMatch = UUID_SUFFIX_RE.exec(s);
  if (uuidMatch) {
    return `${uuidMatch[1]}:${uuidMatch[2]}`;
  }
  const longMatch = LONG_SUFFIX_RE.exec(s);
  if (longMatch) {
    return `${longMatch[1]}:${longMatch[2].slice(0, 8)}…`;
  }
  return s;
}

/**
 * Returns the user-defined remark for an agent if configured, otherwise a
 * compact readable form of the canonical agent_id.
 */
export function formatAgentLabel(
  agentId: string,
  remarks?: Record<string, string>,
): string {
  const s = agentId.trim();
  if (!s) return '';
  const remark = remarks?.[s]?.trim();
  if (remark) return remark;
  return formatShortAgentId(s);
}

/**
 * Returns a detailed hover tooltip displaying both remark and canonical agent_id.
 */
export function formatAgentTooltip(
  agentId: string,
  remarks?: Record<string, string>,
): string {
  const s = agentId.trim();
  if (!s) return '';
  const remark = remarks?.[s]?.trim();
  if (remark) {
    return `备注：${remark}\n标识：${s}（点击修改备注）`;
  }
  return `标识：${s}（点击设置备注）`;
}

/**
 * Parses `@agent` mention tokens inline from a quick-create title input.
 * Only triggers on whitespace-bounded `@` so email-like strings remain intact.
 */
export function parseInlineAgent(raw: string): ParsedInlineAgent {
  const trailing = TRAILING_AT_QUERY_RE.exec(raw);
  let activeAtQuery: string | null = null;
  let activeTokenStart = -1;
  let activeTokenEnd = -1;

  if (trailing) {
    const leadingSpaceLen = trailing[1].length;
    activeTokenStart = trailing.index + leadingSpaceLen;
    activeTokenEnd = raw.length;
    activeAtQuery = trailing[2];
  }

  const match = COMPLETE_AT_TOKEN_RE.exec(raw);
  if (!match) {
    return {
      title: raw.trim(),
      ownerAgent: '',
      activeAtQuery,
      activeTokenStart,
      activeTokenEnd,
    };
  }

  const ownerAgent = match[2];
  const tokenStart = match.index + match[1].length;
  const tokenEnd = match.index + match[0].length;
  const before = raw.slice(0, tokenStart);
  const after = raw.slice(tokenEnd);
  const stripped = `${before} ${after}`.replace(/\s+/g, ' ').trim();

  return {
    title: stripped,
    ownerAgent,
    activeAtQuery,
    activeTokenStart,
    activeTokenEnd,
  };
}

export function getDayGroupKey(raw: string, nowMs = Date.now()): DayGroupKey {
  const parsed = new Date(raw);
  if (Number.isNaN(parsed.getTime())) {
    return 'earlier';
  }
  const now = new Date(nowMs);
  const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const yesterdayStart = todayStart - 24 * 60 * 60 * 1000;
  const itemDayStart = new Date(
    parsed.getFullYear(),
    parsed.getMonth(),
    parsed.getDate(),
  ).getTime();

  if (itemDayStart >= todayStart) {
    return 'today';
  }
  if (itemDayStart >= yesterdayStart) {
    return 'yesterday';
  }
  return 'earlier';
}

export interface StaleInfo {
  label: string;
  tooltip: string;
}

function formatAgeSpan(ms: number): string {
  const hours = Math.floor(ms / (60 * 60 * 1000));
  if (hours < 24) {
    return `${Math.max(2, hours)}h`;
  }
  const days = Math.floor(hours / 24);
  return `${days}d`;
}

/**
 * Computes stale indicator for `waiting` (>2h) or `open` (>24h) items,
 * returning exact ISO timestamps for the hover tooltip.
 */
export function getStaleInfo(todo: Todo, nowMs = Date.now()): StaleInfo | null {
  if (todo.status === 'waiting') {
    const baseIso = todo.updated_at || todo.created_at;
    const baseMs = Date.parse(baseIso);
    if (!Number.isNaN(baseMs)) {
      const ageMs = nowMs - baseMs;
      if (ageMs >= 2 * 60 * 60 * 1000) {
        return {
          label: `久未确认 · ${formatAgeSpan(ageMs)}`,
          tooltip: `待确认已持续 ${formatAgeSpan(ageMs)} | 更新: ${todo.updated_at} | 创建: ${todo.created_at}`,
        };
      }
    }
  } else if (todo.status === 'open') {
    const createdMs = Date.parse(todo.created_at);
    if (!Number.isNaN(createdMs)) {
      const ageMs = nowMs - createdMs;
      if (ageMs >= 24 * 60 * 60 * 1000) {
        return {
          label: `久未认领 · ${formatAgeSpan(ageMs)}`,
          tooltip: `待认领已持续 ${formatAgeSpan(ageMs)} | 创建: ${todo.created_at}`,
        };
      }
    }
  }
  return null;
}

export const STATUS_LABELS: Record<TodoStatus, string> = {
  open: '待办',
  waiting: '待确认',
  in_progress: '进行中',
  done: '已完成',
};

export function formatTodoChecklistItem(todo: Todo): string {
  const checked = todo.status === 'done' ? 'x' : ' ';
  const statusLabel = STATUS_LABELS[todo.status] || todo.status;
  const owner = todo.owner_agent ? `@${todo.owner_agent}` : '待认领';
  const notes = todo.notes ? ` — ${todo.notes.replace(/\s+/g, ' ').trim()}` : '';
  return `- [${checked}] [${statusLabel}] ${todo.title} (${owner} · ${todo.id})${notes}`;
}

export function formatIncompleteChecklistMarkdown(
  projectName: string,
  incompleteTodos: Todo[],
): string {
  const header = `## ${projectName || 'Agent Todo'} 未完成待办 (${incompleteTodos.length})`;
  const lines = incompleteTodos.map((t) => formatTodoChecklistItem(t));
  return [header, ...lines].join('\n');
}
