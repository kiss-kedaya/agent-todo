import React, { useEffect, useRef } from 'react';
import {
  ArrowUpCircle,
  CheckCircle2,
  Download,
  ExternalLink,
  RefreshCw,
  RotateCw,
  Sparkles,
  X,
} from 'lucide-react';
import type { UpdateInfo } from '../types/todo';

interface UpdatePopoverProps {
  open: boolean;
  appVersion: string;
  updateInfo: UpdateInfo | null;
  checking: boolean;
  applying: boolean;
  updateError: string | null;
  onClose: () => void;
  onCheck: () => void;
  onApply: () => void;
  onRestart: () => void;
  onOpenRelease: (url: string) => void;
}

export const UpdatePopover: React.FC<UpdatePopoverProps> = ({
  open,
  appVersion,
  updateInfo,
  checking,
  applying,
  updateError,
  onClose,
  onCheck,
  onApply,
  onRestart,
  onOpenRelease,
}) => {
  const panelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;

    const handlePointerDown = (e: MouseEvent) => {
      if (panelRef.current && !panelRef.current.contains(e.target as Node)) {
        onClose();
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }
    };

    document.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [open, onClose]);

  if (!open) return null;

  const hasUpdate = Boolean(updateInfo?.hasUpdate);
  const currentVer = updateInfo?.currentVersion || appVersion;
  const latestVer = updateInfo?.latestVersion || appVersion;
  const releaseUrl = updateInfo?.releaseUrl || '';

  return (
    <div
      ref={panelRef}
      role="dialog"
      aria-label="软件更新检测"
      className="popover-enter popover-surface no-drag absolute bottom-[calc(100%+6px)] left-0 z-50 rounded-xl border p-2.5"
      style={{
        width: 'min(278px, calc(100vw - 24px))',
        borderColor: hasUpdate ? 'var(--paper-accent-ring)' : 'var(--paper-border-strong)',
        transformOrigin: 'bottom left',
        color: 'var(--paper-ink)',
      }}
    >
      <div
        className="flex items-center justify-between gap-2 border-b pb-1.5"
        style={{ borderColor: 'var(--paper-border)' }}
      >
        <div className="flex items-center gap-1.5 text-[11.5px] font-semibold">
          {hasUpdate ? (
            <Sparkles
              className="h-3.5 w-3.5 shrink-0"
              strokeWidth={2}
              style={{ color: 'var(--paper-accent)' }}
              aria-hidden="true"
            />
          ) : (
            <ArrowUpCircle
              className="h-3.5 w-3.5 shrink-0"
              strokeWidth={2}
              style={{ color: 'var(--paper-accent)' }}
              aria-hidden="true"
            />
          )}
          <span>GitHub 版本更新</span>
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="关闭更新面板"
          className="hover-surface pressable-icon flex h-5 w-5 items-center justify-center rounded-md"
          style={{ color: 'var(--paper-ink-faint)' }}
        >
          <X className="h-3 w-3" strokeWidth={2.2} aria-hidden="true" />
        </button>
      </div>

      <div className="mt-2 space-y-2 text-[11px]">
        {checking && !applying ? (
          <div
            className="flex items-center gap-2 rounded-lg border px-2.5 py-2"
            style={{
              backgroundColor: 'var(--paper-meta-bg)',
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-muted)',
            }}
          >
            <RefreshCw className="h-3.5 w-3.5 shrink-0 animate-spin" strokeWidth={2} aria-hidden="true" />
            <span>正在连接 GitHub 检测最新版本...</span>
          </div>
        ) : updateError ? (
          <div
            className="wrap-anywhere rounded-lg border px-2.5 py-2 text-[10.5px]"
            style={{
              backgroundColor: 'var(--paper-danger-soft)',
              borderColor: 'var(--paper-danger)',
              color: 'var(--paper-danger)',
            }}
          >
            {updateError}
          </div>
        ) : hasUpdate ? (
          <div className="space-y-2">
            <div
              className="flex items-center justify-between gap-2 rounded-lg border px-2 py-1.5"
              style={{
                backgroundColor: 'var(--paper-accent-soft)',
                borderColor: 'var(--paper-accent-ring)',
              }}
            >
              <span className="font-medium" style={{ color: 'var(--paper-accent)' }}>
                发现新版本
              </span>
              <span
                className="font-mono-tabular text-[10.5px] font-semibold"
                style={{ color: 'var(--paper-accent)' }}
              >
                v{currentVer} → v{latestVer}
              </span>
            </div>

            {updateInfo?.notes && (
              <div
                className="sticky-scroll wrap-anywhere max-h-24 overflow-y-auto rounded-lg border px-2 py-1.5 text-[10px] leading-relaxed whitespace-pre-line"
                style={{
                  backgroundColor: 'var(--paper-meta-bg)',
                  borderColor: 'var(--paper-border)',
                  color: 'var(--paper-ink-muted)',
                }}
              >
                {updateInfo.notes}
              </div>
            )}

            {updateInfo?.canAutoApply ? (
              <button
                type="button"
                disabled={applying}
                onClick={onApply}
                className="pressable flex w-full items-center justify-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] font-semibold text-white hover:opacity-95 disabled:opacity-65"
                style={{ backgroundColor: 'var(--paper-accent)' }}
              >
                {applying ? (
                  <>
                    <RefreshCw className="h-3.5 w-3.5 animate-spin" strokeWidth={2.2} aria-hidden="true" />
                    <span>正在从 GitHub 拉取并校验 SHA256...</span>
                  </>
                ) : (
                  <>
                    <Download className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
                    <span>从 GitHub 拉取更新并重启</span>
                  </>
                )}
              </button>
            ) : (
              <button
                type="button"
                onClick={() => onOpenRelease(releaseUrl)}
                className="pressable flex w-full items-center justify-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] font-semibold text-white hover:opacity-95"
                style={{ backgroundColor: 'var(--paper-accent)' }}
              >
                <ExternalLink className="h-3.5 w-3.5" strokeWidth={2.2} aria-hidden="true" />
                <span>前往 GitHub 下载 v{latestVer}</span>
              </button>
            )}
          </div>
        ) : (
          <div
            className="flex items-center justify-between gap-2 rounded-lg border px-2.5 py-2"
            style={{
              backgroundColor: 'var(--paper-done-soft)',
              borderColor: 'var(--paper-border)',
            }}
          >
            <span className="inline-flex items-center gap-1.5 font-medium" style={{ color: 'var(--paper-done)' }}>
              <CheckCircle2 className="h-3.5 w-3.5 shrink-0" strokeWidth={2.2} aria-hidden="true" />
              <span>当前已是最新版本</span>
            </span>
            <span className="font-mono-tabular text-[10.5px] font-semibold" style={{ color: 'var(--paper-done)' }}>
              v{currentVer}
            </span>
          </div>
        )}

        <div className="flex items-center justify-between gap-1.5 pt-0.5">
          <div className="flex items-center gap-1">
            <button
              type="button"
              disabled={checking || applying}
              onClick={onCheck}
              className="hover-surface pressable flex h-6 items-center gap-1 rounded-md border px-2 text-[10.5px] leading-none font-medium whitespace-nowrap disabled:opacity-50"
              style={{
                borderColor: 'var(--paper-border)',
                color: 'var(--paper-ink-muted)',
              }}
            >
              <RefreshCw
                className={`h-3 w-3 shrink-0 ${checking ? 'animate-spin' : ''}`}
                strokeWidth={2}
                aria-hidden="true"
              />
              <span>重新检测</span>
            </button>

            <button
              type="button"
              disabled={applying}
              onClick={onRestart}
              title="保存位置并重启 Agent Todo（热更新后可立即加载新版本）"
              className="hover-surface pressable flex h-6 items-center gap-1 rounded-md border px-2 text-[10.5px] leading-none font-medium whitespace-nowrap disabled:opacity-50"
              style={{
                borderColor: 'var(--paper-border)',
                color: 'var(--paper-ink-muted)',
              }}
            >
              <RotateCw className="h-3 w-3 shrink-0" strokeWidth={2} aria-hidden="true" />
              <span>重启</span>
            </button>
          </div>

          <button
            type="button"
            onClick={() => onOpenRelease(releaseUrl)}
            className="hover-surface pressable flex h-6 items-center gap-1 rounded-md border px-2 text-[10.5px] leading-none font-medium whitespace-nowrap"
            style={{
              borderColor: 'var(--paper-border)',
              color: 'var(--paper-ink-muted)',
            }}
          >
            <span>Releases</span>
            <ExternalLink className="h-2.5 w-2.5 shrink-0" strokeWidth={2} aria-hidden="true" />
          </button>
        </div>
      </div>
    </div>
  );
};
