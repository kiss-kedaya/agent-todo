import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  CheckCircle2,
  ChevronUp,
  Clock,
  ExternalLink,
  FolderGit2,
  Layers,
  MessageSquarePlus,
  Minus,
  Moon,
  Pin,
  PinOff,
  Plus,
  RefreshCw,
  StickyNote,
  Sun,
  UserCheck,
  UserCog,
  X,
} from 'lucide-react';
import { TimelineItem } from './components/TimelineItem';
import { formatError } from './lib/format';
import { desktopAPI } from './lib/wails';
import type { FilterMode, ProjectSummary, ThemeMode, Todo, TodoEvent } from './types/todo';

const THEME_STORAGE_KEY = 'kedaya_todo_theme';
const AGENT_STORAGE_KEY = 'kedaya_todo_agent_id';

function readInitialTheme(): ThemeMode {
  try {
    const saved = localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === 'obsidian' || saved === 'paper') {
      return saved;
    }
  } catch {
    // ignore storage access issues
  }
  return 'paper';
}

export function App() {
  const [theme, setTheme] = useState<ThemeMode>(readInitialTheme);
  const [pinned, setPinned] = useState(true);
  const [projects, setProjects] = useState<ProjectSummary[]>([]);
  const [selectedProjectKey, setSelectedProjectKey] = useState('');
  const [defaultProjectName, setDefaultProjectName] = useState('');
  const [todos, setTodos] = useState<Todo[]>([]);
  const [filterMode, setFilterMode] = useState<FilterMode>('all');
  const [onlyMine, setOnlyMine] = useState(false);
  const [agentId, setAgentId] = useState('desktop:user');
  const [editingAgent, setEditingAgent] = useState(false);
  const [agentDraft, setAgentDraft] = useState('desktop:user');
  const [appVersion, setAppVersion] = useState('0.1.0');
  const [issuesUrl, setIssuesUrl] = useState('');

  const [composerOpen, setComposerOpen] = useState(false);
  const [newTitle, setNewTitle] = useState('');
  const [newNotes, setNewNotes] = useState('');
  const [newOwner, setNewOwner] = useState('');

  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [livePulse, setLivePulse] = useState(false);

  const selectedProjectRef = useRef(selectedProjectKey);
  selectedProjectRef.current = selectedProjectKey;

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    try {
      localStorage.setItem(THEME_STORAGE_KEY, theme);
    } catch {
      // ignore
    }
  }, [theme]);

  const refreshData = useCallback(async (projectKeyOverride?: string) => {
    const targetProject = projectKeyOverride ?? selectedProjectRef.current;
    const [nextProjects, nextTodos] = await Promise.all([
      desktopAPI.listProjects(),
      desktopAPI.listTodos(targetProject, true, ''),
    ]);
    setProjects(nextProjects ?? []);
    setTodos(nextTodos ?? []);
  }, []);

  useEffect(() => {
    let cancelled = false;

    const bootstrap = async () => {
      setLoading(true);
      setErrorMsg(null);
      try {
        const init = await desktopAPI.getInitialState();
        if (cancelled) return;

        let resolvedAgent = init.agentId || 'desktop:user';
        try {
          const savedAgent = localStorage.getItem(AGENT_STORAGE_KEY);
          if (savedAgent && savedAgent.trim()) {
            resolvedAgent = savedAgent.trim();
          }
        } catch {
          // ignore
        }

        setPinned(init.pinned);
        setProjects(init.projects ?? []);
        setSelectedProjectKey(init.defaultProjectKey);
        setDefaultProjectName(init.defaultProjectName);
        setTodos(init.todos ?? []);
        setAgentId(resolvedAgent);
        setAgentDraft(resolvedAgent);
        if (init.version) setAppVersion(init.version);
        if (init.issuesUrl) setIssuesUrl(init.issuesUrl);
      } catch (err) {
        if (!cancelled) {
          setErrorMsg(formatError(err));
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    };

    void bootstrap();

    const unsubscribe = desktopAPI.onTodosUpdated(() => {
      setLivePulse(true);
      void refreshData().catch((err) => {
        setErrorMsg(formatError(err));
      });
      window.setTimeout(() => setLivePulse(false), 700);
    });

    return () => {
      cancelled = true;
      unsubscribe();
    };
  }, [refreshData]);

  const handleSelectProject = async (nextKey: string) => {
    setSelectedProjectKey(nextKey);
    setErrorMsg(null);
    try {
      await refreshData(nextKey);
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  };

  const handleManualRefresh = async () => {
    setRefreshing(true);
    setErrorMsg(null);
    try {
      await refreshData();
    } catch (err) {
      setErrorMsg(formatError(err));
    } finally {
      window.setTimeout(() => setRefreshing(false), 260);
    }
  };

  const handleOpenIssues = async () => {
    setErrorMsg(null);
    try {
      await desktopAPI.openIssues();
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  };

  const handleTogglePin = async () => {
    try {
      const next = await desktopAPI.setAlwaysOnTop(!pinned);
      setPinned(next);
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  };

  const handleSaveAgent = (e: React.FormEvent) => {
    e.preventDefault();
    const cleaned = agentDraft.trim() || 'desktop:user';
    setAgentId(cleaned);
    setAgentDraft(cleaned);
    setEditingAgent(false);
    try {
      localStorage.setItem(AGENT_STORAGE_KEY, cleaned);
    } catch {
      // ignore
    }
  };

  const handleCreateTodo = async (e: React.FormEvent) => {
    e.preventDefault();
    const title = newTitle.trim();
    if (!title) return;
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.createTodo(
        selectedProjectKey,
        title,
        newNotes.trim(),
        newOwner.trim(),
        agentId,
      );
      setNewTitle('');
      setNewNotes('');
      setNewOwner('');
      setComposerOpen(false);
      await refreshData();
    } catch (err) {
      setErrorMsg(formatError(err));
    } finally {
      setBusy(false);
    }
  };

  const handleClaim = async (todo: Todo, force: boolean) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.claimTodo(todo.id, agentId, todo.version, force);
      await refreshData();
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const handleComplete = async (todo: Todo, force: boolean) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.completeTodo(todo.id, agentId, todo.version, force);
      await refreshData();
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const handleReopen = async (todo: Todo, force: boolean) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.reopenTodo(todo.id, agentId, todo.version, force);
      await refreshData();
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const handleUpdate = async (todo: Todo, title: string, notes: string) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.updateTodo({
        id: todo.id,
        agent_id: agentId,
        title,
        notes,
        expected_version: todo.version,
        force: false,
      });
      await refreshData();
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const handleLoadEvents = (todoId: string): Promise<TodoEvent[]> => {
    return desktopAPI.listEvents(todoId);
  };

  const projectOptions = useMemo(() => {
    const hasSelected = projects.some((p) => p.project_key === selectedProjectKey);
    if (hasSelected || !selectedProjectKey) {
      return projects;
    }
    return [
      {
        project_key: selectedProjectKey,
        project_name: defaultProjectName || selectedProjectKey,
        total_count: 0,
        open_count: 0,
        in_progress_count: 0,
        done_count: 0,
        last_updated_at: '',
      },
      ...projects,
    ];
  }, [projects, selectedProjectKey, defaultProjectName]);

  const counts = useMemo(() => {
    let active = 0;
    let done = 0;
    for (const t of todos) {
      if (t.status === 'done') {
        done += 1;
      } else {
        active += 1;
      }
    }
    return { all: todos.length, active, done };
  }, [todos]);

  const visibleTodos = useMemo(() => {
    return todos.filter((t) => {
      if (filterMode === 'active' && t.status === 'done') return false;
      if (filterMode === 'done' && t.status !== 'done') return false;
      if (onlyMine && t.owner_agent !== agentId) return false;
      return true;
    });
  }, [todos, filterMode, onlyMine, agentId]);

  return (
    <div
      className="sticky-paper-surface flex h-full w-full flex-col overflow-hidden border"
      style={{ borderColor: 'var(--paper-border-strong)' }}
    >
      {/* Subtle Top Sticky Tape Accent */}
      <div className="h-1.5 w-full shrink-0" style={{ background: 'var(--paper-tape)' }} />

      {/* Frameless Draggable Header */}
      <header
        className="drag-region flex shrink-0 items-center justify-between gap-2 border-b px-3 py-2"
        style={{ borderColor: 'var(--paper-border)' }}
      >
        <div className="flex min-w-0 items-center gap-2">
          <span
            className="flex h-5 w-5 shrink-0 items-center justify-center rounded-md text-white"
            style={{ backgroundColor: 'var(--paper-accent)' }}
            aria-hidden="true"
          >
            <StickyNote className="h-3.5 w-3.5" strokeWidth={2.1} />
          </span>
          <span className="text-[13px] font-semibold tracking-tight">Kedaya Todo</span>
          <span
            className={`h-2 w-2 shrink-0 rounded-full transition-transform ${
              livePulse ? 'scale-125' : 'scale-100'
            }`}
            style={{
              backgroundColor: livePulse ? 'var(--paper-accent)' : 'var(--paper-done)',
            }}
            title="已开启本地 SQLite WAL 实时同步"
          />
        </div>

        <div className="no-drag flex shrink-0 items-center gap-1">
          <button
            type="button"
            onClick={() => void handleTogglePin()}
            title={pinned ? '取消桌面置顶' : '固定到桌面最前'}
            aria-label={pinned ? '取消桌面置顶' : '固定到桌面最前'}
            className="flex h-6 items-center gap-1 rounded-md border px-1.5 text-[10.5px] font-medium transition-colors"
            style={
              pinned
                ? {
                    backgroundColor: 'var(--paper-accent-soft)',
                    borderColor: 'var(--paper-accent-ring)',
                    color: 'var(--paper-accent)',
                  }
                : {
                    backgroundColor: 'transparent',
                    borderColor: 'var(--paper-border)',
                    color: 'var(--paper-ink-muted)',
                  }
            }
          >
            {pinned ? (
              <Pin className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
            ) : (
              <PinOff className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
            )}
            <span>{pinned ? '置顶' : '未置顶'}</span>
          </button>

          <button
            type="button"
            onClick={() => void handleManualRefresh()}
            title="刷新时间轴"
            aria-label="刷新时间轴"
            className="flex h-6 w-6 items-center justify-center rounded-md border transition-colors"
            style={{
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-muted)',
            }}
          >
            <RefreshCw
              className={`h-3 w-3 ${refreshing ? 'animate-spin' : ''}`}
              strokeWidth={2}
              aria-hidden="true"
            />
          </button>

          <button
            type="button"
            onClick={() => void handleOpenIssues()}
            title={issuesUrl ? `反馈建议 / Issues (${issuesUrl})` : '反馈建议 / GitHub Issues'}
            aria-label="打开反馈 Issues 页面"
            className="flex h-6 w-6 items-center justify-center rounded-md border transition-colors"
            style={{
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-muted)',
            }}
          >
            <MessageSquarePlus className="h-3.5 w-3.5" strokeWidth={2} aria-hidden="true" />
          </button>

          <button
            type="button"
            onClick={() => setTheme((prev) => (prev === 'paper' ? 'obsidian' : 'paper'))}
            title={theme === 'paper' ? '切换到暗黑石墨主题' : '切换到暖纸便签主题'}
            aria-label="切换主题"
            className="flex h-6 w-6 items-center justify-center rounded-md border transition-colors"
            style={{
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-muted)',
            }}
          >
            {theme === 'paper' ? (
              <Moon className="h-3.5 w-3.5" strokeWidth={2} aria-hidden="true" />
            ) : (
              <Sun className="h-3.5 w-3.5" strokeWidth={2} aria-hidden="true" />
            )}
          </button>

          <button
            type="button"
            onClick={() => void desktopAPI.windowMinimize()}
            title="最小化"
            aria-label="最小化窗口"
            className="flex h-6 w-6 items-center justify-center rounded-md transition-colors hover:opacity-80"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <Minus className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
          </button>

          <button
            type="button"
            onClick={() => void desktopAPI.windowClose()}
            title="关闭"
            aria-label="关闭窗口"
            className="flex h-6 w-6 items-center justify-center rounded-md transition-colors hover:opacity-80"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <X className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
          </button>
        </div>
      </header>

      {/* Controls Bar: Project Selector + New Todo + Filter Pills + Agent Identity */}
      <section
        className="shrink-0 space-y-2 border-b px-3 py-2"
        style={{ borderColor: 'var(--paper-border)' }}
      >
        {/* Row 1: Project Selector & + New Button */}
        <div className="flex items-center gap-2">
          <div className="relative flex min-w-0 flex-1 items-center">
            <FolderGit2
              className="pointer-events-none absolute left-2 h-3.5 w-3.5 shrink-0"
              strokeWidth={1.9}
              style={{ color: 'var(--paper-accent)' }}
              aria-hidden="true"
            />
            <select
              aria-label="选择项目"
              value={selectedProjectKey}
              onChange={(e) => void handleSelectProject(e.target.value)}
              title={selectedProjectKey}
              className="w-full rounded-lg border py-1 pr-2 pl-7 text-xs font-medium outline-none"
              style={{
                backgroundColor: 'var(--paper-card)',
                borderColor: 'var(--paper-border-strong)',
                color: 'var(--paper-ink)',
              }}
            >
              {projectOptions.map((p) => {
                const pending = p.open_count + p.in_progress_count;
                return (
                  <option key={p.project_key} value={p.project_key}>
                    {p.project_name} ({pending}/{p.total_count})
                  </option>
                );
              })}
            </select>
          </div>
          <button
            type="button"
            onClick={() => setComposerOpen((prev) => !prev)}
            className="inline-flex shrink-0 items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium text-white transition-opacity hover:opacity-90"
            style={{ backgroundColor: 'var(--paper-accent)' }}
          >
            {composerOpen ? (
              <>
                <ChevronUp className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
                <span>收起</span>
              </>
            ) : (
              <>
                <Plus className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
                <span>新建</span>
              </>
            )}
          </button>
        </div>

        {/* Row 2: Filter Pills & Agent Identity Chip */}
        <div className="flex flex-wrap items-center justify-between gap-1.5">
          <div className="flex flex-wrap items-center gap-1">
            {(
              [
                { key: 'all', label: `全部 ${counts.all}`, Icon: Layers },
                { key: 'active', label: `未完成 ${counts.active}`, Icon: Clock },
                { key: 'done', label: `已完成 ${counts.done}`, Icon: CheckCircle2 },
              ] as const
            ).map(({ key, label, Icon }) => {
              const selected = filterMode === key;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => setFilterMode(key)}
                  className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors"
                  style={
                    selected
                      ? {
                          backgroundColor: 'var(--paper-accent-soft)',
                          color: 'var(--paper-accent)',
                        }
                      : {
                          backgroundColor: 'transparent',
                          color: 'var(--paper-ink-muted)',
                        }
                  }
                >
                  <Icon className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
                  <span>{label}</span>
                </button>
              );
            })}
            <button
              type="button"
              onClick={() => setOnlyMine((prev) => !prev)}
              className="inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10.5px] transition-colors"
              style={
                onlyMine
                  ? {
                      borderColor: 'var(--paper-accent-ring)',
                      backgroundColor: 'var(--paper-accent-soft)',
                      color: 'var(--paper-accent)',
                    }
                  : {
                      borderColor: 'var(--paper-border)',
                      color: 'var(--paper-ink-faint)',
                    }
              }
            >
              <UserCheck className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>我的</span>
            </button>
          </div>

          {editingAgent ? (
            <form onSubmit={handleSaveAgent} className="flex items-center gap-1">
              <input
                type="text"
                value={agentDraft}
                onChange={(e) => setAgentDraft(e.target.value)}
                className="font-mono-tabular w-28 rounded border px-1.5 py-0.5 text-[10.5px] outline-none"
                style={{
                  backgroundColor: 'var(--paper-card)',
                  borderColor: 'var(--paper-accent)',
                  color: 'var(--paper-ink)',
                }}
                aria-label="当前操作身份"
                autoFocus
              />
              <button
                type="submit"
                className="rounded px-1.5 py-0.5 text-[10.5px] font-medium text-white"
                style={{ backgroundColor: 'var(--paper-accent)' }}
              >
                确定
              </button>
            </form>
          ) : (
            <button
              type="button"
              onClick={() => {
                setAgentDraft(agentId);
                setEditingAgent(true);
              }}
              title="点击修改当前桌面操作 Agent 身份"
              className="font-mono-tabular inline-flex max-w-full items-center gap-1 break-all rounded-md border px-1.5 py-0.5 text-[10.5px]"
              style={{
                borderColor: 'var(--paper-border)',
                backgroundColor: 'var(--paper-card)',
                color: 'var(--paper-ink-muted)',
              }}
            >
              <UserCog className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>{agentId}</span>
            </button>
          )}
        </div>

        {/* Collapsible New Todo Composer */}
        {composerOpen && (
          <form
            onSubmit={(e) => void handleCreateTodo(e)}
            className="space-y-1.5 rounded-xl border p-2.5"
            style={{
              backgroundColor: 'var(--paper-card)',
              borderColor: 'var(--paper-border-strong)',
            }}
          >
            <input
              type="text"
              value={newTitle}
              onChange={(e) => setNewTitle(e.target.value)}
              placeholder="输入待办标题（将写入当前项目时间轴）"
              className="w-full rounded-md border px-2 py-1 text-xs outline-none"
              style={{
                backgroundColor: 'var(--paper-bg)',
                borderColor: 'var(--paper-border-strong)',
                color: 'var(--paper-ink)',
              }}
              autoFocus
            />
            <textarea
              rows={2}
              value={newNotes}
              onChange={(e) => setNewNotes(e.target.value)}
              placeholder="备注说明（可选）"
              className="w-full resize-none rounded-md border px-2 py-1 text-[11px] outline-none"
              style={{
                backgroundColor: 'var(--paper-bg)',
                borderColor: 'var(--paper-border)',
                color: 'var(--paper-ink)',
              }}
            />
            <div className="flex flex-wrap items-center justify-between gap-2">
              <input
                type="text"
                value={newOwner}
                onChange={(e) => setNewOwner(e.target.value)}
                placeholder="指定归属 Agent（留空为待认领）"
                className="font-mono-tabular min-w-0 flex-1 rounded-md border px-2 py-1 text-[11px] outline-none"
                style={{
                  backgroundColor: 'var(--paper-bg)',
                  borderColor: 'var(--paper-border)',
                  color: 'var(--paper-ink)',
                }}
              />
              <div className="flex shrink-0 items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => setComposerOpen(false)}
                  className="rounded-md border px-2 py-1 text-[11px]"
                  style={{
                    borderColor: 'var(--paper-border-strong)',
                    color: 'var(--paper-ink-muted)',
                  }}
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={busy || !newTitle.trim()}
                  className="inline-flex items-center gap-1 rounded-md px-2.5 py-1 text-[11px] font-medium text-white disabled:opacity-50"
                  style={{ backgroundColor: 'var(--paper-accent)' }}
                >
                  <Plus className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
                  <span>创建待办</span>
                </button>
              </div>
            </div>
          </form>
        )}
      </section>

      {/* Non-Blocking Error Banner */}
      {errorMsg && (
        <div
          role="alert"
          className="mx-3 mt-2 flex shrink-0 items-start justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-[11px]"
          style={{
            backgroundColor: 'var(--paper-danger-soft)',
            borderColor: 'var(--paper-danger)',
            color: 'var(--paper-danger)',
          }}
        >
          <span className="min-w-0 flex-1 break-words">{errorMsg}</span>
          <button
            type="button"
            onClick={() => setErrorMsg(null)}
            className="shrink-0 font-medium underline"
          >
            关闭
          </button>
        </div>
      )}

      {/* Main Vertical Timeline List */}
      <main className="sticky-scroll min-h-0 flex-1 overflow-y-auto overflow-x-hidden px-3 py-3">
        {loading ? (
          <div
            className="flex h-full items-center justify-center text-xs"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            正在读取项目时间轴...
          </div>
        ) : visibleTodos.length === 0 ? (
          <div className="flex h-full flex-col items-center justify-center px-4 text-center">
            <div
              className="w-full max-w-[260px] rounded-xl border border-dashed p-4"
              style={{
                borderColor: 'var(--paper-border-strong)',
                backgroundColor: 'var(--paper-card)',
              }}
            >
              <p className="text-xs font-medium" style={{ color: 'var(--paper-ink)' }}>
                {todos.length === 0 ? '当前项目暂无待办事项' : '当前筛选条件下没有待办'}
              </p>
              <p
                className="mt-1 text-[11px] leading-relaxed"
                style={{ color: 'var(--paper-ink-faint)' }}
              >
                {todos.length === 0
                  ? '点击右上角“+ 新建”添加第一条任务，或由 AI Agent 通过 MCP 自动写入。'
                  : '切换筛选标签或取消“我的”筛选即可查看全部时间轴记录。'}
              </p>
              {todos.length === 0 && (
                <button
                  type="button"
                  onClick={() => setComposerOpen(true)}
                  className="mt-3 inline-flex items-center gap-1 rounded-lg px-3 py-1 text-xs font-medium text-white"
                  style={{ backgroundColor: 'var(--paper-accent)' }}
                >
                  <Plus className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
                  <span>创建第一条待办</span>
                </button>
              )}
            </div>
          </div>
        ) : (
          <div className="flex flex-col">
            {visibleTodos.map((todo, idx) => (
              <TimelineItem
                key={todo.id}
                todo={todo}
                isFirst={idx === 0}
                isLast={idx === visibleTodos.length - 1}
                currentAgentId={agentId}
                busy={busy}
                onClaim={handleClaim}
                onComplete={handleComplete}
                onReopen={handleReopen}
                onUpdate={handleUpdate}
                onLoadEvents={handleLoadEvents}
              />
            ))}
          </div>
        )}
      </main>

      {/* Slim Sticky-Note Footer with Version & Feedback -> GitHub Issues */}
      <footer
        className="flex shrink-0 items-center justify-between gap-2 border-t px-3 py-1.5 text-[10.5px]"
        style={{
          borderColor: 'var(--paper-border)',
          backgroundColor: 'var(--paper-bg)',
          color: 'var(--paper-ink-faint)',
        }}
      >
        <span className="font-mono-tabular">v{appVersion} · 本地 WAL 实时协同</span>
        <button
          type="button"
          onClick={() => void handleOpenIssues()}
          title={issuesUrl ? `打开 GitHub Issues: ${issuesUrl}` : '反馈问题 / GitHub Issues'}
          className="no-drag inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[10.5px] font-medium transition-colors hover:opacity-85"
          style={{
            borderColor: 'var(--paper-border-strong)',
            backgroundColor: 'var(--paper-card)',
            color: 'var(--paper-accent)',
          }}
        >
          <MessageSquarePlus className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
          <span>反馈 / Issues</span>
          <ExternalLink className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
        </button>
      </footer>
    </div>
  );
}

export default App;
