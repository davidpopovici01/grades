import { useId, useState } from 'react';

const QUICK_FILTERS = [
  ['all', 'All posts'],
  ['unread', 'Unread'],
  ['updated', 'Recently updated'],
  ['unanswered', 'No answers'],
  ['unresolved', 'No accepted answer'],
  ['endorsed', 'Teacher endorsed'],
  ['following', 'Following'],
  ['bookmarked', 'Bookmarked'],
  ['mine', 'My posts'],
  ['staff', 'Teacher posts'],
  ['private', 'Private to teacher'],
];

const ADMIN_FILTERS = [
  ['pending', 'Pending approval'],
  ['aging', 'Aging questions'],
  ['hidden', 'Hidden'],
  ['deleted', 'Deleted'],
];

export function DiscussionFilters({ filters, categories, admin, onChange, onClear }) {
  const searchId = useId();
  const panelId = useId();
  const [showFilters, setShowFilters] = useState(false);
  const set = (key, value) => onChange({ ...filters, [key]: value });
  const activeCount = [
    filters.filter !== 'all',
    Boolean(filters.type),
    Boolean(filters.categoryId),
    Boolean(filters.from || filters.to),
    filters.sort !== 'activity',
  ].filter(Boolean).length;
  const hasFilters = activeCount > 0 || Boolean(filters.search);
  const selectedFilter = [...QUICK_FILTERS, ...ADMIN_FILTERS].find(([value]) => value === filters.filter)?.[1];
  const activeLabels = [
    filters.search && 'Search',
    filters.filter !== 'all' && selectedFilter,
    filters.categoryId && categories.find((category) => String(category.id) === String(filters.categoryId))?.name,
    filters.type && ({ question: 'Questions', statement: 'Discussions', announcement: 'Announcements', poll: 'Polls' })[filters.type],
    (filters.from || filters.to) && 'Date range',
    filters.sort !== 'activity' && 'Newest posts',
  ].filter(Boolean);
  const quickButtonClass = (active) => `inline-flex min-h-11 items-center justify-center rounded-md border px-3 py-1.5 text-xs font-medium sm:min-h-9 ${active ? 'border-blue-300 bg-blue-50 text-blue-700' : 'border-gray-200 bg-white text-gray-600 hover:bg-gray-50'}`;

  return (
    <section aria-label="Filter discussion posts" className="min-w-0 shrink-0 rounded-xl border border-gray-200 bg-white shadow-sm">
      <div className="flex gap-2 p-3">
        <div className="min-w-0 flex-1">
          <label htmlFor={searchId} className="sr-only">Search discussions</label>
          <div className="relative">
            <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-gray-400" aria-hidden="true">⌕</span>
            <input
              id={searchId}
              type="search"
              value={filters.search}
              onChange={(event) => set('search', event.target.value)}
              placeholder="Search posts"
              className="min-h-11 w-full min-w-0 rounded-lg border border-gray-300 py-2 pl-9 pr-3 text-sm sm:min-h-9"
            />
          </div>
        </div>
        <button
          type="button"
          onClick={() => setShowFilters((value) => !value)}
          className={`inline-flex min-h-11 shrink-0 items-center justify-center gap-2 rounded-lg border px-3 py-1.5 text-sm font-medium sm:min-h-9 ${showFilters || activeCount ? 'border-blue-300 bg-blue-50 text-blue-700' : 'border-gray-300 bg-white text-gray-700 hover:bg-gray-50'}`}
          aria-expanded={showFilters}
          aria-controls={panelId}
        >
          <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" className="h-4 w-4" aria-hidden="true"><path strokeLinecap="round" d="M3 5h14M5 10h10M8 15h4" /></svg>
          Filters{activeCount > 0 ? ` (${activeCount})` : ''}
        </button>
      </div>
      <div className="flex flex-wrap gap-2 px-3 pb-3">
        {['all', 'unread', 'unresolved'].map((value) => {
          const labels = { all: 'All posts', unread: 'Unread', unresolved: 'No accepted answer' };
          return <button key={value} type="button" onClick={() => set('filter', value)} aria-pressed={filters.filter === value} className={quickButtonClass(filters.filter === value)}>{labels[value]}</button>;
        })}
      </div>
      {hasFilters && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-gray-100 px-3 py-2 text-xs">
          <span className="min-w-0 break-words text-gray-500">{activeLabels.join(' · ')}</span>
          <button type="button" onClick={onClear} className="inline-flex min-h-11 items-center font-medium text-blue-700 hover:underline sm:min-h-9">Clear</button>
        </div>
      )}
      {showFilters && (
        <div id={panelId} className="border-t border-gray-100 p-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="min-w-0 text-xs font-medium text-gray-600">
              <span className="mb-1 block">View</span>
              <select value={filters.filter} onChange={(event) => set('filter', event.target.value)} className="min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-2 text-sm font-normal text-gray-800 sm:min-h-9">
                {QUICK_FILTERS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                {admin && ADMIN_FILTERS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
            <label className="min-w-0 text-xs font-medium text-gray-600">
              <span className="mb-1 block">Category</span>
              <select value={filters.categoryId} onChange={(event) => set('categoryId', event.target.value)} className="min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-2 text-sm font-normal text-gray-800 sm:min-h-9">
                <option value="">All categories</option>
                {categories.filter((category) => category.active !== false).map((category) => (
                  <option key={category.id} value={category.id}>{category.name}</option>
                ))}
              </select>
            </label>
            <label className="min-w-0 text-xs font-medium text-gray-600">
              <span className="mb-1 block">Post type</span>
              <select value={filters.type} onChange={(event) => set('type', event.target.value)} className="min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-2 text-sm font-normal text-gray-800 sm:min-h-9">
                <option value="">All types</option>
                <option value="question">Questions</option>
                <option value="statement">Discussions</option>
                <option value="announcement">Announcements</option>
                <option value="poll">Polls</option>
              </select>
            </label>
            <label className="min-w-0 text-xs font-medium text-gray-600">
              <span className="mb-1 block">Sort by</span>
              <select value={filters.sort} onChange={(event) => set('sort', event.target.value)} className="min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-2 text-sm font-normal text-gray-800 sm:min-h-9">
                <option value="activity">Newest activity</option>
                <option value="newest">Newest posts</option>
              </select>
            </label>
            <label className="min-w-0 text-xs font-medium text-gray-600">From<input type="date" value={filters.from} onChange={(event) => set('from', event.target.value)} className="mt-1 min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-1.5 text-sm font-normal sm:min-h-9" /></label>
            <label className="min-w-0 text-xs font-medium text-gray-600">To<input type="date" value={filters.to} onChange={(event) => set('to', event.target.value)} className="mt-1 min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-1.5 text-sm font-normal sm:min-h-9" /></label>
          </div>
        </div>
      )}
    </section>
  );
}
