import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowUpCircle,
  Bot,
  Check,
  ChevronDown,
  ChevronRight,
  CircleDashed,
  ClipboardList,
  Droplet,
  ExternalLink,
  FolderGit2,
  FolderPlus,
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
  User,
  Users,
  X,
} from 'lucide-react';
import { AgentIdentityPopover } from './components/AgentIdentityPopover';
import { CustomSelect, type CustomSelectOption } from './components/CustomSelect';
import { MiniStickyView } from './components/MiniStickyView';
import { QuickCreateBar } from './components/QuickCreateBar';
import { ShortcutsPopover } from './components/ShortcutsPopover';
import { TimelineItem } from './components/TimelineItem';
import { UpdatePopover } from './components/UpdatePopover';
import {
  STATUS_LABELS,
  formatAgentLabel,
  formatCount,
  formatError,
  formatIncompleteChecklistMarkdown,
  formatShortAgentId,
  formatTodoChecklistItem,
  getDayGroupKey,
} from './lib/format';
import { desktopAPI } from './lib/wails';
import type {
  AgentFilterMode,
  AgentProfile,
  DayGroupKey,
  DesktopPrefs,
  FilterMode,
  ProjectSummary,
  ThemeMode,
  Todo,
  TodoEvent,
  TodoStatus,
  UpdateInfo,
} from './types/todo';

const THEME_STORAGE_KEY = 'agent_todo_theme';
const AGENT_STORAGE_KEY = 'agent_todo_agent_id';
const OPACITY_STEPS = [1.0, 0.9, 0.78] as const;
const UNDO_DELAY_MS = 4500;

interface PendingDeleteEntry {
  todo: Todo;
  force: boolean;
  timerId: number;
  startedAt: number;
  remainingMs: number;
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
  const [agents, setAgents] = useState<AgentProfile[]>([]);
  const [agentPopoverOpen, setAgentPopoverOpen] = useState(false);
  const [focusRemarkAgentId, setFocusRemarkAgentId] = useState<string | null>(null);
  const [filterMode, setFilterMode] = useState<FilterMode>('all');
  const [agentFilter, setAgentFilter] = useState<AgentFilterMode>('all');
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [earlierCollapsed, setEarlierCollapsed] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);

  const [agentId, setAgentId] = useState('desktop:user');
  const [appVersion, setAppVersion] = useState('0.1.9');
  const [addProjectInputOpen, setAddProjectInputOpen] = useState(false);
  const [addProjectPathDraft, setAddProjectPathDraft] = useState('');
  const [addingProject, setAddingProject] = useState(false);
  const [issuesUrl, setIssuesUrl] = useState('');
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [updateOpen, setUpdateOpen] = useState(false);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [applyingUpdate, setApplyingUpdate] = useState(false);
  const [updateError, setUpdateError] = useState<string | null>(null);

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
    const [nextProjects, nextTodos, nextAgents] = await Promise.all([
      desktopAPI.listProjects(),
      desktopAPI.listTodos(targetProject, true, ''),
      desktopAPI.listAgents(targetProject).catch(() => [] as AgentProfile[]),
    ]);
    setProjects(nextProjects ?? []);
    setTodos(nextTodos ?? []);
    setAgents(nextAgents ?? []);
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
        setAgents(init.agents ?? []);
        setAgentId(resolvedAgent);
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

    const unsubscribePrefs = desktopAPI.onPrefsUpdated((nextPrefs) => {
      prefsRef.current = nextPrefs;
      setPinned(Boolean(nextPrefs.pinned));
      setMiniMode(Boolean(nextPrefs.miniMode));
      if (nextPrefs.miniMode) {
        setShortcutsOpen(false);
      }
    });

    const unsubscribeUpdate = desktopAPI.onCheckUpdateRequested(() => {
      setMiniMode(false);
      setUpdateOpen(true);
      void desktopAPI.checkForUpdates().then(
        (info) => {
          setUpdateInfo(info);
          setUpdateError(null);
        },
        (err) => {
          setUpdateError(formatError(err));
        },
      );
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
      unsubscribePrefs();
      unsubscribeUpdate();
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

  const handlePickProjectDirectory = async (closeMenu: () => void) => {
    if (addingProject) return;
    setAddingProject(true);
    setErrorMsg(null);
    try {
      const added = await desktopAPI.pickProjectDirectory();
      if (!added || !added.project_key) {
        return;
      }
      closeMenu();
      setAddProjectInputOpen(false);
      setAddProjectPathDraft('');
      setSelectedProjectKey(added.project_key);
      if (prefsRef.current) {
        const curSaved = prefsRef.current.savedProjects ?? [];
        const nextSaved = curSaved.includes(added.project_key)
          ? curSaved
          : [...curSaved, added.project_key];
        prefsRef.current = {
          ...prefsRef.current,
          lastProjectKey: added.project_key,
          savedProjects: nextSaved,
        };
      }
      await refreshData(added.project_key);
      showInfoToast(`已添加并切换到项目：${added.project_name}`, 2000);
    } catch (err) {
      setErrorMsg(formatError(err));
    } finally {
      setAddingProject(false);
    }
  };

  const handleSubmitProjectPath = async (e: React.FormEvent, closeMenu: () => void) => {
    e.preventDefault();
    const cleaned = addProjectPathDraft.trim();
    if (!cleaned || addingProject) return;
    setAddingProject(true);
    setErrorMsg(null);
    try {
      const added = await desktopAPI.addProjectPath(cleaned);
      closeMenu();
      setAddProjectInputOpen(false);
      setAddProjectPathDraft('');
      setSelectedProjectKey(added.project_key);
      if (prefsRef.current) {
        const curSaved = prefsRef.current.savedProjects ?? [];
        const nextSaved = curSaved.includes(added.project_key)
          ? curSaved
          : [...curSaved, added.project_key];
        prefsRef.current = {
          ...prefsRef.current,
          lastProjectKey: added.project_key,
          savedProjects: nextSaved,
        };
      }
      await refreshData(added.project_key);
      showInfoToast(`已添加并切换到项目：${added.project_name}`, 2000);
    } catch (err) {
      setErrorMsg(formatError(err));
    } finally {
      setAddingProject(false);
    }
  };

  const handleMoveTodoProject = async (todo: Todo, targetProjectKey: string) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      const moved = await desktopAPI.moveTodoProject(
        todo.id,
        targetProjectKey,
        agentId,
        todo.version,
        true,
      );
      await refreshData();
      showInfoToast(`已移至项目：${moved.project_name}`, 2000);
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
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

  const handleCheckUpdates = useCallback(
    async (silent = false) => {
      if (!silent) {
        setCheckingUpdate(true);
        setUpdateError(null);
      }
      try {
        const info = await desktopAPI.checkForUpdates();
        setUpdateInfo(info);
        if (!silent && !info.hasUpdate) {
          showInfoToast(`当前已是最新版本 v${info.currentVersion}`, 1800);
        }
      } catch (err) {
        if (!silent) {
          setUpdateError(formatError(err));
        }
      } finally {
        if (!silent) {
          setCheckingUpdate(false);
        }
      }
    },
    [showInfoToast],
  );

  const handleApplyUpdate = async () => {
    setApplyingUpdate(true);
    setUpdateError(null);
    try {
      const res = await desktopAPI.applyUpdate();
      showInfoToast(res.message || `已更新至 v${res.latestVersion}`, 4000);
      if (!res.restarting) {
        setApplyingUpdate(false);
      }
    } catch (err) {
      setUpdateError(formatError(err));
      setApplyingUpdate(false);
    }
  };

  const handleOpenRelease = async (rawURL: string) => {
    try {
      await desktopAPI.openReleaseURL(rawURL);
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  };

  const handleRestartApp = async () => {
    setUpdateOpen(false);
    setErrorMsg(null);
    showInfoToast('正在重新启动 Agent Todo...', 3000);
    try {
      await flushPendingDelete(true);
      await desktopAPI.restartApp();
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  };

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void handleCheckUpdates(true);
    }, 2400);
    return () => window.clearTimeout(timer);
  }, [handleCheckUpdates]);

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

  const handleSaveAgent = (nextAgent: string) => {
    const cleaned = nextAgent.trim() || 'desktop:user';
    setAgentId(cleaned);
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

  const handleSaveAgentRemark = async (targetAgentId: string, remark: string) => {
    setErrorMsg(null);
    try {
      await desktopAPI.setAgentRemark(targetAgentId, remark);
      await refreshData();
      showInfoToast(
        remark
          ? `已设置备注：${remark} (${formatShortAgentId(targetAgentId)})`
          : `已清除 ${formatShortAgentId(targetAgentId)} 的备注`,
        2000,
      );
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  };

  const handleEditAgentRemark = (targetAgentId: string) => {
    if (!targetAgentId) return;
    setFocusRemarkAgentId(targetAgentId);
    setAgentPopoverOpen(true);
  };

  const handleDeleteAgent = async (targetAgentId: string) => {
    setErrorMsg(null);
    try {
      await desktopAPI.deleteAgent(targetAgentId);
      await refreshData();
      showInfoToast(`已移除 Agent 记录：${formatShortAgentId(targetAgentId)}`, 1800);
    } catch (err) {
      setErrorMsg(formatError(err));
    }
  };

  const handleSetStatus = async (todo: Todo, nextStatus: TodoStatus) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.updateTodo({
        id: todo.id,
        agent_id: agentId,
        status: nextStatus,
        expected_version: todo.version,
        force: true,
      });
      await refreshData();
      showInfoToast(`状态已切换为「${STATUS_LABELS[nextStatus] || nextStatus}」`, 1600);
    } catch (err) {
      setErrorMsg(formatError(err));
      await refreshData().catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const handleReleaseOwner = async (todo: Todo) => {
    setBusy(true);
    setErrorMsg(null);
    try {
      await desktopAPI.updateTodo({
        id: todo.id,
        agent_id: agentId,
        owner_agent: '',
        status: todo.status === 'in_progress' ? 'open' : todo.status,
        expected_version: todo.version,
        force: true,
      });
      await refreshData();
      showInfoToast('已释放为待认领', 1600);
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
      startedAt: Date.now(),
      remainingMs: UNDO_DELAY_MS,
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

  const handlePauseUndoTimer = () => {
    const entry = pendingDeleteRef.current;
    if (!entry || entry.timerId === 0) return;
    window.clearTimeout(entry.timerId);
    entry.timerId = 0;
    const elapsed = Date.now() - entry.startedAt;
    entry.remainingMs = Math.max(400, entry.remainingMs - elapsed);
  };

  const handleResumeUndoTimer = () => {
    const entry = pendingDeleteRef.current;
    if (!entry || entry.timerId !== 0) return;
    entry.startedAt = Date.now();
    entry.timerId = window.setTimeout(() => {
      void commitPendingDelete(entry);
    }, entry.remainingMs);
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

  const handleCopyTodoId = async (todo: Todo) => {
    try {
      await navigator.clipboard.writeText(todo.id);
      showInfoToast(`已复制 ID：${todo.id}（可直接发给 Agent 接手）`, 2200);
    } catch {
      setErrorMsg('无法访问系统剪贴板');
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

  const agentRemarks = useMemo(() => {
    const map: Record<string, string> = {};
    for (const a of agents) {
      if (a.agent_id && a.remark && a.remark.trim()) {
        map[a.agent_id] = a.remark.trim();
      }
    }
    return map;
  }, [agents]);

  const knownAgents = useMemo(() => {
    const set = new Set<string>();
    if (agentId) set.add(agentId);
    for (const a of agents) {
      if (a.agent_id) set.add(a.agent_id);
    }
    for (const t of activeTodos) {
      if (t.owner_agent) set.add(t.owner_agent);
      if (t.created_by) set.add(t.created_by);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [activeTodos, agents, agentId]);

  const ownerAgents = useMemo(() => {
    const set = new Set<string>();
    for (const t of activeTodos) {
      if (t.owner_agent) set.add(t.owner_agent);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [activeTodos]);

  const projectSelectOptions = useMemo<CustomSelectOption[]>(() => {
    return projectOptions.map((p) => {
      const pending = p.open_count + (p.waiting_count ?? 0) + p.in_progress_count;
      return {
        value: p.project_key,
        label: p.project_name || p.project_key,
        subtitle: p.project_key !== p.project_name ? p.project_key : undefined,
        badge: `${formatCount(pending)}/${formatCount(p.total_count)}`,
        dotColor: pending > 0 ? 'var(--paper-accent)' : 'var(--paper-done)',
      };
    });
  }, [projectOptions]);

  const agentSelectOptions = useMemo<CustomSelectOption[]>(() => {
    const myLabel = formatAgentLabel(agentId, agentRemarks);
    const base: CustomSelectOption[] = [
      {
        value: 'all',
        label: '全部 Agent',
        icon: <Users className="h-3 w-3" strokeWidth={2} aria-hidden="true" />,
      },
      {
        value: 'mine',
        label: `我的 (${myLabel})`,
        icon: <User className="h-3 w-3" strokeWidth={2} aria-hidden="true" />,
      },
      {
        value: 'unclaimed',
        label: '待认领',
        icon: <CircleDashed className="h-3 w-3" strokeWidth={2} aria-hidden="true" />,
      },
    ];
    for (const a of ownerAgents) {
      if (a === agentId) continue;
      const remark = agentRemarks[a]?.trim();
      base.push({
        value: a,
        label: remark || `@${formatShortAgentId(a)}`,
        subtitle: remark ? a : undefined,
        icon: <Bot className="h-3 w-3" strokeWidth={2} aria-hidden="true" />,
      });
    }
    return base;
  }, [agentId, agentRemarks, ownerAgents]);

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
        const ownerRemark = agentRemarks[t.owner_agent] ?? '';
        const creatorRemark = agentRemarks[t.created_by] ?? '';
        const hay =
          `${t.id}\n${t.title}\n${t.notes}\n${t.owner_agent}\n${t.created_by}\n${ownerRemark}\n${creatorRemark}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [activeTodos, filterMode, agentFilter, agentId, agentRemarks, searchQuery]);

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
      if ((e.ctrlKey || e.metaKey) && !e.altKey && (e.key === 'q' || e.key === 'Q')) {
        e.preventDefault();
        void flushPendingDelete(true).finally(() => desktopAPI.quitApp());
        return;
      }
      if (e.ctrlKey || e.metaKey || e.altKey) return;

      if (e.key === 'Escape') {
        if (shortcutsOpen) {
          setShortcutsOpen(false);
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

      {/* Single Slim Translucent Frameless Draggable Header */}
      <header
        className="chrome-surface drag-region relative z-20 flex shrink-0 items-center justify-between gap-1.5 border-b px-2.5 py-1.5"
        style={{ borderColor: 'var(--paper-border)' }}
      >
        <div className="flex min-w-0 items-center gap-1.5">
          <span
            className="flex h-5 w-5 shrink-0 items-center justify-center rounded-md text-white shadow-xs"
            style={{ backgroundColor: 'var(--paper-accent)' }}
            aria-hidden="true"
          >
            <StickyNote className="h-3.5 w-3.5" strokeWidth={2.1} />
          </span>
          <span className="type-title truncate text-[12px] font-semibold">Agent Todo</span>
          <span
            className={`h-2 w-2 shrink-0 rounded-full transition-transform duration-150 ${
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
              {formatCount(counts.active)}
            </span>
          )}
        </div>

        <div className="no-drag flex shrink-0 items-center gap-0.5">
          <button
            type="button"
            onClick={() => void handleTogglePin()}
            title={pinned ? '取消桌面置顶 (P)' : '固定到桌面最前 (P)'}
            aria-label={pinned ? '取消桌面置顶' : '固定到桌面最前'}
            className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md border"
            style={
              pinned
                ? {
                    backgroundColor: 'var(--paper-accent-soft)',
                    borderColor: 'var(--paper-accent-ring)',
                    color: 'var(--paper-accent)',
                  }
                : {
                    backgroundColor: 'transparent',
                    borderColor: 'transparent',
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
            className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md border"
            style={
              miniMode
                ? {
                    backgroundColor: 'var(--paper-accent-soft)',
                    borderColor: 'var(--paper-accent-ring)',
                    color: 'var(--paper-accent)',
                  }
                : {
                    backgroundColor: 'transparent',
                    borderColor: 'transparent',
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
            className="hover-surface pressable font-mono-tabular flex h-6 items-center gap-0.5 rounded-md border px-1.5 text-[10px] font-medium"
            style={{
              borderColor: opacity < 0.99 ? 'var(--paper-accent-ring)' : 'transparent',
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
            className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            {theme === 'paper' ? (
              <Moon className="h-3.5 w-3.5" strokeWidth={1.9} aria-hidden="true" />
            ) : (
              <Sun className="h-3.5 w-3.5" strokeWidth={1.9} aria-hidden="true" />
            )}
          </button>

          {!miniMode && (
            <button
              type="button"
              onClick={() => setShortcutsOpen((prev) => !prev)}
              title="快捷键说明 (?)"
              aria-label="快捷键说明"
              className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md border"
              style={{
                borderColor: shortcutsOpen ? 'var(--paper-accent-ring)' : 'transparent',
                backgroundColor: shortcutsOpen ? 'var(--paper-accent-soft)' : 'transparent',
                color: shortcutsOpen ? 'var(--paper-accent)' : 'var(--paper-ink-muted)',
              }}
            >
              <Keyboard className="h-3.5 w-3.5" strokeWidth={1.9} aria-hidden="true" />
            </button>
          )}

          <button
            type="button"
            onClick={() => void handleOpenIssues()}
            title={issuesUrl ? `反馈建议 / Issues (${issuesUrl})` : '反馈建议 / GitHub Issues'}
            aria-label="打开反馈 Issues 页面"
            className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <MessageSquarePlus className="h-3.5 w-3.5" strokeWidth={1.9} aria-hidden="true" />
          </button>

          <span
            className="mx-0.5 h-3.5 w-px shrink-0"
            style={{ backgroundColor: 'var(--paper-border-strong)' }}
            aria-hidden="true"
          />

          <button
            type="button"
            onClick={() => void desktopAPI.hideToTray()}
            title="缩小到右下角托盘"
            aria-label="缩小到右下角托盘"
            className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <Minus className="h-3.5 w-3.5" strokeWidth={2.1} aria-hidden="true" />
          </button>

          <button
            type="button"
            onClick={() => void handleCloseWindow()}
            title="收起到右下角托盘（右键托盘或 Ctrl+Q 彻底退出）"
            aria-label="收起到右下角托盘"
            className="hover-danger pressable-icon flex h-6 w-6 items-center justify-center rounded-md"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <X className="h-3.5 w-3.5" strokeWidth={2.1} aria-hidden="true" />
          </button>
        </div>
      </header>

      {miniMode ? (
        <MiniStickyView
          todos={activeTodos}
          knownAgents={knownAgents}
          agentRemarks={agentRemarks}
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
            className="chrome-surface relative z-30 shrink-0 space-y-1.5 border-b px-3 py-2"
            style={{ borderColor: 'var(--paper-border)' }}
          >
            {/* Row 1: Custom Project Selector + Agent Identity Popover + Refresh */}
            <div className="flex items-center gap-1.5">
              <CustomSelect
                ariaLabel="选择项目"
                title={selectedProjectKey}
                value={selectedProjectKey}
                options={projectSelectOptions}
                onChange={(val) => void handleSelectProject(val)}
                icon={
                  <FolderGit2
                    className="h-3.5 w-3.5 shrink-0"
                    strokeWidth={1.9}
                    style={{ color: 'var(--paper-accent)' }}
                    aria-hidden="true"
                  />
                }
                size="sm"
                align="left"
                menuMinWidth={268}
                className="min-w-0 flex-1"
                renderFooter={(closeMenu) =>
                  addProjectInputOpen ? (
                    <form
                      onSubmit={(e) => void handleSubmitProjectPath(e, closeMenu)}
                      className="space-y-1.5 px-1 py-0.5"
                    >
                      <div
                        className="input-shell flex items-center rounded-md border px-2 py-1"
                        style={{
                          backgroundColor: 'var(--paper-bg)',
                          borderColor: 'var(--paper-border-strong)',
                        }}
                      >
                        <input
                          type="text"
                          value={addProjectPathDraft}
                          onChange={(e) => setAddProjectPathDraft(e.target.value)}
                          placeholder="输入项目路径，如 F:\GO\my-repo"
                          aria-label="项目目录路径"
                          autoFocus
                          className="bare-input font-mono-tabular w-full bg-transparent text-[10.5px] outline-none"
                          style={{ color: 'var(--paper-ink)' }}
                        />
                      </div>
                      <div className="flex items-center justify-end gap-1">
                        <button
                          type="button"
                          onClick={() => {
                            setAddProjectInputOpen(false);
                            setAddProjectPathDraft('');
                          }}
                          className="hover-surface pressable rounded-md border px-2 py-0.5 text-[10px]"
                          style={{
                            borderColor: 'var(--paper-border-strong)',
                            color: 'var(--paper-ink-muted)',
                          }}
                        >
                          取消
                        </button>
                        <button
                          type="submit"
                          disabled={addingProject || !addProjectPathDraft.trim()}
                          className="pressable inline-flex items-center gap-0.5 rounded-md px-2 py-0.5 text-[10px] font-medium text-white disabled:opacity-50"
                          style={{ backgroundColor: 'var(--paper-accent)' }}
                        >
                          <Check className="h-2.5 w-2.5" strokeWidth={2.4} aria-hidden="true" />
                          <span>添加</span>
                        </button>
                      </div>
                    </form>
                  ) : (
                    <div className="flex items-center gap-1">
                      <button
                        type="button"
                        disabled={addingProject}
                        onClick={() => void handlePickProjectDirectory(closeMenu)}
                        className="hover-surface pressable flex flex-1 items-center gap-1.5 rounded-lg px-2 py-1.5 text-left text-[11px] font-medium disabled:opacity-50"
                        style={{ color: 'var(--paper-accent)' }}
                      >
                        <FolderPlus className="h-3.5 w-3.5 shrink-0" strokeWidth={2} aria-hidden="true" />
                        <span>选择项目文件夹...</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => setAddProjectInputOpen(true)}
                        title="手动粘贴或输入项目目录路径"
                        className="hover-surface pressable shrink-0 rounded-lg border px-2 py-1 text-[10px] font-medium"
                        style={{
                          borderColor: 'var(--paper-border-strong)',
                          color: 'var(--paper-ink-muted)',
                        }}
                      >
                        输入路径
                      </button>
                    </div>
                  )
                }
              />

              <AgentIdentityPopover
                agentId={agentId}
                knownAgents={knownAgents}
                agents={agents}
                agentRemarks={agentRemarks}
                open={agentPopoverOpen}
                focusAgentId={focusRemarkAgentId}
                onOpenChange={(next) => {
                  setAgentPopoverOpen(next);
                  if (!next) setFocusRemarkAgentId(null);
                }}
                onSaveIdentity={handleSaveAgent}
                onSaveRemark={handleSaveAgentRemark}
                onDeleteAgent={handleDeleteAgent}
              />

              <button
                type="button"
                onClick={() => void handleManualRefresh()}
                title="刷新时间轴"
                aria-label="刷新时间轴"
                className="hover-surface pressable-icon flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border"
                style={{
                  borderColor: 'var(--paper-border-strong)',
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
              agentRemarks={agentRemarks}
              busy={busy}
              onCreate={handleQuickCreate}
            />

            {/* Row 3: Recessed Segmented Status Track + Search / Agent Filter / Copy Checklist */}
            <div className="flex flex-wrap items-center justify-between gap-1.5">
              <div
                className="flex flex-wrap items-center gap-0.5 rounded-lg p-0.5"
                style={{ backgroundColor: 'var(--paper-elevated)' }}
                role="tablist"
                aria-label="状态筛选"
              >
                {(
                  [
                    { key: 'all', name: '全部', count: counts.all },
                    { key: 'active', name: '未完成', count: counts.active },
                    { key: 'waiting', name: '待确认', count: counts.waiting },
                    { key: 'done', name: '已完成', count: counts.done },
                  ] as const
                ).map(({ key, name, count }) => {
                  const selected = filterMode === key;
                  const isWaitingPill = key === 'waiting';
                  return (
                    <button
                      key={key}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() => setFilterMode(key)}
                      className="pressable inline-flex items-center gap-1 rounded-[6px] px-1.5 py-0.5 text-[10.5px] font-medium whitespace-nowrap"
                      style={
                        selected
                          ? {
                              backgroundColor: 'var(--paper-card)',
                              color: isWaitingPill ? 'var(--paper-waiting)' : 'var(--paper-accent)',
                              boxShadow: 'var(--paper-chip-shadow)',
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
                      <span>{name}</span>
                      <span className="font-mono-tabular text-[9.5px] opacity-80">
                        {formatCount(count)}
                      </span>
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
                  className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md border"
                  style={
                    searchOpen || searchQuery
                      ? {
                          borderColor: 'var(--paper-accent-ring)',
                          backgroundColor: 'var(--paper-accent-soft)',
                          color: 'var(--paper-accent)',
                        }
                      : {
                          borderColor: 'var(--paper-border-strong)',
                          backgroundColor: 'var(--paper-card)',
                          color: 'var(--paper-ink-muted)',
                        }
                  }
                >
                  <Search className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
                </button>

                <CustomSelect
                  ariaLabel="按 Agent 筛选"
                  value={agentFilter}
                  options={agentSelectOptions}
                  onChange={(val) => setAgentFilter(val as AgentFilterMode)}
                  icon={
                    <Bot
                      className="h-2.5 w-2.5 shrink-0"
                      strokeWidth={2}
                      style={{
                        color:
                          agentFilter !== 'all' ? 'var(--paper-accent)' : 'var(--paper-ink-faint)',
                      }}
                      aria-hidden="true"
                    />
                  }
                  size="xs"
                  align="right"
                  activeTint={agentFilter !== 'all'}
                  menuMinWidth={172}
                  className="max-w-[126px]"
                />

                <button
                  type="button"
                  onClick={() => void handleCopyChecklist()}
                  title="复制当前项目未完成 Markdown 清单（供 AI 续跑）"
                  aria-label="复制未完成清单"
                  className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md border"
                  style={{
                    borderColor: 'var(--paper-border-strong)',
                    backgroundColor: 'var(--paper-card)',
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
                className="input-shell flex items-center gap-1.5 rounded-lg border px-2 py-1"
                style={{
                  backgroundColor: 'var(--paper-card)',
                  borderColor: 'var(--paper-border-strong)',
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
                  className="bare-input min-w-0 flex-1 bg-transparent text-[11px] outline-none"
                  style={{ color: 'var(--paper-ink)' }}
                />
                {searchQuery && (
                  <button
                    type="button"
                    onClick={() => setSearchQuery('')}
                    aria-label="清空搜索"
                    className="pressable-icon rounded p-0.5 hover:opacity-75"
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
              <span className="wrap-anywhere min-w-0 flex-1">{errorMsg}</span>
              <button
                type="button"
                onClick={() => setErrorMsg(null)}
                className="pressable shrink-0 font-medium underline"
              >
                关闭
              </button>
            </div>
          )}

          {/* Main Vertical Daily-Grouped Timeline List with Soft Scroll-Edge Masks */}
          <div className="relative flex min-h-0 flex-1 flex-col">
            <div
              className="pointer-events-none absolute top-0 right-1.5 left-0 z-10 h-3"
              style={{ background: 'var(--paper-fade-top)' }}
              aria-hidden="true"
            />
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
                        className="pressable mt-3 inline-flex items-center gap-1 rounded-lg px-3 py-1 text-xs font-medium text-white"
                        style={{ backgroundColor: 'var(--paper-accent)' }}
                      >
                        <span>聚焦快速新建 (N)</span>
                      </button>
                    )}
                  </div>
                </div>
              ) : (
                <div className="flex flex-col pb-1">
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
                              <span className="font-mono-tabular">
                                {group.label} · {formatCount(group.items.length)}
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
                              <span className="font-mono-tabular">
                                {group.label} · {formatCount(group.items.length)}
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
                              agentRemarks={agentRemarks}
                              projects={projectOptions}
                              busy={busy}
                              onClaim={handleClaim}
                              onReleaseOwner={handleReleaseOwner}
                              onSetStatus={handleSetStatus}
                              onMoveProject={handleMoveTodoProject}
                              onComplete={handleComplete}
                              onReopen={handleReopen}
                              onUpdate={handleUpdate}
                              onDelete={handleRequestDelete}
                              onCopyId={(t) => void handleCopyTodoId(t)}
                              onCopyItem={handleCopySingleItem}
                              onEditAgentRemark={handleEditAgentRemark}
                              onLoadEvents={handleLoadEvents}
                            />
                          ))}
                      </section>
                    );
                  })}
                </div>
              )}
            </main>
            <div
              className="pointer-events-none absolute right-1.5 bottom-0 left-0 z-10 h-3"
              style={{ background: 'var(--paper-fade-bottom)' }}
              aria-hidden="true"
            />
          </div>

          {/* Slim Sticky-Note Footer with GitHub Update Detector & Feedback Entry */}
          <footer
            className={`chrome-surface relative flex shrink-0 items-center justify-between gap-2 border-t px-3 py-1.5 text-[10.5px] ${
              updateOpen ? 'z-50' : 'z-30'
            }`}
            style={{
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-faint)',
            }}
          >
            <div className="relative flex min-w-0 items-center gap-1.5">
              <button
                type="button"
                onClick={() => {
                  const next = !updateOpen;
                  setUpdateOpen(next);
                  if (next && !updateInfo && !checkingUpdate) {
                    void handleCheckUpdates(false);
                  }
                }}
                title={
                  updateInfo?.hasUpdate
                    ? `发现新版本 v${updateInfo.latestVersion}，点击从 GitHub 拉取更新`
                    : `当前版本 v${appVersion}，点击检测 GitHub 更新`
                }
                aria-label="检测 GitHub 更新"
                aria-expanded={updateOpen}
                className="hover-surface pressable no-drag font-mono-tabular inline-flex shrink-0 items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10px] font-medium"
                style={
                  updateInfo?.hasUpdate
                    ? {
                        borderColor: 'var(--paper-accent-ring)',
                        backgroundColor: 'var(--paper-accent-soft)',
                        color: 'var(--paper-accent)',
                      }
                    : {
                        borderColor: updateOpen ? 'var(--paper-border-strong)' : 'transparent',
                        backgroundColor: updateOpen ? 'var(--paper-hover)' : 'transparent',
                        color: 'var(--paper-ink-muted)',
                      }
                }
              >
                {updateInfo?.hasUpdate ? (
                  <>
                    <span
                      className="h-1.5 w-1.5 shrink-0 rounded-full"
                      style={{ backgroundColor: 'var(--paper-accent)' }}
                    />
                    <ArrowUpCircle className="h-3 w-3 shrink-0" strokeWidth={2.1} aria-hidden="true" />
                    <span>新版本 v{updateInfo.latestVersion}</span>
                  </>
                ) : (
                  <>
                    <ArrowUpCircle
                      className={`h-3 w-3 shrink-0 ${checkingUpdate ? 'animate-spin' : ''}`}
                      strokeWidth={1.9}
                      aria-hidden="true"
                    />
                    <span>v{appVersion}</span>
                  </>
                )}
              </button>

              {!updateInfo?.hasUpdate && (
                <span className="truncate text-[10px] opacity-80">本地 WAL 协同</span>
              )}

              <UpdatePopover
                open={updateOpen}
                appVersion={appVersion}
                updateInfo={updateInfo}
                checking={checkingUpdate}
                applying={applyingUpdate}
                updateError={updateError}
                onClose={() => setUpdateOpen(false)}
                onCheck={() => void handleCheckUpdates(false)}
                onApply={() => void handleApplyUpdate()}
                onRestart={() => void handleRestartApp()}
                onOpenRelease={(url) => void handleOpenRelease(url)}
              />
            </div>

            <button
              type="button"
              onClick={() => void handleOpenIssues()}
              title={issuesUrl ? `打开 GitHub Issues: ${issuesUrl}` : '反馈问题 / GitHub Issues'}
              className="hover-surface pressable no-drag inline-flex shrink-0 items-center gap-1 rounded-md border px-2 py-0.5 text-[10.5px] font-medium"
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

      {/* Interruptible Floating Toast (Sonner-style: pauses Undo countdown on hover) */}
      {toast && (
        <div
          key={toast.id}
          role="status"
          aria-live="polite"
          onMouseEnter={toast.kind === 'undo' ? handlePauseUndoTimer : undefined}
          onMouseLeave={toast.kind === 'undo' ? handleResumeUndoTimer : undefined}
          className={`toast-root toast-enter no-drag fixed right-3 left-3 z-40 overflow-hidden rounded-lg border px-2.5 py-1.5 text-[11px] shadow-lg ${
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
                  className="pressable inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10.5px] font-semibold"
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
                className="pressable-icon rounded p-0.5 opacity-75 hover:opacity-100"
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
