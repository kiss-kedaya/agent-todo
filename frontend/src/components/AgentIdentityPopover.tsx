import React, { useEffect, useRef, useState } from 'react';
import { Check, UserCog, X } from 'lucide-react';

interface AgentIdentityPopoverProps {
  agentId: string;
  knownAgents: string[];
  onSave: (nextAgentId: string) => void;
}

export const AgentIdentityPopover: React.FC<AgentIdentityPopoverProps> = ({
  agentId,
  knownAgents,
  onSave,
}) => {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(agentId);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    setDraft(agentId);
  }, [agentId]);

  useEffect(() => {
    if (!open) return;
    window.setTimeout(() => {
      inputRef.current?.focus();
      inputRef.current?.select();
    }, 0);

    const handlePointerDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setOpen(false);
      }
    };

    document.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [open]);

  const presets = Array.from(new Set(['desktop:user', ...knownAgents])).slice(0, 6);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const cleaned = draft.trim() || 'desktop:user';
    onSave(cleaned);
    setOpen(false);
  };

  return (
    <div ref={rootRef} className="no-drag relative shrink-0">
      <button
        type="button"
        onClick={() => {
          setDraft(agentId);
          setOpen((prev) => !prev);
        }}
        title={`当前操作身份：${agentId}（点击切换）`}
        aria-label="切换当前操作身份"
        aria-expanded={open}
        className="hover-surface pressable font-mono-tabular inline-flex h-7 max-w-[98px] shrink-0 items-center gap-1 rounded-lg border px-2 text-[10.5px] font-medium min-[380px]:max-w-[116px]"
        style={{
          borderColor: open ? 'var(--paper-accent)' : 'var(--paper-border-strong)',
          backgroundColor: open ? 'var(--paper-accent-soft)' : 'var(--paper-card)',
          color: open ? 'var(--paper-accent)' : 'var(--paper-ink-muted)',
          boxShadow: open ? '0 0 0 2.5px var(--paper-accent-soft)' : undefined,
        }}
      >
        <UserCog className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
        <span className="truncate">{agentId}</span>
      </button>

      {open && (
        <div
          role="dialog"
          aria-label="设置当前操作身份"
          className="popover-enter popover-surface absolute top-[calc(100%+5px)] right-0 z-50 rounded-xl border p-2.5"
          style={{
            width: 'min(242px, calc(100vw - 24px))',
            borderColor: 'var(--paper-border-strong)',
            transformOrigin: 'top right',
          }}
        >
          <div className="mb-2 flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 text-[11px] font-semibold">
              <UserCog
                className="h-3.5 w-3.5 shrink-0"
                strokeWidth={2}
                style={{ color: 'var(--paper-accent)' }}
                aria-hidden="true"
              />
              <span>当前操作身份</span>
            </div>
            <button
              type="button"
              onClick={() => setOpen(false)}
              aria-label="关闭"
              className="hover-surface pressable-icon flex h-5 w-5 items-center justify-center rounded-md"
              style={{ color: 'var(--paper-ink-faint)' }}
            >
              <X className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
            </button>
          </div>

          <form onSubmit={handleSubmit} className="space-y-2">
            <div
              className="input-shell flex items-center rounded-lg border px-2 py-1"
              style={{
                backgroundColor: 'var(--paper-bg)',
                borderColor: 'var(--paper-border-strong)',
              }}
            >
              <input
                ref={inputRef}
                type="text"
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                placeholder="desktop:user"
                aria-label="当前操作身份"
                className="bare-input font-mono-tabular w-full bg-transparent text-[11.5px] outline-none"
                style={{ color: 'var(--paper-ink)' }}
              />
            </div>

            {presets.length > 0 && (
              <div className="flex flex-wrap gap-1">
                {presets.map((preset) => {
                  const isCurrent = preset === draft.trim();
                  return (
                    <button
                      key={preset}
                      type="button"
                      onClick={() => {
                        onSave(preset);
                        setOpen(false);
                      }}
                      title={preset}
                      className="pressable font-mono-tabular max-w-full truncate rounded-full border px-2 py-0.5 text-[10px]"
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
                      {preset}
                    </button>
                  );
                })}
              </div>
            )}

            <div className="flex items-center justify-end gap-1.5 pt-0.5">
              <button
                type="button"
                onClick={() => setOpen(false)}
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
                <span>保存</span>
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
};
