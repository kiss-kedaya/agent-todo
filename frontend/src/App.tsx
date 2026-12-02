import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Bot,
  ChevronDown,
  ChevronRight,
  ClipboardList,
  Droplet,
  ExternalLink,
  FolderGit2,
  Keyboard,
  Maximize2,
  MessageSquarePlus,
  Minimize2,
  Minus,
  Moon,
  Pin,
  PinOff,
  RefreshCw,
  RotateCcw,
  Search,
  StickyNote,
  Sun,
  UserCog,
  X,
} from 'lucide-react';
import { MiniStickyView } from './components/MiniStickyView';
import { QuickCreateBar } from './components/QuickCreateBar';
import { ShortcutsPopover } from './components/ShortcutsPopover';
import { TimelineItem } from './components/TimelineItem';
import {
  formatError,
  formatIncompleteChecklistMarkdown,
  formatTodoChecklistItem,
  getDayGroupKey,
} from './lib/format';
import { desktopAPI } from './lib/wails';
import type {
  AgentFilterMode,
  DayGroupKey,
  DesktopPrefs,
  FilterMode,
  ProjectSummary,
  ThemeMode,
  Todo,
  TodoEvent,
} from './types/todo';

const THEME_STORAGE_KEY = 'kedaya_todo_theme';
const AGENT_STORAGE_KEY = 'kedaya_todo_agent_id';
const OPACITY_STEPS = [1.0, 0.9, 0.78] as const;
const UNDO_DELAY_MS = 4500;

interface PendingDeleteEntry {
  todo: Todo;
  force: boolean;
  timerId: number;
}

interface ToastState {
  id: number;
  kind: 'info' | 'undo';
  message: string;
}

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

function normalizeTheme(raw: string | undefined): ThemeMode {
  return raw?.trim().toLowerCase() === 'obsidian' ? 'obsidian' : 'paper';
}

function nextOpacityStep(current: number): number {
  if (current >= 0.95) return OPACITY_STEPS[1];
  if (current >= 0.84) return OPACITY_STEPS[2];
  return OPACITY_STEPS[0];
}

export function App() {
  const [theme, setTheme] = useState<ThemeMode>(readInitialTheme);
  const [pinned, setPinned] = useState(true);
  const [miniMode, setMiniMode] = useState(false);
  const [opacity, setOpacity] = useState(1.0);
  const [projects, setProjects] = useState<ProjectSummary[]>([]);
  const [selectedProjectKey, setSelectedProjectKey] = useState('');
  const [defaultProjectName, setDefaultProjectName] = useState('');
  const [todos, setTodos] = useState<Todo[]>([]);
  const [filterMode, setFilterMode] = useState<FilterMode>('all');
  const [agentFilter, setAgentFilter] = useState<AgentFilterMode>('all');
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [earlierCollapsed, setEarlierCollapsed] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);

  const [agentId, setAgentId] = useState('desktop:user');
  const [editingAgent, setEditingAgent] = useState(false);
  const [agentDraft, setAgentDraft] = useState('desktop:user');
  const [appVersion, setAppVersion] = useState('0.1.0');
  const [issuesUrl, setIssuesUrl] = useState('');

  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [livePulse, setLivePulse] = useState(false);

  const [pendingDeleteId, setPendingDeleteId] = useState<string | null>(null);
  const [toast, setToast] = useState<ToastState | null>(null);

  const selectedProjectRef = useRef(selectedProjectKey);
  selectedProjectRef.current = selectedProjectKey;
  const agentIdRef = useRef(agentId);
  agentIdRef.current = agentId;
  const prefsRef = useRef<DesktopPrefs | null>(null);
  const pendingDeleteRef = useRef<PendingDeleteEntry | null>(null);
  const toastTimerRef = useRef<number | null>(null);

  const quickInputRef = useRef<HTMLInputElement | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    try {
      localStorage.setItem(THEME_STORAGE_KEY, theme);
    } catch {
      // ignore
    }
  }, [theme]);

  const showInfoToast = useCallback((message: string, durationMs = 2200) => {
    if (pendingDeleteRef.current) {
      return;
    }
    if (toastTimerRef.current !== null) {
      window.clearTimeout(toastTimerRef.current);
      toastTimerRef.current = null;
    }
    const id = Date.now();
    setToast({ id, kind: 'info', message });
    toastTimerRef.current = window.setTimeout(() => {
      setToast((prev) => (prev?.id === id ? null : prev));
      toastTimerRef.current = null;
    }, durationMs);
  }, []);

  const refreshData = useCallback(async (projectKeyOverride?: string) => {
    const targetProject = projectKeyOverride ?? selectedProjectRef.current;
    const [nextProjects, nextTodos] = await Promise.all([
      desktopAPI.listProjects(),
      desktopAPI.listTodos(targetProject, true, ''),
    ]);
    setProjects(nextProjects ?? []);
    setTodos(nextTodos ?? []);
  }, []);

  const commitPendingDelete = useCallback(
    async (entry: PendingDeleteEntry, skipRefresh = false) => {
      window.clearTimeout(entry.timerId);
      if (pendingDeleteRef.current?.todo.id === entry.todo.id) {
        pendingDeleteRef.current = null;
        setPendingDeleteId(null);
      }
      setToast((prev) => (prev?.kind === 'undo' ? null : prev));

      try {
        await desktopAPI.deleteTodo(
          entry.todo.id,
          agentIdRef.current,
          entry.todo.version,
          entry.force,
        );
        if (!skipRefresh) {
          await refreshData();
        }
      } catch (err) {
        setErrorMsg(formatError(err));
        if (!skipRefresh) {
          await refreshData().catch(() => {});
        }
      }
    },
    [refreshData],
  );

  const flushPendingDelete = useCallback(
    async (skipRefresh = false) => {
      const current = pendingDeleteRef.current;
      if (current) {
        await commitPendingDelete(current, skipRefresh);
      }
    },
    [commitPendingDelete],
  );

  const persistPrefsPatch = useCallback(async (patch: Partial<DesktopPrefs>) => {
    const base: DesktopPrefs = prefsRef.current ?? {
      theme: 'paper',
      pinned: true,
      miniMode: false,
      opacity: 1.0,
      windowX: 0,
      windowY: 0,
      windowWidth: 420,
      windowHeight: 660,
      expandedWidth: 420,
      expandedHeight: 660,
      agentId: agentIdRef.current,
      lastProjectKey: selectedProjectRef.current,
      hasBounds: false,
    };
    const next = { ...base, ...patch };
    prefsRef.current = next;
    try {
      const saved = await desktopAPI.savePreferences(next);
      prefsRef.current = saved;
    } catch {
      // ignore non-critical prefs save failures
    }
  }, []);

  useEffect(() => {
    let cancelled = false;

    const bootstrap = async () => {
      setLoading(true);
      setErrorMsg(null);
      try {
        const init = await desktopAPI.getInitialState();
        if (cancelled) return;

        const prefs = init.prefs;
        if (prefs) {
          prefsRef.current = prefs;
          setTheme(normalizeTheme(prefs.theme));
          setPinned(prefs.pinned);
          setMiniMode(Boolean(prefs.miniMode));
          setOpacity(typeof prefs.opacity === 'number' && prefs.opacity > 0 ? prefs.opacity : 1.0);
        } else {
          setPinned(init.pinned);
        }

        let resolvedAgent = init.agentId || prefs?.agentId || 'desktop:user';
        try {
          const savedAgent = localStorage.getItem(AGENT_STORAGE_KEY);
          if (!init.prefs?.agentId && savedAgent && savedAgent.trim()) {
            resolvedAgent = savedAgent.trim();
          }
        } catch {
          // ignore
        }

        const initialProject = init.defaultProjectKey || prefs?.lastProjectKey || '';
        setProjects(init.projects ?? []);
        setSelectedProjectKey(initialProject);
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

    const handleBeforeUnload = () => {
      const pending = pendingDeleteRef.current;
      if (pending) {
        window.clearTimeout(pending.timerId);
        pendingDeleteRef.current = null;
        void desktopAPI
          .deleteTodo(pending.todo.id, agentIdRef.current, pending.todo.version, pending.force)
          .catch(() => {});
      }
    };
    window.addEventListener('beforeunload', handleBeforeUnload);

    return () => {
      cancelled = true;
      unsubscribe();
      window.removeEventListener('beforeunload', handleBeforeUnload);
      if (toastTimerRef.current !== null) {
        window.clearTimeout(toastTimerRef.current);
      }
      const pending = pendingDeleteRef.current;
      if (pending) {
        window.clearTimeout(pending.timerId);
        pendingDeleteRef.current = null;
        void desktopAPI
          .deleteTodo(pending.todo.id, agentIdRef.current, pending.todo.version, pending.force)
          .catch(() => {});
      }
    };
  }, [refreshData]);

  const handleSelectProject = async (nextKey: string) => {
    await flushPendingDelete(true);
    setSelectedProjectKey(nextKey);
    setErrorMsg(null);
    void persistPrefsPatch({ lastProjectKey: nextKey });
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

  const handleTogglePin = useCallback(async () => {
    try {
      const next = await desktopAPI.setAlwaysOnTop(!pinned);
      setPinned(next);
      if (prefsRef.current) {
        prefsRef.current = { ...prefsRef.current, pinned: next };
      }
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  }, [pinned]);

  const handleToggleTheme = useCallback(async () => {
    const next: ThemeMode = theme === 'paper' ? 'obsidian' : 'paper';
    setTheme(next);
    try {
      const saved = await desktopAPI.setTheme(next);
      prefsRef.current = saved;
      setTheme(normalizeTheme(saved.theme));
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  }, [theme]);

  const handleCycleOpacity = useCallback(async () => {
    const next = nextOpacityStep(opacity);
    setOpacity(next);
    try {
      const saved = await desktopAPI.setWindowOpacity(next);
      prefsRef.current = saved;
      setOpacity(saved.opacity);
      showInfoToast(`窗口透明度已设为 ${Math.round(saved.opacity * 100)}%`, 1600);
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  }, [opacity, showInfoToast]);

  const handleToggleMiniMode = useCallback(async () => {
    const nextMini = !miniMode;
    setMiniMode(nextMini);
    if (nextMini) {
      setShortcutsOpen(false);
    }
    try {
      const saved = await desktopAPI.setMiniMode(nextMini);
      prefsRef.current = saved;
      setMiniMode(saved.miniMode);
    } catch (err) {
      setMiniMode(!nextMini);
      setErrorMsg(formatError(err));
    }
  }, [miniMode]);

  const handleCloseWindow = async () => {
    await flushPendingDelete(true);
    await desktopAPI.windowClose();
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
    void persistPrefsPatch({ agentId: cleaned });
    showInfoToast(`已切换当前身份为 ${cleaned}`, 1800);
  };

  const handleQuickCreate = async (
    title: string,
    notes: string,
    ownerAgent: string,
    status: string,
  ): Promise<boolean> => {
    setBusy(true);
    setErrorMsg(null);
    try {
      if (status) {
        await desktopAPI.createTodoWithStatus(
          selectedProjectKey,
          title,
          notes,
          agentId,
          ownerAgent,
          status,
        );
      } else {
        await desktopAPI.createTodo(selectedProjectKey, title, notes, ownerAgent, agentId);
      }
      await refreshData();
      showInfoToast(ownerAgent ? `已创建并指派给 @${ownerAgent}` : '已创建新待办', 1800);
      return true;
    } catch (err) {
      setErrorMsg(formatError(err));
      return false;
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

  const handleConfirmWaiting = async (todo: Todo) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.claimTodo(todo.id, agentId, todo.version, false);
      await refreshData();
      showInfoToast('已确认推进为进行中', 1600);
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const handleToggleWaiting = async (todo: Todo) => {
    setBusy(true);
    setErrorMsg(null);
    const nextStatus =
      todo.status === 'waiting' ? (todo.owner_agent ? 'in_progress' : 'open') : 'waiting';
    try {
      await desktopAPI.updateTodo({
        id: todo.id,
        agent_id: agentId,
        status: nextStatus,
        expected_version: todo.version,
        force: false,
      });
      await refreshData();
      showInfoToast(nextStatus === 'waiting' ? '已标记为待确认' : '已恢复推进状态', 1600);
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const handleComplete = async (todo: Todo, force = false) => {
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

  const handleRequestDelete = (todo: Todo) => {
    if (pendingDeleteRef.current) {
      void flushPendingDelete(false);
    }
    if (toastTimerRef.current !== null) {
      window.clearTimeout(toastTimerRef.current);
      toastTimerRef.current = null;
    }

    const entry: PendingDeleteEntry = {
      todo,
      force: false,
      timerId: 0,
    };
    entry.timerId = window.setTimeout(() => {
      void commitPendingDelete(entry);
    }, UNDO_DELAY_MS);

    pendingDeleteRef.current = entry;
    setPendingDeleteId(todo.id);
    setToast({
      id: Date.now(),
      kind: 'undo',
      message: `已删除「${todo.title}」`,
    });
  };

  const handleUndoDelete = () => {
    const pending = pendingDeleteRef.current;
    if (!pending) return;
    window.clearTimeout(pending.timerId);
    pendingDeleteRef.current = null;
    setPendingDeleteId(null);
    showInfoToast('已撤销删除，记录完整保留', 1800);
  };

  const handleDismissToast = () => {
    if (toast?.kind === 'undo') {
      void flushPendingDelete(false);
    } else {
      if (toastTimerRef.current !== null) {
        window.clearTimeout(toastTimerRef.current);
        toastTimerRef.current = null;
      }
      setToast(null);
    }
  };

  const handleCopySingleItem = async (todo: Todo) => {
    try {
      await navigator.clipboard.writeText(formatTodoChecklistItem(todo));
      showInfoToast('已复制待办到剪贴板', 1600);
    } catch {
      // ignore clipboard errors
    }
  };

  const handleLoadEvents = (todoId: string): Promise<TodoEvent[]> => {
    return desktopAPI.listEvents(todoId);
  };

  const activeTodos = useMemo(() => {
    if (!pendingDeleteId) return todos;
    return todos.filter((t) => t.id !== pendingDeleteId);
  }, [todos, pendingDeleteId]);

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
        waiting_count: 0,
        in_progress_count: 0,
        done_count: 0,
        last_updated_at: '',
      },
      ...projects,
    ];
  }, [projects, selectedProjectKey, defaultProjectName]);

  const activeProjectName = useMemo(() => {
    const found = projectOptions.find((p) => p.project_key === selectedProjectKey);
    return found?.project_name || defaultProjectName || selectedProjectKey;
  }, [projectOptions, selectedProjectKey, defaultProjectName]);

  const knownAgents = useMemo(() => {
    const set = new Set<string>();
    if (agentId) set.add(agentId);
    for (const t of activeTodos) {
      if (t.owner_agent) set.add(t.owner_agent);
      if (t.created_by) set.add(t.created_by);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [activeTodos, agentId]);

  const ownerAgents = useMemo(() => {
    const set = new Set<string>();
    for (const t of activeTodos) {
      if (t.owner_agent) set.add(t.owner_agent);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [activeTodos]);

  const counts = useMemo(() => {
    let active = 0;
    let waiting = 0;
    let done = 0;
    for (const t of activeTodos) {
      if (t.status === 'done') {
        done += 1;
      } else {
        active += 1;
        if (t.status === 'waiting') {
          waiting += 1;
        }
      }
    }
    return { all: activeTodos.length, active, waiting, done };
  }, [activeTodos]);

  const handleCopyChecklist = async () => {
    const incomplete = activeTodos.filter((t) => t.status !== 'done');
    if (incomplete.length === 0) {
      showInfoToast('当前项目没有未完成待办可复制', 1800);
      return;
    }
    try {
      await navigator.clipboard.writeText(
        formatIncompleteChecklistMarkdown(activeProjectName, incomplete),
      );
      showInfoToast(`已复制 ${incomplete.length} 条未完成清单`, 2000);
    } catch {
      setErrorMsg('无法访问系统剪贴板');
    }
  };

  const visibleTodos = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return activeTodos.filter((t) => {
      if (filterMode === 'active' && t.status === 'done') return false;
      if (filterMode === 'waiting' && t.status !== 'waiting') return false;
      if (filterMode === 'done' && t.status !== 'done') return false;

      if (agentFilter === 'mine' && t.owner_agent !== agentId) return false;
      if (agentFilter === 'unclaimed' && t.owner_agent !== '') return false;
      if (
        agentFilter !== 'all' &&
        agentFilter !== 'mine' &&
        agentFilter !== 'unclaimed' &&
        t.owner_agent !== agentFilter
      ) {
        return false;
      }

      if (q) {
        const hay = `${t.title}\n${t.notes}\n${t.owner_agent}\n${t.created_by}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [activeTodos, filterMode, agentFilter, agentId, searchQuery]);

  const groupedTimeline = useMemo(() => {
    const buckets: Record<DayGroupKey, Todo[]> = {
      today: [],
      yesterday: [],
      earlier: [],
    };
    const nowMs = Date.now();
    for (const item of visibleTodos) {
      buckets[getDayGroupKey(item.created_at, nowMs)].push(item);
    }
    const defs: Array<{ key: DayGroupKey; label: string; items: Todo[] }> = [
      { key: 'today', label: '今天', items: buckets.today },
      { key: 'yesterday', label: '昨天', items: buckets.yesterday },
      { key: 'earlier', label: '更早', items: buckets.earlier },
    ];
    return defs.filter((g) => g.items.length > 0);
  }, [visibleTodos]);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey) return;

      if (e.key === 'Escape') {
        if (shortcutsOpen) {
          setShortcutsOpen(false);
          return;
        }
        if (editingAgent) {
          setEditingAgent(false);
          return;
        }
        if (searchOpen || searchQuery) {
          setSearchQuery('');
          setSearchOpen(false);
          return;
        }
        if (toast && toast.kind !== 'undo') {
          setToast(null);
          return;
        }
        const activeEl = document.activeElement as HTMLElement | null;
        activeEl?.blur();
        return;
      }

      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target?.isContentEditable) {
        return;
      }

      if (e.key === 'n' || e.key === 'N') {
        e.preventDefault();
        quickInputRef.current?.focus();
      } else if (e.key === '/') {
        if (!miniMode) {
          e.preventDefault();
          setSearchOpen(true);
          window.setTimeout(() => searchInputRef.current?.focus(), 0);
        }
      } else if (e.key === '1') {
        setFilterMode('all');
      } else if (e.key === '2') {
        setFilterMode('active');
      } else if (e.key === '3') {
        setFilterMode('waiting');
      } else if (e.key === '4') {
        setFilterMode('done');
      } else if (e.key === 't' || e.key === 'T') {
        e.preventDefault();
        void handleToggleTheme();
      } else if (e.key === 'p' || e.key === 'P') {
        e.preventDefault();
        void handleTogglePin();
      } else if (e.key === 'm' || e.key === 'M') {
        e.preventDefault();
        void handleToggleMiniMode();
      } else if (e.key === '?') {
        e.preventDefault();
        setShortcutsOpen((prev) => !prev);
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [
    shortcutsOpen,
    editingAgent,
    searchOpen,
    searchQuery,
    toast,
    miniMode,
    handleToggleTheme,
    handleTogglePin,
    handleToggleMiniMode,
  ]);

  const opacityPct = Math.round(opacity * 100);

  return (
    <div
      className="sticky-paper-surface relative flex h-full w-full flex-col overflow-hidden border"
      style={{ borderColor: 'var(--paper-border-strong)' }}
    >
      {/* Subtle Top Sticky Tape Accent */}
      <div className="h-1 w-full shrink-0" style={{ background: 'var(--paper-tape)' }} />

      {/* Single Slim Frameless Draggable Header */}
      <header
        className="drag-region flex shrink-0 items-center justify-between gap-1.5 border-b px-2.5 py-1.5"
        style={{ borderColor: 'var(--paper-border)' }}
      >
        <div className="flex min-w-0 items-center gap-1.5">
          <span
            className="flex h-5 w-5 shrink-0 items-center justify-center rounded-md text-white"
            style={{ backgroundColor: 'var(--paper-accent)' }}
            aria-hidden="true"
          >
            <StickyNote className="h-3.5 w-3.5" strokeWidth={2.1} />
          </span>
          <span className="truncate text-[12px] font-semibold tracking-tight">Kedaya Todo</span>
          <span
            className={`h-2 w-2 shrink-0 rounded-full transition-transform ${
              livePulse ? 'scale-125' : 'scale-100'
            }`}
            style={{
              backgroundColor: livePulse ? 'var(--paper-accent)' : 'var(--paper-done)',
            }}
            title="已开启本地 SQLite WAL 实时同步"
          />
          {miniMode && (
            <span
              className="font-mono-tabular inline-flex h-4 min-w-[18px] shrink-0 items-center justify-center rounded-full px-1.5 text-[10px] font-semibold leading-none"
              style={{
                backgroundColor:
                  counts.waiting > 0 ? 'var(--paper-amber-soft)' : 'var(--paper-accent-soft)',
                color: counts.waiting > 0 ? 'var(--paper-amber)' : 'var(--paper-accent)',
              }}
              title="当前未完成任务数"
            >
              {counts.active}
            </span>
          )}
        </div>

        <div className="no-drag flex shrink-0 items-center gap-0.5">
          <button
            type="button"
            onClick={() => void handleTogglePin()}
            title={pinned ? '取消桌面置顶 (P)' : '固定到桌面最前 (P)'}
            aria-label={pinned ? '取消桌面置顶' : '固定到桌面最前'}
            className="flex h-[22px] w-[22px] items-center justify-center rounded-md border transition-colors"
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
          </button>

          <button
            type="button"
            onClick={() => void handleToggleMiniMode()}
            title={miniMode ? '展开完整便签 (M)' : '切换迷你便签模式 (M)'}
            aria-label={miniMode ? '展开完整便签' : '切换迷你便签模式'}
            className="flex h-[22px] w-[22px] items-center justify-center rounded-md border transition-colors"
            style={
              miniMode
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
            {miniMode ? (
              <Maximize2 className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
            ) : (
              <Minimize2 className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
            )}
          </button>

          <button
            type="button"
            onClick={() => void handleCycleOpacity()}
            title={`切换窗口透明度（当前 ${opacityPct}%）`}
            aria-label={`窗口透明度 ${opacityPct}%`}
            className="font-mono-tabular flex h-[22px] items-center gap-0.5 rounded-md border px-1 text-[9.5px] font-medium transition-colors"
            style={{
              borderColor: opacity < 0.99 ? 'var(--paper-accent-ring)' : 'var(--paper-border)',
              backgroundColor: opacity < 0.99 ? 'var(--paper-accent-soft)' : 'transparent',
              color: opacity < 0.99 ? 'var(--paper-accent)' : 'var(--paper-ink-muted)',
            }}
          >
            <Droplet className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
            {!miniMode && <span>{opacityPct}%</span>}
          </button>

          <button
            type="button"
            onClick={() => void handleToggleTheme()}
            title={theme === 'paper' ? '切换到暗黑石墨主题 (T)' : '切换到暖纸便签主题 (T)'}
            aria-label="切换主题"
            className="flex h-[22px] w-[22px] items-center justify-center rounded-md border transition-colors"
            style={{
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-muted)',
            }}
          >
            {theme === 'paper' ? (
              <Moon className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
            ) : (
              <Sun className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
            )}
          </button>

          <button
            type="button"
            onClick={() => setShortcutsOpen((prev) => !prev)}
            title="快捷键说明 (?)"
            aria-label="快捷键说明"
            className="flex h-[22px] w-[22px] items-center justify-center rounded-md border transition-colors"
            style={{
              borderColor: shortcutsOpen ? 'var(--paper-accent-ring)' : 'var(--paper-border)',
              backgroundColor: shortcutsOpen ? 'var(--paper-accent-soft)' : 'transparent',
              color: shortcutsOpen ? 'var(--paper-accent)' : 'var(--paper-ink-muted)',
            }}
          >
            <Keyboard className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
          </button>

          <button
            type="button"
            onClick={() => void handleOpenIssues()}
            title={issuesUrl ? `反馈建议 / Issues (${issuesUrl})` : '反馈建议 / GitHub Issues'}
            aria-label="打开反馈 Issues 页面"
            className="flex h-[22px] w-[22px] items-center justify-center rounded-md border transition-colors"
            style={{
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-muted)',
            }}
          >
            <MessageSquarePlus className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
          </button>

          <button
            type="button"
            onClick={() => void desktopAPI.windowMinimize()}
            title="最小化"
            aria-label="最小化窗口"
            className="flex h-[22px] w-[22px] items-center justify-center rounded-md transition-colors hover:opacity-80"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <Minus className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
          </button>

          <button
            type="button"
            onClick={() => void handleCloseWindow()}
            title="关闭"
            aria-label="关闭窗口"
            className="flex h-[22px] w-[22px] items-center justify-center rounded-md transition-colors hover:opacity-80"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <X className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
          </button>
        </div>
      </header>

      {miniMode ? (
        <MiniStickyView
          todos={activeTodos}
          knownAgents={knownAgents}
          currentAgentId={agentId}
          busy={busy}
          quickInputRef={quickInputRef}
          onCreate={handleQuickCreate}
          onComplete={(todo) => handleComplete(todo, false)}
          onExpand={() => void handleToggleMiniMode()}
        />
      ) : (
        <>
          {/* Compact Controls Bar */}
          <section
            className="shrink-0 space-y-1.5 border-b px-3 py-2"
            style={{ borderColor: 'var(--paper-border)' }}
          >
            {/* Row 1: Project Selector + Agent Identity + Refresh */}
            <div className="flex items-center gap-1.5">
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
                    const pending =
                      p.open_count + (p.waiting_count ?? 0) + p.in_progress_count;
                    return (
                      <option key={p.project_key} value={p.project_key}>
                        {p.project_name} ({pending}/{p.total_count})
                      </option>
                    );
                  })}
                </select>
              </div>

              {editingAgent ? (
                <form onSubmit={handleSaveAgent} className="flex shrink-0 items-center gap-1">
                  <input
                    type="text"
                    value={agentDraft}
                    onChange={(e) => setAgentDraft(e.target.value)}
                    className="font-mono-tabular w-24 rounded border px-1.5 py-0.5 text-[10.5px] outline-none"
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
                  className="font-mono-tabular inline-flex max-w-[116px] shrink-0 items-center gap-1 truncate rounded-lg border px-2 py-1 text-[10.5px]"
                  style={{
                    borderColor: 'var(--paper-border)',
                    backgroundColor: 'var(--paper-card)',
                    color: 'var(--paper-ink-muted)',
                  }}
                >
                  <UserCog className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
                  <span className="truncate">{agentId}</span>
                </button>
              )}

              <button
                type="button"
                onClick={() => void handleManualRefresh()}
                title="刷新时间轴"
                aria-label="刷新时间轴"
                className="flex h-[26px] w-[26px] shrink-0 items-center justify-center rounded-lg border transition-colors"
                style={{
                  borderColor: 'var(--paper-border)',
                  backgroundColor: 'var(--paper-card)',
                  color: 'var(--paper-ink-muted)',
                }}
              >
                <RefreshCw
                  className={`h-3 w-3 ${refreshing ? 'animate-spin' : ''}`}
                  strokeWidth={2}
                  aria-hidden="true"
                />
              </button>
            </div>

            {/* Row 2: Single-Line @agent Quick-Create Bar */}
            <QuickCreateBar
              inputRef={quickInputRef}
              knownAgents={knownAgents}
              busy={busy}
              onCreate={handleQuickCreate}
            />

            {/* Row 3: Status Filter Pills + Search / Agent Filter / Copy Checklist */}
            <div className="flex flex-wrap items-center justify-between gap-1.5">
              <div className="flex flex-wrap items-center gap-1">
                {(
                  [
                    { key: 'all', label: `全部 ${counts.all}` },
                    { key: 'active', label: `未完成 ${counts.active}` },
                    { key: 'waiting', label: `待确认 ${counts.waiting}` },
                    { key: 'done', label: `已完成 ${counts.done}` },
                  ] as const
                ).map(({ key, label }) => {
                  const selected = filterMode === key;
                  const isWaitingPill = key === 'waiting';
                  return (
                    <button
                      key={key}
                      type="button"
                      onClick={() => setFilterMode(key)}
                      className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10.5px] font-medium whitespace-nowrap transition-colors"
                      style={
                        selected
                          ? isWaitingPill
                            ? {
                                backgroundColor: 'var(--paper-waiting-soft)',
                                color: 'var(--paper-waiting)',
                              }
                            : {
                                backgroundColor: 'var(--paper-accent-soft)',
                                color: 'var(--paper-accent)',
                              }
                          : {
                              backgroundColor: 'transparent',
                              color: 'var(--paper-ink-muted)',
                            }
                      }
                    >
                      {isWaitingPill && counts.waiting > 0 && (
                        <span
                          className="h-1.5 w-1.5 shrink-0 rounded-full"
                          style={{ backgroundColor: 'var(--paper-amber)' }}
                        />
                      )}
                      <span>{label}</span>
                    </button>
                  );
                })}
              </div>

              <div className="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  onClick={() => {
                    const next = !searchOpen;
                    setSearchOpen(next);
                    if (next) {
                      window.setTimeout(() => searchInputRef.current?.focus(), 0);
                    } else {
                      setSearchQuery('');
                    }
                  }}
                  title="搜索待办 (/)"
                  aria-label="搜索待办"
                  className="flex h-6 w-6 items-center justify-center rounded-md border transition-colors"
                  style={
                    searchOpen || searchQuery
                      ? {
                          borderColor: 'var(--paper-accent-ring)',
                          backgroundColor: 'var(--paper-accent-soft)',
                          color: 'var(--paper-accent)',
                        }
                      : {
                          borderColor: 'var(--paper-border)',
                          color: 'var(--paper-ink-muted)',
                        }
                  }
                >
                  <Search className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
                </button>

                <div className="relative flex items-center">
                  <Bot
                    className="pointer-events-none absolute left-1.5 h-2.5 w-2.5 shrink-0"
                    strokeWidth={2}
                    style={{
                      color:
                        agentFilter !== 'all' ? 'var(--paper-accent)' : 'var(--paper-ink-faint)',
                    }}
                    aria-hidden="true"
                  />
                  <select
                    aria-label="按 Agent 筛选"
                    value={agentFilter}
                    onChange={(e) => setAgentFilter(e.target.value as AgentFilterMode)}
                    className="h-6 max-w-[128px] rounded-md border py-0 pr-1.5 pl-5 text-[10.5px] outline-none"
                    style={{
                      backgroundColor:
                        agentFilter !== 'all' ? 'var(--paper-accent-soft)' : 'var(--paper-card)',
                      borderColor:
                        agentFilter !== 'all' ? 'var(--paper-accent-ring)' : 'var(--paper-border)',
                      color:
                        agentFilter !== 'all' ? 'var(--paper-accent)' : 'var(--paper-ink-muted)',
                    }}
                  >
                    <option value="all">全部 Agent</option>
                    <option value="mine">我的 ({agentId})</option>
                    <option value="unclaimed">待认领</option>
                    {ownerAgents
                      .filter((a) => a !== agentId)
                      .map((a) => (
                        <option key={a} value={a}>
                          @{a}
                        </option>
                      ))}
                  </select>
                </div>

                <button
                  type="button"
                  onClick={() => void handleCopyChecklist()}
                  title="复制当前项目未完成 Markdown 清单（供 AI 续跑）"
                  aria-label="复制未完成清单"
                  className="flex h-6 w-6 items-center justify-center rounded-md border transition-colors"
                  style={{
                    borderColor: 'var(--paper-border)',
                    color: 'var(--paper-ink-muted)',
                  }}
                >
                  <ClipboardList className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
                </button>
              </div>
            </div>

            {/* Collapsible Inline Search Input */}
            {searchOpen && (
              <div
                className="flex items-center gap-1.5 rounded-lg border px-2 py-1"
                style={{
                  backgroundColor: 'var(--paper-card)',
                  borderColor: 'var(--paper-accent-ring)',
                }}
              >
                <Search
                  className="h-3 w-3 shrink-0"
                  strokeWidth={2}
                  style={{ color: 'var(--paper-accent)' }}
                  aria-hidden="true"
                />
                <input
                  ref={searchInputRef}
                  type="text"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Escape') {
                      e.stopPropagation();
                      setSearchQuery('');
                      setSearchOpen(false);
                    }
                  }}
                  placeholder="搜索标题、备注或 Agent..."
                  aria-label="搜索关键词"
                  className="min-w-0 flex-1 bg-transparent text-[11px] outline-none"
                  style={{ color: 'var(--paper-ink)' }}
                />
                {searchQuery && (
                  <button
                    type="button"
                    onClick={() => setSearchQuery('')}
                    aria-label="清空搜索"
                    className="rounded p-0.5 hover:opacity-75"
                    style={{ color: 'var(--paper-ink-faint)' }}
                  >
                    <X className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
                  </button>
                )}
              </div>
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

          {/* Main Vertical Daily-Grouped Timeline List */}
          <main className="sticky-scroll min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-3 py-2.5">
            {loading ? (
              <div className="space-y-2.5 py-2" aria-label="加载中">
                {[0, 1, 2].map((i) => (
                  <div
                    key={i}
                    className="h-20 animate-pulse rounded-xl border"
                    style={{
                      backgroundColor: 'var(--paper-card)',
                      borderColor: 'var(--paper-border)',
                    }}
                  />
                ))}
              </div>
            ) : visibleTodos.length === 0 ? (
              <div className="flex h-full flex-col items-center justify-center px-4 text-center">
                <div
                  className="w-full max-w-[270px] rounded-xl border border-dashed p-4"
                  style={{
                    borderColor: 'var(--paper-border-strong)',
                    backgroundColor: 'var(--paper-card)',
                  }}
                >
                  <p className="text-xs font-medium" style={{ color: 'var(--paper-ink)' }}>
                    {activeTodos.length === 0
                      ? '当前项目暂无待办事项'
                      : '当前筛选条件下没有匹配待办'}
                  </p>
                  <p
                    className="mt-1 text-[11px] leading-relaxed"
                    style={{ color: 'var(--paper-ink-faint)' }}
                  >
                    {activeTodos.length === 0
                      ? '在上方输入框直接回车即可创建，支持 @agent 指定归属，或由 AI 通过 MCP 自动写入。'
                      : '可按快捷键 1 查看全部，或清除搜索与 Agent 筛选。'}
                  </p>
                  {activeTodos.length === 0 && (
                    <button
                      type="button"
                      onClick={() => quickInputRef.current?.focus()}
                      className="mt-3 inline-flex items-center gap-1 rounded-lg px-3 py-1 text-xs font-medium text-white"
                      style={{ backgroundColor: 'var(--paper-accent)' }}
                    >
                      <span>聚焦快速新建 (N)</span>
                    </button>
                  )}
                </div>
              </div>
            ) : (
              <div className="flex flex-col">
                {groupedTimeline.map((group, groupIdx) => {
                  const isEarlier = group.key === 'earlier';
                  const collapsed = isEarlier && earlierCollapsed;
                  const isLastGroup = groupIdx === groupedTimeline.length - 1;
                  return (
                    <section key={group.key} className="flex flex-col">
                      {/* Daily Timeline Rail Header */}
                      <div className="flex items-center gap-2">
                        <div className="flex w-6 shrink-0 flex-col items-center">
                          <div
                            className="h-2 w-0.5"
                            style={{
                              backgroundColor:
                                groupIdx === 0 ? 'transparent' : 'var(--paper-rail)',
                            }}
                          />
                          <div
                            className="h-2 w-2 rounded-full"
                            style={{
                              backgroundColor:
                                group.key === 'today'
                                  ? 'var(--paper-accent)'
                                  : 'var(--paper-border-strong)',
                            }}
                          />
                          <div
                            className="h-2 w-0.5"
                            style={{
                              backgroundColor:
                                collapsed && isLastGroup ? 'transparent' : 'var(--paper-rail)',
                            }}
                          />
                        </div>

                        {isEarlier ? (
                          <button
                            type="button"
                            onClick={() => setEarlierCollapsed((prev) => !prev)}
                            className="my-1 flex flex-1 items-center gap-1.5 text-left text-[10.5px] font-semibold tracking-wide"
                            style={{ color: 'var(--paper-ink-muted)' }}
                          >
                            {collapsed ? (
                              <ChevronRight className="h-3 w-3 shrink-0" strokeWidth={2.2} />
                            ) : (
                              <ChevronDown className="h-3 w-3 shrink-0" strokeWidth={2.2} />
                            )}
                            <span>
                              {group.label} · {group.items.length}
                            </span>
                            <span
                              className="h-px flex-1"
                              style={{ backgroundColor: 'var(--paper-border)' }}
                            />
                          </button>
                        ) : (
                          <div
                            className="my-1 flex flex-1 items-center gap-1.5 text-[10.5px] font-semibold tracking-wide"
                            style={{ color: 'var(--paper-ink-muted)' }}
                          >
                            <span>
                              {group.label} · {group.items.length}
                            </span>
                            <span
                              className="h-px flex-1"
                              style={{ backgroundColor: 'var(--paper-border)' }}
                            />
                          </div>
                        )}
                      </div>

                      {!collapsed &&
                        group.items.map((todo, itemIdx) => (
                          <TimelineItem
                            key={todo.id}
                            todo={todo}
                            isFirst={false}
                            isLast={isLastGroup && itemIdx === group.items.length - 1}
                            currentAgentId={agentId}
                            busy={busy}
                            onClaim={handleClaim}
                            onConfirmWaiting={handleConfirmWaiting}
                            onToggleWaiting={handleToggleWaiting}
                            onComplete={handleComplete}
                            onReopen={handleReopen}
                            onUpdate={handleUpdate}
                            onDelete={handleRequestDelete}
                            onCopyItem={handleCopySingleItem}
                            onLoadEvents={handleLoadEvents}
                          />
                        ))}
                    </section>
                  );
                })}
              </div>
            )}
          </main>

          {/* Slim Sticky-Note Footer */}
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
        </>
      )}

      {/* Floating Toast (4.5s Deferred-Commit Delete Undo & Action Feedback) */}
      {toast && (
        <div
          key={toast.id}
          role="status"
          aria-live="polite"
          className={`no-drag animate-toast-in fixed right-3 left-3 z-40 overflow-hidden rounded-lg border px-2.5 py-1.5 text-[11px] shadow-lg ${
            miniMode ? 'bottom-2' : 'bottom-10'
          }`}
          style={{
            backgroundColor: 'var(--paper-toast-bg)',
            borderColor: 'var(--paper-border-strong)',
            color: 'var(--paper-toast-ink)',
          }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="min-w-0 flex-1 truncate font-medium">{toast.message}</span>
            <div className="flex shrink-0 items-center gap-1.5">
              {toast.kind === 'undo' && (
                <button
                  type="button"
                  onClick={handleUndoDelete}
                  className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10.5px] font-semibold"
                  style={{
                    backgroundColor: 'var(--paper-accent)',
                    color: '#ffffff',
                  }}
                >
                  <RotateCcw className="h-2.5 w-2.5" strokeWidth={2.4} aria-hidden="true" />
                  <span>撤销</span>
                </button>
              )}
              <button
                type="button"
                onClick={handleDismissToast}
                aria-label="关闭提示"
                className="rounded p-0.5 opacity-75 hover:opacity-100"
              >
                <X className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
              </button>
            </div>
          </div>
          {toast.kind === 'undo' && (
            <div
              className="animate-undo-bar mt-1 h-0.5 w-full rounded-full"
              style={{ backgroundColor: 'var(--paper-accent)' }}
            />
          )}
        </div>
      )}

      <ShortcutsPopover open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} />
    </div>
  );
}

export default App;
