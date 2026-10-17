/** Top-level error boundary — never show a white screen (spec §5.6). */
import { Component, type ErrorInfo, type ReactNode } from "react";

interface State {
  error: Error | null;
}

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("Unhandled UI error:", error, info.componentStack);
  }

  render() {
    if (this.state.error) {
      return (
        <div className="flex min-h-screen items-center justify-center bg-slate-950 p-6">
          <div className="w-full max-w-md rounded-xl border border-red-500/30 bg-red-500/10 p-5 text-red-100">
            <h1 className="text-lg font-semibold">Something broke on this page</h1>
            <p className="mt-1 text-sm text-red-200/90">{this.state.error.message}</p>
            <button
              type="button"
              className="btn btn-secondary mt-4"
              onClick={() => {
                this.setState({ error: null });
                window.location.reload();
              }}
            >
              Reload
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
