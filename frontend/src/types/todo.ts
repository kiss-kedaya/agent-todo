export type TodoStatus = 'open' | 'waiting' | 'in_progress' | 'done';

export interface Todo {
  id: string;
  project_key: string;
  project_name: string;
  title: string;
  notes: string;
  status: TodoStatus;
  created_by: string;
  owner_agent: string;
  created_at: string;
  updated_at: string;
  completed_at: string | null;
  version: number;
}

export interface TodoEvent {
  event_id: string;
  todo_id: string;
  project_key: string;
  actor_agent: string;
  action: string;
  prev_owner: string;
  new_owner: string;
  prev_status: string;
  new_status: string;
  detail: string;
  created_at: string;
}

export interface ProjectSummary {
  project_key: string;
  project_name: string;
  total_count: number;
  open_count: number;
  waiting_count: number;
  in_progress_count: number;
  done_count: number;
  last_updated_at: string;
}

export interface AgentProfile {
  agent_id: string;
  remark: string;
  client: string;
  last_project_key: string;
  first_seen_at: string;
  last_seen_at: string;
  updated_at: string;
}

export interface AppInfo {
  version: string;
  repoUrl: string;
  issuesUrl: string;
}

export interface UpdateInfo {
  currentVersion: string;
  latestVersion: string;
  hasUpdate: boolean;
  releaseUrl: string;
  publishedAt: string;
  assetName: string;
  assetUrl: string;
  checksumsUrl: string;
  notes: string;
  canAutoApply: boolean;
  checkedAt: string;
}

export interface UpdateApplyResult {
  applied: boolean;
  restarting: boolean;
  latestVersion: string;
  updatedFiles: string[];
  message: string;
}

export interface DesktopPrefs {
  theme: ThemeMode | string;
  pinned: boolean;
  miniMode: boolean;
  opacity: number;
  windowX: number;
  windowY: number;
  windowWidth: number;
  windowHeight: number;
  expandedWidth: number;
  expandedHeight: number;
  agentId: string;
  lastProjectKey: string;
  savedProjects?: string[];
  hasBounds: boolean;
}

export interface InitialState {
  defaultProjectKey: string;
  defaultProjectName: string;
  projects: ProjectSummary[];
  todos: Todo[];
  agents?: AgentProfile[];
  pinned: boolean;
  prefs: DesktopPrefs;
  dbPath: string;
  agentId: string;
  version: string;
  repoUrl: string;
  issuesUrl: string;
}

export interface UpdateTodoRequest {
  id: string;
  agent_id: string;
  title?: string;
  notes?: string;
  status?: string;
  owner_agent?: string;
  expected_version: number;
  force: boolean;
}

export type ThemeMode = 'paper' | 'obsidian';
export type FilterMode = 'all' | 'active' | 'waiting' | 'done';
export type AgentFilterMode = 'all' | 'mine' | 'unclaimed' | (string & {});
export type DayGroupKey = 'today' | 'yesterday' | 'earlier';
