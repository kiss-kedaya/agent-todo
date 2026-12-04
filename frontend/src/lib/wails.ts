import type {
  AgentProfile,
  AppInfo,
  DesktopPrefs,
  InitialState,
  ProjectSummary,
  ThemeMode,
  Todo,
  TodoEvent,
  UpdateApplyResult,
  UpdateInfo,
  UpdateTodoRequest,
} from '../types/todo';

interface WailsAppBindings {
  GetInitialState(): Promise<InitialState>;
  GetAppInfo(): Promise<AppInfo>;
  OpenIssues(): Promise<string>;
  CheckForUpdates(): Promise<UpdateInfo>;
  ApplyUpdate(): Promise<UpdateApplyResult>;
  OpenReleaseURL(rawURL: string): Promise<void>;
  ListProjects(): Promise<ProjectSummary[]>;
  PickProjectDirectory?(): Promise<ProjectSummary>;
  AddProjectPath?(rawPath: string): Promise<ProjectSummary>;
  MoveTodoProject?(
    id: string,
    targetProjectPath: string,
    agentID: string,
    expectedVersion: number,
    force: boolean,
  ): Promise<Todo>;
  ListTodos(projectKey: string, includeDone: boolean, ownerFilter: string): Promise<Todo[]>;
  CreateTodo(
    projectKey: string,
    title: string,
    notes: string,
    ownerAgent: string,
    agentID: string,
  ): Promise<Todo>;
  CreateTodoWithStatus(
    project: string,
    title: string,
    notes: string,
    writerAgent: string,
    ownerAgent: string,
    status: string,
  ): Promise<Todo>;
  DeleteTodo(
    id: string,
    agentID: string,
    expectedVersion: number,
    force: boolean,
  ): Promise<void>;
  ClaimTodo(
    id: string,
    agentID: string,
    expectedVersion: number,
    force: boolean,
  ): Promise<Todo>;
  UpdateTodo(req: UpdateTodoRequest): Promise<Todo>;
  CompleteTodo(
    id: string,
    agentID: string,
    expectedVersion: number,
    force: boolean,
  ): Promise<Todo>;
  ReopenTodo(
    id: string,
    agentID: string,
    expectedVersion: number,
    force: boolean,
  ): Promise<Todo>;
  ListEvents(todoID: string): Promise<TodoEvent[]>;
  ListAgents?(projectKey: string): Promise<AgentProfile[]>;
  SetAgentRemark?(agentID: string, remark: string): Promise<AgentProfile>;
  DeleteAgent?(agentID: string): Promise<void>;
  PruneAgents?(): Promise<number>;
  GetPreferences(): Promise<DesktopPrefs>;
  SavePreferences(prefs: DesktopPrefs): Promise<DesktopPrefs>;
  SaveWindowBounds(): Promise<DesktopPrefs>;
  SetMiniMode(mini: boolean): Promise<DesktopPrefs>;
  SetWindowOpacity(opacity: number): Promise<DesktopPrefs>;
  SetTheme(theme: string): Promise<DesktopPrefs>;
  SetAlwaysOnTop(pinned: boolean): Promise<boolean>;
  WindowMinimize(): Promise<void>;
  WindowClose(): Promise<void>;
  HideToTray(): Promise<void>;
  RestartApp?(): Promise<void>;
  QuitApp(): Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppBindings;
      };
    };
    runtime?: {
      EventsOn?: (eventName: string, cb: (...data: unknown[]) => void) => () => void;
    };
  }
}

function getAppBridge(): WailsAppBindings {
  const app = window.go?.main?.App;
  if (!app) {
    throw new Error('桌面端 Wails IPC 未连接，请通过 todo-desktop 启动应用。');
  }
  return app;
}

export const desktopAPI = {
  isAvailable(): boolean {
    return Boolean(window.go?.main?.App);
  },

  getInitialState(): Promise<InitialState> {
    return getAppBridge().GetInitialState();
  },

  getAppInfo(): Promise<AppInfo> {
    return getAppBridge().GetAppInfo();
  },

  openIssues(): Promise<string> {
    return getAppBridge().OpenIssues();
  },

  checkForUpdates(): Promise<UpdateInfo> {
    return getAppBridge().CheckForUpdates();
  },

  applyUpdate(): Promise<UpdateApplyResult> {
    return getAppBridge().ApplyUpdate();
  },

  openReleaseURL(rawURL = ''): Promise<void> {
    return getAppBridge().OpenReleaseURL(rawURL);
  },

  listProjects(): Promise<ProjectSummary[]> {
    return getAppBridge().ListProjects();
  },

  pickProjectDirectory(): Promise<ProjectSummary> {
    const app = getAppBridge();
    if (typeof app.PickProjectDirectory === 'function') {
      return app.PickProjectDirectory();
    }
    return Promise.reject(new Error('当前后端版本不支持选择项目目录，请更新到最新版本。'));
  },

  addProjectPath(rawPath: string): Promise<ProjectSummary> {
    const app = getAppBridge();
    if (typeof app.AddProjectPath === 'function') {
      return app.AddProjectPath(rawPath);
    }
    return Promise.reject(new Error('当前后端版本不支持手动添加项目路径，请更新到最新版本。'));
  },

  moveTodoProject(
    id: string,
    targetProjectPath: string,
    agentID: string,
    expectedVersion: number,
    force: boolean,
  ): Promise<Todo> {
    const app = getAppBridge();
    if (typeof app.MoveTodoProject === 'function') {
      return app.MoveTodoProject(id, targetProjectPath, agentID, expectedVersion, force);
    }
    return Promise.reject(new Error('当前后端版本不支持跨项目移动，请更新到最新版本。'));
  },

  listTodos(projectKey: string, includeDone: boolean, ownerFilter: string): Promise<Todo[]> {
    return getAppBridge().ListTodos(projectKey, includeDone, ownerFilter);
  },

  createTodo(
    projectKey: string,
    title: string,
    notes: string,
    ownerAgent: string,
    agentID: string,
  ): Promise<Todo> {
    return getAppBridge().CreateTodo(projectKey, title, notes, ownerAgent, agentID);
  },

  createTodoWithStatus(
    project: string,
    title: string,
    notes: string,
    writerAgent: string,
    ownerAgent: string,
    status: string,
  ): Promise<Todo> {
    return getAppBridge().CreateTodoWithStatus(
      project,
      title,
      notes,
      writerAgent,
      ownerAgent,
      status,
    );
  },

  deleteTodo(
    id: string,
    agentID: string,
    expectedVersion: number,
    force: boolean,
  ): Promise<void> {
    return getAppBridge().DeleteTodo(id, agentID, expectedVersion, force);
  },

  claimTodo(id: string, agentID: string, expectedVersion: number, force: boolean): Promise<Todo> {
    return getAppBridge().ClaimTodo(id, agentID, expectedVersion, force);
  },

  updateTodo(req: UpdateTodoRequest): Promise<Todo> {
    return getAppBridge().UpdateTodo(req);
  },

  completeTodo(id: string, agentID: string, expectedVersion: number, force: boolean): Promise<Todo> {
    return getAppBridge().CompleteTodo(id, agentID, expectedVersion, force);
  },

  reopenTodo(id: string, agentID: string, expectedVersion: number, force: boolean): Promise<Todo> {
    return getAppBridge().ReopenTodo(id, agentID, expectedVersion, force);
  },

  listEvents(todoID: string): Promise<TodoEvent[]> {
    return getAppBridge().ListEvents(todoID);
  },

  listAgents(projectKey = ''): Promise<AgentProfile[]> {
    const app = getAppBridge();
    if (typeof app.ListAgents === 'function') {
      return app.ListAgents(projectKey);
    }
    return Promise.resolve([]);
  },

  setAgentRemark(agentID: string, remark: string): Promise<AgentProfile> {
    const app = getAppBridge();
    if (typeof app.SetAgentRemark === 'function') {
      return app.SetAgentRemark(agentID, remark);
    }
    return Promise.reject(new Error('当前后端版本不支持 Agent 备注，请重启或更新到最新版。'));
  },

  deleteAgent(agentID: string): Promise<void> {
    const app = getAppBridge();
    if (typeof app.DeleteAgent === 'function') {
      return app.DeleteAgent(agentID);
    }
    return Promise.reject(new Error('当前后端版本不支持删除 Agent，请重启或更新到最新版。'));
  },

  pruneAgents(): Promise<number> {
    const app = getAppBridge();
    if (typeof app.PruneAgents === 'function') {
      return app.PruneAgents();
    }
    return Promise.resolve(0);
  },

  getPreferences(): Promise<DesktopPrefs> {
    return getAppBridge().GetPreferences();
  },

  savePreferences(prefs: DesktopPrefs): Promise<DesktopPrefs> {
    return getAppBridge().SavePreferences(prefs);
  },

  saveWindowBounds(): Promise<DesktopPrefs> {
    return getAppBridge().SaveWindowBounds();
  },

  setMiniMode(mini: boolean): Promise<DesktopPrefs> {
    return getAppBridge().SetMiniMode(mini);
  },

  setWindowOpacity(opacity: number): Promise<DesktopPrefs> {
    return getAppBridge().SetWindowOpacity(opacity);
  },

  setTheme(theme: ThemeMode): Promise<DesktopPrefs> {
    return getAppBridge().SetTheme(theme);
  },

  setAlwaysOnTop(pinned: boolean): Promise<boolean> {
    return getAppBridge().SetAlwaysOnTop(pinned);
  },

  windowMinimize(): Promise<void> {
    return getAppBridge().WindowMinimize();
  },

  windowClose(): Promise<void> {
    return getAppBridge().WindowClose();
  },

  hideToTray(): Promise<void> {
    const app = getAppBridge();
    if (typeof app.HideToTray === 'function') {
      return app.HideToTray();
    }
    return app.WindowMinimize();
  },

  restartApp(): Promise<void> {
    const app = getAppBridge();
    if (typeof app.RestartApp === 'function') {
      return app.RestartApp();
    }
    return Promise.reject(new Error('当前后端版本不支持一键重启，请从托盘退出后重新打开。'));
  },

  quitApp(): Promise<void> {
    const app = getAppBridge();
    if (typeof app.QuitApp === 'function') {
      return app.QuitApp();
    }
    return app.WindowClose();
  },

  onTodosUpdated(callback: () => void): () => void {
    const eventsOn = window.runtime?.EventsOn;
    if (!eventsOn) {
      return () => {};
    }
    return eventsOn('todos:updated', () => {
      callback();
    });
  },

  onPrefsUpdated(callback: (prefs: DesktopPrefs) => void): () => void {
    const eventsOn = window.runtime?.EventsOn;
    if (!eventsOn) {
      return () => {};
    }
    return eventsOn('prefs:updated', (data: unknown) => {
      if (data && typeof data === 'object') {
        callback(data as DesktopPrefs);
      }
    });
  },

  onCheckUpdateRequested(callback: () => void): () => void {
    const eventsOn = window.runtime?.EventsOn;
    if (!eventsOn) {
      return () => {};
    }
    return eventsOn('tray:check-update', () => {
      callback();
    });
  },
};
