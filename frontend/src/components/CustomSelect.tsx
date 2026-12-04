import React, { useEffect, useId, useRef, useState } from 'react';
import { Check, ChevronDown } from 'lucide-react';
import { formatMiddleEllipsis } from '../lib/format';

export interface CustomSelectOption {
  value: string;
  label: string;
  subtitle?: string;
  badge?: string;
  icon?: React.ReactNode;
  dotColor?: string;
}

interface CustomSelectProps {
  value: string;
  options: CustomSelectOption[];
  onChange: (value: string) => void;
  ariaLabel: string;
  title?: string;
  icon?: React.ReactNode;
  size?: 'sm' | 'xs';
  align?: 'left' | 'right';
  activeTint?: boolean;
  menuMinWidth?: number;
  className?: string;
  renderFooter?: (close: () => void) => React.ReactNode;
}

export const CustomSelect: React.FC<CustomSelectProps> = ({
  value,
  options,
  onChange,
  ariaLabel,
  title,
  icon,
  size = 'sm',
  align = 'left',
  activeTint = false,
  menuMinWidth,
  className = '',
  renderFooter,
}) => {
  const [open, setOpen] = useState(false);
  const [highlightIndex, setHighlightIndex] = useState(-1);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const listboxId = useId();

  const selectedIndex = options.findIndex((o) => o.value === value);
  const selectedOption = selectedIndex >= 0 ? options[selectedIndex] : options[0];

  useEffect(() => {
    if (!open) return;

    const handlePointerDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const inEditable =
        target &&
        (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable);
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        setOpen(false);
      } else if (inEditable) {
        return;
      } else if (e.key === 'ArrowDown') {
        e.preventDefault();
        setHighlightIndex((prev) => (options.length === 0 ? -1 : (prev + 1) % options.length));
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        setHighlightIndex((prev) =>
          options.length === 0 ? -1 : (prev - 1 + options.length) % options.length,
        );
      } else if (e.key === 'Home') {
        e.preventDefault();
        setHighlightIndex(options.length > 0 ? 0 : -1);
      } else if (e.key === 'End') {
        e.preventDefault();
        setHighlightIndex(options.length > 0 ? options.length - 1 : -1);
      } else if (e.key === 'Enter' || e.key === ' ') {
        if (highlightIndex >= 0 && highlightIndex < options.length) {
          e.preventDefault();
          onChange(options[highlightIndex].value);
          setOpen(false);
        }
      }
    };

    document.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown, true);
    };
  }, [open, highlightIndex, options, onChange]);

  const toggleOpen = () => {
    setOpen((prev) => {
      const next = !prev;
      if (next) {
        setHighlightIndex(selectedIndex >= 0 ? selectedIndex : 0);
      }
      return next;
    });
  };

  const isSm = size === 'sm';

  return (
    <div ref={rootRef} className={`no-drag relative ${className}`}>
      <button
        type="button"
        role="combobox"
        aria-label={ariaLabel}
        aria-expanded={open}
        aria-controls={listboxId}
        aria-haspopup="listbox"
        title={title ?? selectedOption?.subtitle ?? selectedOption?.label}
        onClick={toggleOpen}
        className={`hover-surface pressable flex w-full items-center justify-between gap-1.5 border text-left ${
          isSm
            ? 'h-7 rounded-lg px-2 text-xs font-medium'
            : 'h-6 rounded-md px-1.5 text-[10.5px] font-medium'
        }`}
        style={{
          backgroundColor: activeTint ? 'var(--paper-accent-soft)' : 'var(--paper-card)',
          borderColor: open
            ? 'var(--paper-accent)'
            : activeTint
              ? 'var(--paper-accent-ring)'
              : 'var(--paper-border-strong)',
          color: activeTint ? 'var(--paper-accent)' : 'var(--paper-ink)',
          boxShadow: open ? '0 0 0 2.5px var(--paper-accent-soft)' : undefined,
        }}
      >
        <span className="flex min-w-0 flex-1 items-center gap-1.5">
          {icon && <span className="flex shrink-0 items-center">{icon}</span>}
          <span className="truncate">{selectedOption?.label ?? ''}</span>
          {selectedOption?.badge && (
            <span
              className="font-mono-tabular shrink-0 rounded-full px-1.5 py-0.5 text-[9.5px] font-medium leading-none"
              style={{
                backgroundColor: 'var(--paper-elevated)',
                color: 'var(--paper-ink-muted)',
              }}
            >
              {selectedOption.badge}
            </span>
          )}
        </span>
        <ChevronDown
          className={`shrink-0 transition-transform duration-150 ${isSm ? 'h-3.5 w-3.5' : 'h-3 w-3'} ${
            open ? 'rotate-180' : 'rotate-0'
          }`}
          strokeWidth={2}
          style={{
            color: activeTint ? 'var(--paper-accent)' : 'var(--paper-ink-faint)',
            transitionTimingFunction: 'var(--ease-out)',
          }}
          aria-hidden="true"
        />
      </button>

      {open && (
        <div
          id={listboxId}
          role="listbox"
          aria-label={ariaLabel}
          className={`popover-enter popover-surface sticky-scroll absolute top-[calc(100%+5px)] z-50 max-h-60 overflow-y-auto rounded-xl border p-1 ${
            align === 'right' ? 'right-0' : 'left-0'
          }`}
          style={{
            minWidth: menuMinWidth ? `min(${menuMinWidth}px, calc(100vw - 24px))` : '100%',
            maxWidth: 'min(296px, calc(100vw - 24px))',
            borderColor: 'var(--paper-border-strong)',
            transformOrigin: align === 'right' ? 'top right' : 'top left',
          }}
        >
          {options.map((opt, idx) => {
            const isSelected = opt.value === value;
            const isHighlighted = idx === highlightIndex;
            return (
              <button
                key={opt.value}
                type="button"
                role="option"
                aria-selected={isSelected}
                onMouseEnter={() => setHighlightIndex(idx)}
                onClick={() => {
                  onChange(opt.value);
                  setOpen(false);
                }}
                className="pressable flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left"
                style={{
                  backgroundColor: isSelected
                    ? 'var(--paper-accent-soft)'
                    : isHighlighted
                      ? 'var(--paper-hover)'
                      : 'transparent',
                  color: isSelected ? 'var(--paper-accent)' : 'var(--paper-ink)',
                }}
              >
                {opt.icon ? (
                  <span className="flex shrink-0 items-center opacity-85">{opt.icon}</span>
                ) : opt.dotColor ? (
                  <span
                    className="h-1.5 w-1.5 shrink-0 rounded-full"
                    style={{ backgroundColor: opt.dotColor }}
                  />
                ) : null}

                <span className="min-w-0 flex-1">
                  <span className="flex items-center justify-between gap-2">
                    <span
                      className={`truncate text-[11.5px] leading-snug ${
                        isSelected ? 'font-semibold' : 'font-medium'
                      }`}
                      title={opt.label}
                    >
                      {opt.label}
                    </span>
                    {opt.badge && (
                      <span
                        className="font-mono-tabular shrink-0 rounded-full px-1.5 py-0.5 text-[9.5px] leading-none"
                        style={{
                          backgroundColor: isSelected
                            ? 'var(--paper-card)'
                            : 'var(--paper-elevated)',
                          color: isSelected ? 'var(--paper-accent)' : 'var(--paper-ink-muted)',
                        }}
                      >
                        {opt.badge}
                      </span>
                    )}
                  </span>
                  {opt.subtitle && (
                    <span
                      className="font-mono-tabular mt-0.5 block truncate text-[9.5px] leading-tight"
                      style={{ color: 'var(--paper-ink-faint)' }}
                      title={opt.subtitle}
                    >
                      {formatMiddleEllipsis(opt.subtitle, 36)}
                    </span>
                  )}
                </span>

                <span className="flex h-3.5 w-3.5 shrink-0 items-center justify-center">
                  {isSelected && (
                    <Check
                      className="h-3.5 w-3.5"
                      strokeWidth={2.4}
                      style={{ color: 'var(--paper-accent)' }}
                      aria-hidden="true"
                    />
                  )}
                </span>
              </button>
            );
          })}
          {renderFooter && (
            <div
              className="mt-1 border-t pt-1"
              style={{ borderColor: 'var(--paper-border)' }}
            >
              {renderFooter(() => setOpen(false))}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
