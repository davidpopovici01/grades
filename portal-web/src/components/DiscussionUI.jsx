export function DiscussionBadge({ children, tone = 'gray' }) {
  const tones = {
    gray: 'bg-gray-100 text-gray-700 border-gray-200',
    blue: 'bg-blue-50 text-blue-700 border-blue-200',
    green: 'bg-emerald-50 text-emerald-700 border-emerald-200',
    amber: 'bg-amber-50 text-amber-800 border-amber-200',
    red: 'bg-red-50 text-red-700 border-red-200',
    violet: 'bg-violet-50 text-violet-700 border-violet-200',
  };
  return (
    <span className={`inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[11px] font-medium leading-4 ${tones[tone] || tones.gray}`}>
      {children}
    </span>
  );
}

export function DiscussionLoading({ label = 'Loading discussion…' }) {
  return (
    <div className="flex items-center justify-center gap-3 py-16 text-sm text-gray-500" role="status">
      <span className="h-5 w-5 animate-spin rounded-full border-2 border-gray-300 border-t-blue-600" aria-hidden="true" />
      {label}
    </div>
  );
}

export function DiscussionError({ error, onRetry }) {
  return (
    <div className="rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-800" role="alert">
      <p>{error}</p>
      {onRetry && (
        <button type="button" onClick={onRetry} className="mt-2 inline-flex min-h-11 items-center font-medium underline underline-offset-2 sm:min-h-9">
          Try again
        </button>
      )}
    </div>
  );
}

export function DiscussionEmpty({ title, children, action }) {
  return (
    <div className="rounded-xl border border-dashed border-gray-300 bg-white px-6 py-12 text-center">
      <div className="mx-auto mb-3 flex h-11 w-11 items-center justify-center rounded-full bg-blue-50 text-xl text-blue-600" aria-hidden="true">?</div>
      <h3 className="font-semibold text-gray-900">{title}</h3>
      {children && <p className="mx-auto mt-2 max-w-md text-sm leading-6 text-gray-500">{children}</p>}
      {action && <div className="mt-5">{action}</div>}
    </div>
  );
}

export const discussionButtonClass = 'inline-flex min-h-11 sm:min-h-9 items-center justify-center rounded-lg border border-gray-300 bg-white px-3 py-1.5 text-sm font-medium text-gray-700 transition hover:bg-gray-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-500 focus-visible:ring-offset-1 disabled:cursor-not-allowed disabled:opacity-50';

export const discussionPrimaryButtonClass = 'inline-flex min-h-11 sm:min-h-9 items-center justify-center rounded-lg bg-blue-600 px-3 py-1.5 text-sm font-medium text-white transition hover:bg-blue-700 focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-500 focus-visible:ring-offset-1 disabled:cursor-not-allowed disabled:opacity-50';
