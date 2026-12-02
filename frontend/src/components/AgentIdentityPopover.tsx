import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Bot, Check, Copy, Pencil, Tag, Trash2, UserCog, X } from 'lucide-react';
import { formatAgentLabel, formatShortAgentId } from '../lib/format';
import type { AgentProfile } from '../types/todo';

interface AgentIdentityPopoverProps {
  agentId: string;
  knownAgents: string[];
  agents: AgentProfile[];
  agentRemarks: Record<string, string>;
  open: boolean;
  focusAgentId: string | null;
  onOpenChange: (open: boolean) => void;
  onSaveIdentity: (nextAgentId: string) => void;
  onSaveRemark: (targetAgentId: string, remark: string) => Promise<void>;
  onDeleteAgent: (targetAgentId: string) => Promise<void>;
}

type PopoverTab = 'remarks' | 'identity';

export const AgentIdentityPopover: React.FC<AgentIdentityPopoverProps> = ({
  agentId,
  knownAgents,
  agents,
  agentRemarks,
  open,
  focusAgentId,
  onOpenChange,
  onSaveIdentity,
  onSaveRemark,
  onDeleteAgent,
}) => {
  const [tab, setTab] = useState<PopoverTab>('remarks');
  const [identityDraft, setIdentityDraft] = useState(agentId);
  const [editingAgentId, setEditingAgentId] = useState<string | null>(null);
  const [remarkDraft, setRemarkDraft] = useState('');
  const [savingRemark, setSavingRemark] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const rootRef = useRef<HTMLDivElement | null>(null);
  const identityInputRef = useRef<HTMLInputElement | null>(null);
  const remarkInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    setIdentityDraft(agentId);
  }, [agentId]);

  useEffect(() => {
    if (!open) {
      setEditingAgentId(null);
      return;
    }

    if (focusAgentId) {
      setTab('remarks');
      setEditingAgentId(focusAgentId);
      setRemarkDraft(agentRemarks[focusAgentId] ?? '');
      window.setTimeout(() => {
        remarkInputRef.current?.focus();
        remarkInputRef.current?.select();
      }, 20);
    }

    const handlePointerDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        onOpenChange(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        if (editingAgentId) {
          setEditingAgentId(null);
        } else {
          onOpenChange(false);
        }
      }
    };

    document.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [open, focusAgentId, agentRemarks, editingAgentId, onOpenChange]);

  useEffect(() => {
    if (open && tab === 'identity') {
      window.setTimeout(() => {
        identityInputRef.current?.focus();
        identityInputRef.current?.select();
      }, 0);
    }
  }, [open, tab]);

  const mergedAgents = useMemo(() => {
    const map = new Map<string, AgentProfile>();
    for (const a of agents) {
      if (!a.agent_id) continue;
      map.set(a.agent_id, a);
    }
    const ensure = (id: string) => {
      const cleaned = id.trim();
      if (!cleaned || map.has(cleaned)) return;
      map.set(cleaned, {
        agent_id: cleaned,
        remark: agentRemarks[cleaned] ?? '',
        client: cleaned.includes(':') ? cleaned.split(':')[0] : '',
        last_project_key: '',
        first_seen_at: '',
        last_seen_at: '',
        updated_at: '',
      });
    };
    if (focusAgentId) ensure(focusAgentId);
    for (const k of knownAgents) ensure(k);
    ensure(agentId);
    ensure('desktop:user');

    return Array.from(map.values()).sort((a, b) => {
      if (focusAgentId) {
        if (a.agent_id === focusAgentId) return -1;
        if (b.agent_id === focusAgentId) return 1;
      }
      const aRem = Boolean(agentRemarks[a.agent_id] ?? a.remark);
      const bRem = Boolean(agentRemarks[b.agent_id] ?? b.remark);
      if (aRem !== bRem) return aRem ? -1 : 1;
      if (a.last_seen_at !== b.last_seen_at) {
        return b.last_seen_at.localeCompare(a.last_seen_at);
      }
      return a.agent_id.localeCompare(b.agent_id);
    });
  }, [agents, knownAgents, agentId, focusAgentId, agentRemarks]);

  const presets = useMemo(() => {
    return Array.from(new Set(['desktop:user', ...knownAgents, ...agents.map((a) => a.agent_id)])).slice(
      0,
      8,
    );
  }, [knownAgents, agents]);

  const startEditRemark = (targetId: string) => {
    setEditingAgentId(targetId);
    setRemarkDraft(agentRemarks[targetId] ?? '');
    window.setTimeout(() => {
      remarkInputRef.current?.focus();
      remarkInputRef.current?.select();
    }, 0);
  };

  const handleSaveRemarkSubmit = async (e: React.FormEvent, targetId: string) => {
    e.preventDefault();
    if (savingRemark) return;
    setSavingRemark(true);
    try {
      await onSaveRemark(targetId, remarkDraft.trim());
      setEditingAgentId(null);
    } finally {
      setSavingRemark(false);
    }
  };

  const handleCopyAgentId = async (targetId: string) => {
    try {
      await navigator.clipboard.writeText(targetId);
      setCopiedId(targetId);
      window.setTimeout(() => {
        setCopiedId((prev) => (prev === targetId ? null : prev));
      }, 1200);
    } catch {
      // ignore clipboard errors
    }
  };

  const handleIdentitySubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const cleaned = identityDraft.trim() || 'desktop:user';
    onSaveIdentity(cleaned);
    onOpenChange(false);
  };

  const triggerLabel = formatAgentLabel(agentId, agentRemarks) || 'desktop:user';

  return (
    <div ref={rootRef} className="no-drag relative shrink-0">
      <button
        type="button"
        onClick={() => {
          if (!open) {
            setIdentityDraft(agentId);
            setTab('remarks');
          }
          onOpenChange(!open);
        }}
        title={`Agent 备注与操作身份（当前：${triggerLabel} / ${agentId}）`}
        aria-label="管理 Agent 备注与当前操作身份"
        aria-expanded={open}
        className="hover-surface pressable font-mono-tabular inline-flex h-7 max-w-[106px] shrink-0 items-center gap-1 rounded-lg border px-2 text-[10.5px] font-medium min-[380px]:max-w-[126px]"
        style={{
          borderColor: open ? 'var(--paper-accent)' : 'var(--paper-border-strong)',
          backgroundColor: open ? 'var(--paper-accent-soft)' : 'var(--paper-card)',
          color: open ? 'var(--paper-accent)' : 'var(--paper-ink-muted)',
          boxShadow: open ? '0 0 0 2.5px var(--paper-accent-soft)' : undefined,
        }}
      >
        <Tag className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
        <span className="truncate">{triggerLabel}</span>
      </button>

      {open && (
        <div
          role="dialog"
          aria-label="Agent 备注与操作身份管理"
          className="popover-enter popover-surface absolute top-[calc(100%+5px)] right-0 z-50 rounded-xl border p-2.5"
          style={{
            width: 'min(308px, calc(100vw - 24px))',
            borderColor: 'var(--paper-border-strong)',
            transformOrigin: 'top right',
          }}
        >
          {/* Header with Tabs */}
          <div className="mb-2 flex items-center justify-between gap-2">
            <div
              className="inline-flex items-center gap-0.5 rounded-lg p-0.5"
              style={{ backgroundColor: 'var(--paper-elevated)' }}
              role="tablist"
            >
              <button
                type="button"
                role="tab"
                aria-selected={tab === 'remarks'}
                onClick={() => setTab('remarks')}
                className="pressable inline-flex items-center gap-1 rounded-[6px] px-2 py-0.5 text-[10.5px] font-semibold"
                style={
                  tab === 'remarks'
                    ? {
                        backgroundColor: 'var(--paper-card)',
                        color: 'var(--paper-accent)',
                        boxShadow: 'var(--paper-chip-shadow)',
                      }
                    : { color: 'var(--paper-ink-muted)' }
                }
              >
                <Tag className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
                <span>Agent 备注</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === 'identity'}
                onClick={() => setTab('identity')}
                className="pressable inline-flex items-center gap-1 rounded-[6px] px-2 py-0.5 text-[10.5px] font-semibold"
                style={
                  tab === 'identity'
                    ? {
                        backgroundColor: 'var(--paper-card)',
                        color: 'var(--paper-accent)',
                        boxShadow: 'var(--paper-chip-shadow)',
                      }
                    : { color: 'var(--paper-ink-muted)' }
                }
              >
                <UserCog className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
                <span>当前身份</span>
              </button>
            </div>

            <button
              type="button"
              onClick={() => onOpenChange(false)}
              aria-label="关闭"
              className="hover-surface pressable-icon flex h-5 w-5 items-center justify-center rounded-md"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <X className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
            </button>
          </div>

          {tab === 'remarks' ? (
            <div className="space-y-1.5">
              <p className="text-[10px] leading-relaxed" style={{ color: 'var(--paper-ink-faint)' }}>
                仅显示当前项目参与过待办的 Agent（按会话隔离防串台），设置备注后卡片、筛选与 @ 派单都会直接显示备注名。
              </p>

              <div className="sticky-scroll max-h-60 space-y-1.5 overflow-y-auto pr-0.5">
                {mergedAgents.map((item) => {
                  const currentRemark = (agentRemarks[item.agent_id] ?? item.remark ?? '').trim();
                  const isEditing = editingAgentId === item.agent_id;
                  const shortId = formatShortAgentId(item.agent_id);
                  const isActiveIdentity = item.agent_id === agentId;

                  return (
                    <div
                      key={item.agent_id}
                      className="rounded-lg border px-2 py-1.5"
                      style={{
                        borderColor: isEditing
                          ? 'var(--paper-accent)'
                          : 'var(--paper-border)',
                        backgroundColor: isEditing
                          ? 'var(--paper-accent-soft)'
                          : 'var(--paper-bg)',
                      }}
                    >
                      {isEditing ? (
                        <form
                          onSubmit={(e) => void handleSaveRemarkSubmit(e, item.agent_id)}
                          className="space-y-1.5"
                        >
                          <div
                            className="font-mono-tabular truncate text-[9.5px]"
                            style={{ color: 'var(--paper-ink-muted)' }}
                            title={item.agent_id}
                          >
                            {item.agent_id}
                          </div>
                          <div
                            className="input-shell flex items-center rounded-md border px-2 py-1"
                            style={{
                              backgroundColor: 'var(--paper-card)',
                              borderColor: 'var(--paper-border-strong)',
                            }}
                          >
                            <input
                              ref={remarkInputRef}
                              type="text"
                              value={remarkDraft}
                              onChange={(e) => setRemarkDraft(e.target.value)}
                              placeholder="如：发票对接 / 前端主开发（留空清除）"
                              aria-label="设置 Agent 备注"
                              className="bare-input w-full bg-transparent text-[11px] outline-none"
                              style={{ color: 'var(--paper-ink)' }}
                            />
                          </div>
                          <div className="flex items-center justify-end gap-1">
                            <button
                              type="button"
                              onClick={() => setEditingAgentId(null)}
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
                              disabled={savingRemark}
                              className="pressable inline-flex items-center gap-0.5 rounded-md px-2 py-0.5 text-[10px] font-medium text-white disabled:opacity-50"
                              style={{ backgroundColor: 'var(--paper-accent)' }}
                            >
                              <Check className="h-2.5 w-2.5" strokeWidth={2.4} aria-hidden="true" />
                              <span>保存备注</span>
                            </button>
                          </div>
                        </form>
                      ) : (
                        <div className="flex items-center justify-between gap-1.5">
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-1">
                              <Bot
                                className="h-3 w-3 shrink-0"
                                strokeWidth={2}
                                style={{
                                  color: currentRemark
                                    ? 'var(--paper-accent)'
                                    : 'var(--paper-ink-faint)',
                                }}
                                aria-hidden="true"
                              />
                              <span
                                className="truncate text-[11px] font-semibold"
                                style={{ color: 'var(--paper-ink)' }}
                                title={currentRemark || item.agent_id}
                              >
                                {currentRemark || shortId}
                              </span>
                              {isActiveIdentity && (
                                <span
                                  className="shrink-0 rounded-full px-1.5 py-0.2 text-[9px] font-medium"
                                  style={{
                                    backgroundColor: 'var(--paper-accent-soft)',
                                    color: 'var(--paper-accent)',
                                  }}
                                >
                                  当前
                                </span>
                              )}
                            </div>
                            <div
                              className="font-mono-tabular mt-0.5 truncate text-[9.5px]"
                              style={{ color: 'var(--paper-ink-faint)' }}
                              title={item.agent_id}
                            >
                              {item.agent_id}
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-0.5">
                            <button
                              type="button"
                              onClick={() => void handleCopyAgentId(item.agent_id)}
                              title={`复制完整标识：${item.agent_id}`}
                              aria-label="复制 Agent 标识"
                              className="hover-surface pressable-icon flex h-6 w-6 items-center justify-center rounded-md"
                              style={{
                                color:
                                  copiedId === item.agent_id
                                    ? 'var(--paper-done)'
                                    : 'var(--paper-ink-faint)',
                              }}
                            >
                              {copiedId === item.agent_id ? (
                                <Check className="h-3 w-3" strokeWidth={2.3} aria-hidden="true" />
                              ) : (
                                <Copy className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
                              )}
                            </button>
                            <button
                              type="button"
                              onClick={() => startEditRemark(item.agent_id)}
                              title={currentRemark ? '修改备注' : '设置备注'}
                              aria-label={currentRemark ? '修改备注' : '设置备注'}
                              className="hover-surface pressable inline-flex h-6 items-center gap-0.5 rounded-md border px-1.5 text-[10px] font-medium"
                              style={{
                                borderColor: 'var(--paper-border-strong)',
                                backgroundColor: 'var(--paper-card)',
                                color: currentRemark
                                  ? 'var(--paper-accent)'
                                  : 'var(--paper-ink-muted)',
                              }}
                            >
                              <Pencil className="h-2.5 w-2.5" strokeWidth={2} aria-hidden="true" />
                              <span>{currentRemark ? '改备注' : '设备注'}</span>
                            </button>
                            {!isActiveIdentity && item.agent_id !== 'desktop:user' && (
                              <button
                                type="button"
                                onClick={() => void onDeleteAgent(item.agent_id)}
                                title={`移除记录：${item.agent_id}`}
                                aria-label="删除 Agent 记录"
                                className="hover-danger pressable-icon flex h-6 w-6 items-center justify-center rounded-md"
                                style={{ color: 'var(--paper-danger)' }}
                              >
                                <Trash2 className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
                              </button>
                            )}
                          </div>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          ) : (
            <form onSubmit={handleIdentitySubmit} className="space-y-2">
              <p className="text-[10px] leading-relaxed" style={{ color: 'var(--paper-ink-faint)' }}>
                你在桌面便签新建待办时的写入者身份（默认 `desktop:user`）。
              </p>
              <div
                className="input-shell flex items-center rounded-lg border px-2 py-1"
                style={{
                  backgroundColor: 'var(--paper-bg)',
                  borderColor: 'var(--paper-border-strong)',
                }}
              >
                <input
                  ref={identityInputRef}
                  type="text"
                  value={identityDraft}
                  onChange={(e) => setIdentityDraft(e.target.value)}
                  placeholder="desktop:user"
                  aria-label="当前操作身份"
                  className="bare-input font-mono-tabular w-full bg-transparent text-[11.5px] outline-none"
                  style={{ color: 'var(--paper-ink)' }}
                />
              </div>

              {presets.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {presets.map((preset) => {
                    const isCurrent = preset === identityDraft.trim();
                    const label = formatAgentLabel(preset, agentRemarks);
                    return (
                      <button
                        key={preset}
                        type="button"
                        onClick={() => {
                          onSaveIdentity(preset);
                          onOpenChange(false);
                        }}
                        title={preset}
                        className="pressable max-w-full truncate rounded-full border px-2 py-0.5 text-[10px]"
                        style={
                          isCurrent
                            ? {
                                borderColor: 'var(--paper-accent-ring)',
                                backgroundColor: 'var(--paper-accent-soft)',
                                color: 'var(--paper-accent)',
                              }
                            : {
                                borderColor: 'var(--paper-border)',
                                backgroundColor: 'var(--paper-elevated)',
                                color: 'var(--paper-ink-muted)',
                              }
                        }
                      >
                        {label}
                      </button>
                    );
                  })}
                </div>
              )}

              <div className="flex items-center justify-end gap-1.5 pt-0.5">
                <button
                  type="button"
                  onClick={() => onOpenChange(false)}
                  className="hover-surface pressable rounded-lg border px-2.5 py-1 text-[11px] font-medium"
                  style={{
                    borderColor: 'var(--paper-border)',
                    color: 'var(--paper-ink-muted)',
                  }}
                >
                  取消
                </button>
                <button
                  type="submit"
                  className="pressable inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-[11px] font-medium text-white hover:opacity-95"
                  style={{ backgroundColor: 'var(--paper-accent)' }}
                >
                  <Check className="h-3 w-3" strokeWidth={2.4} aria-hidden="true" />
                  <span>切换身份</span>
                </button>
              </div>
            </form>
          )}
        </div>
      )}
    </div>
  );
};
