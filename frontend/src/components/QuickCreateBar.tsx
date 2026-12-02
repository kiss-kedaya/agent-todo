import React, { useMemo, useState } from 'react';
import { Bot, Clock, CornerDownLeft, FileText, Plus, X } from 'lucide-react';
import { formatAgentLabel, parseInlineAgent } from '../lib/format';

interface QuickCreateBarProps {
  inputRef: React.RefObject<HTMLInputElement | null>;
  knownAgents: string[];
  agentRemarks: Record<string, string>;
  busy: boolean;
  compact?: boolean;
  onCreate: (title: string, notes: string, ownerAgent: string, status: string) => Promise<boolean>;
}

export const QuickCreateBar: React.FC<QuickCreateBarProps> = ({
  inputRef,
  knownAgents,
  agentRemarks,
  busy,
  compact = false,
  onCreate,
}) => {
  const [rawInput, setRawInput] = useState('');
  const [notes, setNotes] = useState('');
  const [initialStatus, setInitialStatus] = useState<'' | 'waiting'>('');
  const [detailsOpen, setDetailsOpen] = useState(false);

  const parsed = useMemo(() => parseInlineAgent(rawInput), [rawInput]);

  const matchingAgents = useMemo(() => {
    if (parsed.activeAtQuery === null) return [];
    const q = parsed.activeAtQuery.toLowerCase();
    return knownAgents
      .filter((a) => {
        const remark = (agentRemarks[a] ?? '').toLowerCase();
        return a.toLowerCase().includes(q) || remark.includes(q);
      })
      .slice(0, 6);
  }, [knownAgents, agentRemarks, parsed.activeAtQuery]);

  const handleSelectAgentChip = (agent: string) => {
    if (parsed.activeTokenStart >= 0 && parsed.activeTokenEnd >= parsed.activeTokenStart) {
      const before = rawInput.slice(0, parsed.activeTokenStart);
      const after = rawInput.slice(parsed.activeTokenEnd);
      const next = `${before}@${agent} ${after.trimStart()}`;
      setRawInput(next);
    } else {
      setRawInput((prev) => (prev.trim() ? `${prev.trim()} @${agent} ` : `@${agent} `));
    }
    inputRef.current?.focus();
  };

  const handleClearParsedOwner = () => {
    setRawInput(parsed.title);
    inputRef.current?.focus();
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!parsed.title || busy) return;
    const ok = await onCreate(parsed.title, notes.trim(), parsed.ownerAgent, initialStatus);
    if (ok) {
      setRawInput('');
      setNotes('');
      setInitialStatus('');
      setDetailsOpen(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="space-y-1.5">
      <div
        className="input-shell flex h-8 items-center gap-1.5 rounded-lg border px-2"
        style={{
          backgroundColor: 'var(--paper-card)',
          borderColor: 'var(--paper-border-strong)',
        }}
      >
        <Plus
          className="h-3.5 w-3.5 shrink-0"
          strokeWidth={2.2}
          style={{ color: 'var(--paper-accent)' }}
          aria-hidden="true"
        />
        <input
          ref={inputRef}
          type="text"
          value={rawInput}
          onChange={(e) => setRawInput(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              e.stopPropagation();
              if (detailsOpen) {
                setDetailsOpen(false);
              } else if (rawInput) {
                setRawInput('');
              } else {
                inputRef.current?.blur();
              }
            }
          }}
          placeholder={
            compact
              ? '输入待办，支持 @agent 回车创建...'
              : '快速创建待办，输入 @agent 指定归属 (N)...'
          }
          aria-label="快速创建待办"
          className="bare-input min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:opacity-60"
          style={{ color: 'var(--paper-ink)' }}
        />

        {!compact && (
          <button
            type="button"
            onClick={() => setDetailsOpen((prev) => !prev)}
            title={detailsOpen ? '收起备注与初始状态' : '展开备注与初始状态'}
            aria-label={detailsOpen ? '收起备注与初始状态' : '展开备注与初始状态'}
            className="hover-surface pressable-icon no-drag flex h-5 w-5 shrink-0 items-center justify-center rounded-md"
            style={{
              backgroundColor:
                detailsOpen || notes.trim() || initialStatus === 'waiting'
                  ? 'var(--paper-accent-soft)'
                  : 'transparent',
              color:
                detailsOpen || notes.trim() || initialStatus === 'waiting'
                  ? 'var(--paper-accent)'
                  : 'var(--paper-ink-faint)',
            }}
          >
            <FileText className="h-3 w-3" strokeWidth={2} aria-hidden="true" />
          </button>
        )}

        <button
          type="submit"
          disabled={busy || !parsed.title}
          title="回车立即创建"
          aria-label="创建待办"
          className="pressable no-drag flex h-5 shrink-0 items-center justify-center rounded-md px-1.5 text-[10.5px] font-medium text-white hover:opacity-95 disabled:opacity-35"
          style={{ backgroundColor: 'var(--paper-accent)' }}
        >
          <CornerDownLeft className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
        </button>
      </div>

      {/* Inline @agent preview pill & autocomplete chips */}
      {(parsed.ownerAgent || matchingAgents.length > 0) && (
        <div className="flex flex-wrap items-center gap-1 px-0.5 text-[10.5px]">
          {parsed.ownerAgent && (
            <span
              className="font-mono-tabular inline-flex max-w-full items-center gap-1 rounded-full px-2 py-0.5 font-medium"
              style={{
                backgroundColor: 'var(--paper-accent-soft)',
                color: 'var(--paper-accent)',
              }}
              title={`@${parsed.ownerAgent}`}
            >
              <Bot className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span className="truncate">@{formatAgentLabel(parsed.ownerAgent, agentRemarks)}</span>
              <button
                type="button"
                onClick={handleClearParsedOwner}
                aria-label="移除指定归属 Agent"
                className="pressable-icon ml-0.5 shrink-0 rounded-full hover:opacity-75"
              >
                <X className="h-2.5 w-2.5" strokeWidth={2.4} aria-hidden="true" />
              </button>
            </span>
          )}

          {matchingAgents.map((agent) => {
            const label = formatAgentLabel(agent, agentRemarks);
            const hasRemark = Boolean(agentRemarks[agent]?.trim());
            return (
              <button
                key={agent}
                type="button"
                onClick={() => handleSelectAgentChip(agent)}
                title={hasRemark ? `${label} (${agent})` : `@${agent}`}
                className="pressable inline-flex max-w-full items-center gap-0.5 truncate rounded-full border px-1.5 py-0.5 text-[10px]"
                style={{
                  borderColor: 'var(--paper-border-strong)',
                  backgroundColor: 'var(--paper-elevated)',
                  color: 'var(--paper-ink-muted)',
                }}
              >
                <span className={hasRemark ? 'truncate font-medium' : 'font-mono-tabular truncate'}>
                  @{label}
                </span>
              </button>
            );
          })}
        </div>
      )}

      {/* Optional Notes & Initial Status Drawer (collapsed by default) */}
      {!compact && detailsOpen && (
        <div
          className="space-y-1.5 rounded-lg border p-2"
          style={{
            backgroundColor: 'var(--paper-card)',
            borderColor: 'var(--paper-border-strong)',
          }}
        >
          <textarea
            rows={2}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.stopPropagation();
                setDetailsOpen(false);
              }
            }}
            placeholder="补充备注说明（可选）"
            className="w-full resize-none rounded-md border px-2 py-1 text-[11px] outline-none"
            style={{
              backgroundColor: 'var(--paper-bg)',
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink)',
            }}
          />
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[10.5px]" style={{ color: 'var(--paper-ink-faint)' }}>
              初始状态
            </span>
            <div className="flex items-center gap-1">
              <button
                type="button"
                onClick={() => setInitialStatus('')}
                className="rounded-md px-2 py-0.5 text-[10.5px] font-medium transition-colors"
                style={
                  initialStatus === ''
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
                待办
              </button>
              <button
                type="button"
                onClick={() => setInitialStatus('waiting')}
                className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10.5px] font-medium transition-colors"
                style={
                  initialStatus === 'waiting'
                    ? {
                        backgroundColor: 'var(--paper-waiting-soft)',
                        color: 'var(--paper-waiting)',
                      }
                    : {
                        backgroundColor: 'transparent',
                        color: 'var(--paper-ink-muted)',
                      }
                }
              >
                <Clock className="h-2.5 w-2.5" strokeWidth={2.2} aria-hidden="true" />
                <span>待确认</span>
              </button>
            </div>
          </div>
        </div>
      )}
    </form>
  );
};
