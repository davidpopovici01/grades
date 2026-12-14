import { useId } from 'react';

const QUICK_FILTERS = [
  ['all', 'All posts'],
  ['unread', 'Unread'],
  ['updated', 'Recently updated'],
  ['unanswered', 'Unanswered'],
  ['unresolved', 'Unresolved'],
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
  const set = (key, value) => onChange({ ...filters, [key]: value });
  const hasFilters = filters.search || filters.filter !== 'all' || filters.type || filters.categoryId || filters.from || filters.to || filters.sort !== 'activity';

  return (
    <section aria-label="Filter discussion posts" className="min-w-0 space-y-3 rounded-xl border border-gray-200 bg-white p-4 shadow-sm">
      <div>
        <label htmlFor={searchId} className="sr-only">Search discussions</label>
        <div className="relative">
          <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-gray-400" aria-hidden="true">⌕</span>
          <input
            id={searchId}
            type="search"
            value={filters.search}
            onChange={(event) => set('search', event.target.value)}
            placeholder="Search titles, posts, and replies…"
            className="min-h-11 w-full min-w-0 rounded-lg border border-gray-300 py-2 pl-9 pr-3 text-sm sm:min-h-9"
          />
        </div>
      </div>
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-1 xl:grid-cols-2">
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
      </div>
      <details className="group text-sm">
        <summary className="flex min-h-11 cursor-pointer items-center rounded-md py-1 font-medium text-gray-600 hover:text-gray-900 sm:min-h-9">Date range</summary>
        <div className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2">
          <label className="min-w-0 text-xs text-gray-600">From<input type="date" value={filters.from} onChange={(event) => set('from', event.target.value)} className="mt-1 min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-1.5 text-sm sm:min-h-9" /></label>
          <label className="min-w-0 text-xs text-gray-600">To<input type="date" value={filters.to} onChange={(event) => set('to', event.target.value)} className="mt-1 min-h-11 w-full min-w-0 rounded-lg border border-gray-300 px-2 py-1.5 text-sm sm:min-h-9" /></label>
        </div>
      </details>
      {hasFilters && (
        <button type="button" onClick={onClear} className="inline-flex min-h-11 items-center text-xs font-medium text-blue-700 hover:underline sm:min-h-9">Clear all filters</button>
      )}
    </section>
  );
}
