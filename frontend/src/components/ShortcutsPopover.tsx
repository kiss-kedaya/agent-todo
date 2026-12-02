import React from 'react';
import { Keyboard, X } from 'lucide-react';

interface ShortcutsPopoverProps {
  open: boolean;
  onClose: () => void;
}

const SHORTCUTS: Array<{ keys: string; desc: string }> = [
  { keys: 'N', desc: '聚焦快速新建输入框' },
  { keys: '/', desc: '展开并聚焦搜索框' },
  { keys: '1 - 4', desc: '切换 全部 / 未完成 / 待确认 / 已完成' },
  { keys: 'T', desc: '切换 暖纸 / 暗黑石墨 主题' },
  { keys: 'P', desc: '切换窗口置顶' },
  { keys: 'M', desc: '切换迷你便签模式' },
  { keys: '?', desc: '打开 / 关闭快捷键说明' },
  { keys: 'Esc', desc: '关闭浮层 / 清除搜索或失焦' },
];

export const ShortcutsPopover: React.FC<ShortcutsPopoverProps> = ({ open, onClose }) => {
  if (!open) return null;

  return (
    <div
      className="no-drag fixed inset-0 z-50 flex items-center justify-center bg-black/25 p-3 backdrop-blur-[1px]"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-label="键盘快捷键"
    >
      <div
        className="animate-toast-in w-full max-w-[320px] rounded-xl border p-3"
        style={{
          backgroundColor: 'var(--paper-card)',
          borderColor: 'var(--paper-border-strong)',
          boxShadow: 'var(--paper-shadow-hover)',
          color: 'var(--paper-ink)',
        }}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between border-b pb-2"
          style={{ borderColor: 'var(--paper-border)' }}
        >
          <div className="flex items-center gap-1.5 text-xs font-semibold">
            <Keyboard
              className="h-3.5 w-3.5"
              strokeWidth={2}
              style={{ color: 'var(--paper-accent)' }}
              aria-hidden="true"
            />
            <span>快捷键一览</span>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭快捷键面板"
            className="hover-surface flex h-5 w-5 items-center justify-center rounded-md transition-colors"
            style={{ color: 'var(--paper-ink-muted)' }}
          >
            <X className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
          </button>
        </div>

        <ul className="mt-2 space-y-1.5 text-[11px]">
          {SHORTCUTS.map((item) => (
            <li key={item.keys} className="flex items-center justify-between gap-2">
              <span style={{ color: 'var(--paper-ink-muted)' }}>{item.desc}</span>
              <kbd
                className="font-mono-tabular shrink-0 rounded border px-1.5 py-0.5 text-[10px] font-semibold"
                style={{
                  backgroundColor: 'var(--paper-bg)',
                  borderColor: 'var(--paper-border-strong)',
                  color: 'var(--paper-ink)',
                }}
              >
                {item.keys}
              </kbd>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
};
