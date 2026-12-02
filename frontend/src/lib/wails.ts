import type {
  AppInfo,
  InitialState,
  ProjectSummary,
  Todo,
  TodoEvent,
  UpdateTodoRequest,
} from '../types/todo';

interface WailsAppBindings {
  GetInitialState(): Promise<InitialState>;
  GetAppInfo(): Promise<AppInfo>;
  OpenIssues(): Promise<string>;
  ListProjects(): Promise<ProjectSummary[]>;
  ListTodos(projectKey: string, includeDone: boolean, ownerFilter: string): Promise<Todo[]>;
  CreateTodo(
    projectKey: string,
    title: string,
    notes: string,
    ownerAgent: string,
    agentID: string,
  ): Promise<Todo>;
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
  SetAlwaysOnTop(pinned: boolean): Promise<boolean>;
  WindowMinimize(): Promise<void>;
  WindowClose(): Promise<void>;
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

  listProjects(): Promise<ProjectSummary[]> {
    return getAppBridge().ListProjects();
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

  setAlwaysOnTop(pinned: boolean): Promise<boolean> {
    return getAppBridge().SetAlwaysOnTop(pinned);
  },

  windowMinimize(): Promise<void> {
    return getAppBridge().WindowMinimize();
  },

  windowClose(): Promise<void> {
    return getAppBridge().WindowClose();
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
};
