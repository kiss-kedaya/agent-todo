import React from 'react';

interface ErrorBoundaryState {
  hasError: boolean;
  message: string;
}

export class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  ErrorBoundaryState
> {
  constructor(props: { children: React.ReactNode }) {
    super(props);
    this.state = { hasError: false, message: '' };
  }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return {
      hasError: true,
      message: error?.message || '界面渲染出现异常',
    };
  }

  override render() {
    if (this.state.hasError) {
      return (
        <div className="sticky-paper-surface flex h-full w-full flex-col items-center justify-center p-6 text-center">
          <div
            className="w-full max-w-xs rounded-xl border p-4"
            style={{
              backgroundColor: 'var(--paper-card)',
              borderColor: 'var(--paper-border-strong)',
              boxShadow: 'var(--paper-shadow)',
            }}
          >
            <p className="text-sm font-semibold" style={{ color: 'var(--paper-danger)' }}>
              便签界面发生异常
            </p>
            <p
              className="mt-2 break-words text-xs leading-relaxed"
              style={{ color: 'var(--paper-ink-muted)' }}
            >
              {this.state.message}
            </p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="mt-4 rounded-lg px-3 py-1.5 text-xs font-medium text-white transition-opacity hover:opacity-90"
              style={{ backgroundColor: 'var(--paper-accent)' }}
            >
              重新加载便签
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
