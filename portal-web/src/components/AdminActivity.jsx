import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { adminActivity, adminListCourses } from '../api';
import { useCourseSelection } from '../hooks/useCourseSelection';
import { AdminNav } from './AdminNav';
import { cardClass, cardPaddingClass, pageClass, textButtonClass } from '../ui';

const ONLINE_WINDOW_MS = 5 * 60 * 1000;
const REFRESH_MS = 30 * 1000;

const KIND_STYLES = {
  login: 'bg-green-50 text-green-700 border-green-200',
  login_failed: 'bg-red-50 text-red-700 border-red-200',
  submit: 'bg-blue-50 text-blue-700 border-blue-200',
  upload: 'bg-indigo-50 text-indigo-700 border-indigo-200',
  download: 'bg-gray-100 text-gray-600 border-gray-200',
  password_change: 'bg-amber-50 text-amber-700 border-amber-200',
};

const KIND_LABELS = {
  login: 'logged in',
  login_failed: 'failed login',
  submit: 'submitted',
  upload: 'staged file',
  download: 'downloaded',
  password_change: 'changed password',
};

function formatTime(iso) {
  const date = new Date(iso);
  const now = Date.now();
  const diff = now - date.getTime();
  if (diff < 60 * 1000) return 'just now';
  if (diff < 60 * 60 * 1000) return `${Math.floor(diff / 60000)} min ago`;
  if (diff < 24 * 60 * 60 * 1000) return date.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  return date.toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
}

function lastSeenLabel(acc) {
  if (!acc.lastSeenAt) return 'never';
  return formatTime(acc.lastSeenAt);
}

export function AdminActivity() {
  const [data, setData] = useState(null);
  const [courses, setCourses] = useState(null);
  const { selectedKey, setSelectedKey } = useCourseSelection(courses);
  const [now, setNow] = useState(() => Date.now());
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(true);
  const navigate = useNavigate();

  const load = useCallback(() => {
    return adminActivity(100)
      .then((d) => {
        setData(d);
        setNow(Date.now());
      })
      .catch((err) => {
        if (err.status === 401) {
          sessionStorage.removeItem('adminToken');
          navigate('/admin/login');
          return;
        }
        setError(err.message);
      })
      .finally(() => setLoading(false));
  }, [navigate]);

  useEffect(() => {
    if (!sessionStorage.getItem('adminToken')) {
      navigate('/admin/login');
      return;
    }
    load();
    const timer = setInterval(load, REFRESH_MS);
    return () => clearInterval(timer);
  }, [navigate, load]);

  useEffect(() => {
    adminListCourses()
      .then((d) => setCourses(d?.courses || []))
      .catch(() => {});
  }, []);

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50">
        <div className="text-gray-500">Loading...</div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50 px-4">
        <div className="text-center">
          <div className="text-red-600 mb-2">Failed to load activity</div>
          <div className="text-sm text-gray-500">{error}</div>
        </div>
      </div>
    );
  }

  const events = data?.events || [];
  const accounts = data?.accounts || [];
  const online = accounts.filter(
    (a) => a.lastSeenAt && now - new Date(a.lastSeenAt).getTime() < ONLINE_WINDOW_MS,
  );
  const byMostRecent = [...accounts].sort((a, b) => {
    if (!a.lastSeenAt && !b.lastSeenAt) return a.username.localeCompare(b.username);
    if (!a.lastSeenAt) return 1;
    if (!b.lastSeenAt) return -1;
    return new Date(b.lastSeenAt) - new Date(a.lastSeenAt);
  });

  return (
    <div className="min-h-screen bg-gray-50">
      <AdminNav courses={courses} selectedKey={selectedKey} onSelectCourse={setSelectedKey} />
      <main className={`${pageClass} space-y-6 py-6`}>
        {/* Online now */}
        <div className={`${cardClass} ${cardPaddingClass}`}>
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-semibold text-gray-800">Online now</h2>
            <button
              onClick={() => load()}
              className={textButtonClass}
            >
              Refresh
            </button>
          </div>
          {online.length === 0 ? (
            <div className="text-sm text-gray-500">No students active in the last 5 minutes.</div>
          ) : (
            <div className="flex flex-wrap gap-2">
              {online.map((a) => (
                <span
                  key={a.username}
                  className="inline-flex items-center gap-1.5 rounded-full border border-green-200 bg-green-50 px-3 py-1 text-sm text-green-800"
                >
                  <span className="h-2 w-2 rounded-full bg-green-500"></span>
                  {a.username}
                </span>
              ))}
            </div>
          )}
        </div>

        {/* Recent activity feed */}
        <div className={`${cardClass} overflow-hidden`}>
          <div className="border-b border-gray-100 px-4 py-4 sm:px-6">
            <h2 className="font-semibold text-gray-800">Recent activity</h2>
          </div>
          {events.length === 0 ? (
            <div className="px-4 py-12 text-center text-gray-500 sm:px-6">No activity recorded yet.</div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[44rem] text-sm">
                <tbody className="divide-y divide-gray-100">
                  {events.map((ev) => (
                    <tr key={ev.id}>
                      <td className="w-40 whitespace-nowrap px-4 py-2.5 text-gray-400 sm:px-6">
                        {formatTime(ev.createdAt)}
                      </td>
                      <td className="whitespace-nowrap px-4 py-2.5 font-medium text-gray-900 sm:px-6">{ev.username || '—'}</td>
                      <td className="whitespace-nowrap px-4 py-2.5 sm:px-6">
                        <span
                          className={`inline-flex items-center rounded border px-2 py-0.5 text-xs font-medium ${KIND_STYLES[ev.kind] || 'bg-gray-100 text-gray-700 border-gray-200'}`}
                        >
                          {KIND_LABELS[ev.kind] || ev.kind}
                        </span>
                      </td>
                      <td className="min-w-64 px-4 py-2.5 text-gray-600 sm:px-6">{ev.detail}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        {/* Last seen per student */}
        <div className={`${cardClass} overflow-hidden`}>
          <div className="border-b border-gray-100 px-4 py-4 sm:px-6">
            <h2 className="font-semibold text-gray-800">Last seen</h2>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[24rem] text-sm">
              <tbody className="divide-y divide-gray-100">
                {byMostRecent.map((a) => (
                  <tr key={a.username}>
                    <td className="px-4 py-2.5 font-medium text-gray-900 sm:px-6">{a.username}</td>
                    <td className="whitespace-nowrap px-4 py-2.5 text-right sm:px-6">
                      {a.lastSeenAt ? (
                        <span className="text-gray-500">{lastSeenLabel(a)}</span>
                      ) : (
                        <span className="inline-flex items-center rounded border border-red-200 bg-red-50 px-2 py-0.5 text-xs font-medium text-red-700">
                          never
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </main>
    </div>
  );
}
