import { useCallback, useEffect, useMemo, useState } from 'react';
import { downloadAdminDiscussionStats, getAdminDiscussionStats, getDiscussionCategories, getMyDiscussionStats } from '../api';
import { discussionError, formatDiscussionDate } from '../discussionFormat';
import { DiscussionError, DiscussionLoading, discussionPrimaryButtonClass } from './DiscussionUI';

const METRICS = [
  ['questions', 'Questions'], ['statements', 'Discussions'], ['answers', 'Answers'], ['comments', 'Comments'],
  ['acceptedAnswers', 'Accepted answers'], ['endorsements', 'Teacher endorsements'], ['helpfulVotes', 'Helpful votes cast'],
  ['helpfulReceived', 'Helpful votes received'], ['pollVotes', 'Poll votes'], ['reads', 'Threads read'],
];

const COLUMNS = [
  ['name', 'Student'], ['questions', 'Questions'], ['statements', 'Discussions'], ['answers', 'Answers'],
  ['comments', 'Comments'], ['acceptedAnswers', 'Accepted'], ['endorsements', 'Endorsed'], ['helpfulVotes', 'Helpful'],
  ['pollVotes', 'Poll votes'], ['threadsRead', 'Read'], ['lastActiveAt', 'Last active'],
];

const ALL_TIME_METRICS = [
  ['karma', 'Karma (all time)'], ['level', 'Level (all time)'], ['title', 'Title (all time)'], ['rank', 'Rank (all time)'],
  ['earned', 'Earned (all time)'], ['lost', 'Lost (all time)'], ['net', 'Net before minimum (all time)'],
  ['pointsToNextLevel', 'Points to next level (all time)'], ['downvotesReceived', 'Downvotes received (all time)'],
];

const hasField = (container, key) => Object.prototype.hasOwnProperty.call(container || {}, key);

function valueFrom(container, key) {
  const aliases = { threadsRead: 'reads', lastActiveAt: 'lastActivityAt' };
  return Number(container?.[key] ?? container?.[aliases[key]] ?? container?.[`${key}Count`] ?? 0);
}

function durationMinutes(value) {
  const minutes = Number(value || 0);
  if (!minutes) return '—';
  if (minutes < 60) return `${Math.round(minutes)} min`;
  if (minutes < 1440) return `${(minutes / 60).toFixed(1)} hr`;
  return `${(minutes / 1440).toFixed(1)} days`;
}

function SummaryCards({ stats, admin }) {
  const totals = stats.totals || stats.summary || stats;
  const metrics = admin
    ? [['questions', 'Questions'], ['statements', 'Discussions'], ['answers', 'Answers'], ['comments', 'Comments'], ['acceptedAnswers', 'Accepted answers'], ['endorsements', 'Endorsements'], ['helpfulVotes', 'Helpful votes'], ['pollVotes', 'Poll votes'], ['pollParticipants', 'Poll participants'], ['reads', 'Reads'], ['activeStudents', 'Active students'], ['nonparticipants', 'Nonparticipants']]
    : METRICS;
  return (
    <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">
      {metrics.map(([key, label]) => (
        <div key={key} className="rounded-xl border border-gray-200 bg-white p-4 shadow-sm">
          <dt className="text-xs font-medium text-gray-500">{label}</dt>
          <dd className="mt-1 text-2xl font-bold text-gray-900">{key === 'nonparticipants' && Array.isArray(totals.nonparticipants) ? totals.nonparticipants.length : valueFrom(totals, key).toLocaleString()}</dd>
        </div>
      ))}
    </dl>
  );
}

function AllTimeKarma({ stats }) {
  const metrics = ALL_TIME_METRICS.filter(([key]) => hasField(stats, key));
  if (metrics.length === 0) return null;
  return (
    <section aria-labelledby="all-time-karma-heading">
      <h3 id="all-time-karma-heading" className="mb-3 text-sm font-semibold text-gray-900">All-time karma</h3>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">
        {metrics.map(([key, label]) => (
          <div key={key} className="rounded-xl border border-gray-200 bg-white p-4 shadow-sm">
            <dt className="text-xs font-medium text-gray-500">{label}</dt>
            <dd className="mt-1 break-words text-xl font-bold text-gray-900">{key === 'title' ? stats.title : valueFrom(stats, key).toLocaleString()}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function ActivityBars({ title, rows, labelKey, valueKey = 'count' }) {
  if (!Array.isArray(rows) || rows.length === 0) return null;
  const maximum = Math.max(...rows.map((row) => Number(row[valueKey] || 0)), 1);
  return (
    <section className="rounded-xl border border-gray-200 bg-white p-5 shadow-sm">
      <h3 className="font-semibold text-gray-900">{title}</h3>
      <div className="mt-4 space-y-3">
        {rows.map((row, index) => {
          const value = Number(row[valueKey] || 0);
          const label = row[labelKey] || row.name || row.date || 'Unknown';
          return <div key={row.id || label || index} className="grid grid-cols-[minmax(80px,130px)_1fr_40px] items-center gap-3 text-xs"><span className="truncate text-gray-600" title={label}>{label}</span><div className="h-3 overflow-hidden rounded-full bg-gray-100"><div className="h-full rounded-full bg-blue-500" style={{ width: `${(value / maximum) * 100}%` }} /></div><span className="text-right font-medium text-gray-700">{value}</span></div>;
        })}
      </div>
    </section>
  );
}

export function DiscussionStats({ course, admin = false, onClose }) {
  const [stats, setStats] = useState(null);
  const [categories, setCategories] = useState([]);
  const [filters, setFilters] = useState({ from: '', to: '', categoryId: '' });
  const [error, setError] = useState('');
  const [sort, setSort] = useState({ key: 'name', direction: 'asc' });
  const [studentSearch, setStudentSearch] = useState('');
  const [participation, setParticipation] = useState('all');
  const [exporting, setExporting] = useState(false);

  const load = useCallback(() => {
    setError('');
    const request = admin ? getAdminDiscussionStats(course, filters) : getMyDiscussionStats(course);
    return request.then(setStats).catch((err) => setError(discussionError(err, 'Could not load discussion statistics.')));
  }, [course, admin, filters]);

  useEffect(() => { Promise.resolve().then(load); }, [load]);
  useEffect(() => {
    if (admin) getDiscussionCategories(course, true).then(setCategories).catch(() => setCategories([]));
  }, [course, admin]);

  const students = useMemo(() => stats?.students || stats?.perStudent || stats?.participation || [], [stats]);
  const columns = useMemo(() => {
    const allTimeColumns = ALL_TIME_METRICS.filter(([key]) => students.some((student) => hasField(student, key)));
    return [COLUMNS[0], ...allTimeColumns, ...COLUMNS.slice(1)];
  }, [students]);
  const visibleStudents = useMemo(() => {
    const query = studentSearch.trim().toLowerCase();
    return students.filter((student) => {
      const name = student.name || student.displayName || student.username || '';
      if (query && !name.toLowerCase().includes(query)) return false;
      const contributions = Number(student.contributions ?? ['questions', 'statements', 'answers', 'comments'].reduce((sum, key) => sum + valueFrom(student, key), 0));
      const engagement = contributions + valueFrom(student, 'helpfulVotes') + valueFrom(student, 'meTooVotes') + valueFrom(student, 'pollVotes');
      if (participation === 'active') return engagement > 0;
      if (participation === 'none') return engagement === 0;
      return true;
    }).sort((a, b) => {
      const aValue = sort.key === 'name' ? a.name || a.displayName || a.username || '' : a[sort.key];
      const bValue = sort.key === 'name' ? b.name || b.displayName || b.username || '' : b[sort.key];
      const comparison = typeof aValue === 'string' ? aValue.localeCompare(bValue) : Number(aValue || 0) - Number(bValue || 0);
      return sort.direction === 'asc' ? comparison : -comparison;
    });
  }, [students, studentSearch, participation, sort]);

  const changeSort = (key) => setSort((current) => ({ key, direction: current.key === key && current.direction === 'asc' ? 'desc' : 'asc' }));
  const exportCSV = async () => {
    setExporting(true);
    setError('');
    try { await downloadAdminDiscussionStats(course, { ...filters, sort: sort.key, order: sort.direction }); }
    catch (err) { setError(discussionError(err, 'Could not export statistics.')); }
    finally { setExporting(false); }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h2 className="text-xl font-bold text-gray-900">{admin ? 'Discussion participation' : 'My discussion activity'}</h2>
        {admin ? <button type="button" onClick={exportCSV} disabled={exporting || !stats} className={discussionPrimaryButtonClass}>{exporting ? 'Exporting…' : 'Export CSV'}</button> : onClose && <button type="button" onClick={onClose} className="self-start text-sm font-medium text-gray-600 hover:underline">Close activity</button>}
      </div>

      {admin && <section className="flex flex-wrap items-end gap-3 rounded-xl border border-gray-200 bg-white p-4 shadow-sm" aria-label="Statistics filters">
        <label className="text-xs font-medium text-gray-600">From<input type="date" value={filters.from} onChange={(event) => setFilters({ ...filters, from: event.target.value })} className="mt-1 block rounded-lg border border-gray-300 px-3 py-2 text-sm font-normal" /></label>
        <label className="text-xs font-medium text-gray-600">To<input type="date" value={filters.to} onChange={(event) => setFilters({ ...filters, to: event.target.value })} className="mt-1 block rounded-lg border border-gray-300 px-3 py-2 text-sm font-normal" /></label>
        <label className="text-xs font-medium text-gray-600">Category<select value={filters.categoryId} onChange={(event) => setFilters({ ...filters, categoryId: event.target.value })} className="mt-1 block rounded-lg border border-gray-300 px-3 py-2 text-sm font-normal"><option value="">All categories</option>{categories.map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}</select></label>
        <button type="button" onClick={() => setFilters({ from: '', to: '', categoryId: '' })} className="px-2 py-2 text-sm font-medium text-blue-700 hover:underline">Reset</button>
      </section>}

      {error && <DiscussionError error={error} onRetry={load} />}
      {!stats && !error ? <DiscussionLoading label="Calculating activity…" /> : stats && <>
        <SummaryCards stats={stats} admin={admin} />
        {!admin && <AllTimeKarma stats={stats} />}
        {admin && <dl className="grid gap-3 sm:grid-cols-3">
          {[['Average first response', durationMinutes(Number(stats.summary?.averageFirstResponseSeconds || 0) / 60)], ['Average resolution time', durationMinutes(Number(stats.summary?.averageResolutionSeconds || 0) / 60)], ['Average unresolved age', durationMinutes(Number(stats.summary?.averageUnresolvedAgeSeconds || 0) / 60)]].map(([label, value]) => <div key={label} className="rounded-xl border border-gray-200 bg-white p-4"><dt className="text-xs text-gray-500">{label}</dt><dd className="mt-1 text-xl font-semibold text-gray-900">{value}</dd></div>) }
        </dl>}
        <div className="grid gap-4 lg:grid-cols-2"><ActivityBars title="Activity by date" rows={stats.activityByDate || stats.byDate} labelKey="date" /><ActivityBars title="Activity by category" rows={stats.activityByCategory || stats.byCategory} labelKey="categoryName" /></div>

        {admin && <section className="overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm">
          <div className="flex flex-col gap-3 border-b border-gray-200 p-4 sm:flex-row sm:items-end sm:justify-between">
            <h3 className="font-semibold text-gray-900">Per-student activity</h3>
            <div className="flex flex-wrap gap-2"><label className="sr-only" htmlFor="student-stats-search">Search students</label><input id="student-stats-search" type="search" value={studentSearch} onChange={(event) => setStudentSearch(event.target.value)} placeholder="Find a student…" className="rounded-lg border border-gray-300 px-3 py-2 text-sm" /><label className="sr-only" htmlFor="student-participation">Filter participation</label><select id="student-participation" value={participation} onChange={(event) => setParticipation(event.target.value)} className="rounded-lg border border-gray-300 px-3 py-2 text-sm"><option value="all">Everyone</option><option value="active">Participants</option><option value="none">Nonparticipants</option></select></div>
          </div>
          <div className="overflow-x-auto"><table className="min-w-full divide-y divide-gray-200 text-sm"><thead className="bg-gray-50"><tr>{columns.map(([key, label]) => <th key={key} scope="col" aria-sort={sort.key === key ? sort.direction === 'asc' ? 'ascending' : 'descending' : 'none'} className="whitespace-nowrap px-3 py-3 text-left text-xs font-semibold text-gray-600"><button type="button" onClick={() => changeSort(key)} className="inline-flex items-center gap-1 rounded hover:text-blue-700">{label}<span aria-hidden="true">{sort.key === key ? sort.direction === 'asc' ? '↑' : '↓' : '↕'}</span></button></th>)}</tr></thead><tbody className="divide-y divide-gray-100">{visibleStudents.map((student) => <tr key={student.studentId || student.id || student.username} className="hover:bg-gray-50">{columns.map(([key]) => <td key={key} className={`whitespace-nowrap px-3 py-3 ${key === 'name' ? 'font-medium text-gray-900' : 'text-gray-600'}`}>{key === 'name' ? student.name || student.displayName || student.username : key === 'title' ? student.title : key === 'lastActiveAt' ? student.lastActiveAt ? formatDiscussionDate(student.lastActiveAt) : 'Never' : valueFrom(student, key).toLocaleString()}</td>)}</tr>)}</tbody></table></div>
          {visibleStudents.length === 0 && <p className="p-8 text-center text-sm text-gray-500">No students match these filters.</p>}
          <div className="border-t border-gray-100 px-4 py-3 text-xs text-gray-500">Showing {visibleStudents.length} of {students.length} students</div>
        </section>}
      </>}
    </div>
  );
}
