import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { getDiscussionNotificationCount, getDiscussionNotifications, markAllDiscussionNotificationsRead, markDiscussionNotificationRead } from '../api';
import { discussionError, formatRelativeDate } from '../discussionFormat';

const EVENT_LABELS = {
  reply: 'New reply', answer: 'New answer', comment: 'New comment', accepted: 'Answer accepted',
  answer_accepted: 'Answer accepted', answer_reopened: 'Question reopened', endorsement: 'Teacher endorsement',
  endorsed: 'Teacher endorsement', announcement: 'Class announcement', poll_deadline: 'Poll closing soon',
};

export function DiscussionNotifications({ onSelectCourse }) {
  const [unread, setUnread] = useState(0);
  const [open, setOpen] = useState(false);
  const [data, setData] = useState({ notifications: [], nextCursor: '' });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const containerRef = useRef(null);
  const navigate = useNavigate();

  const refreshCount = useCallback(() => getDiscussionNotificationCount().then(setUnread).catch(() => {}), []);

  useEffect(() => {
    Promise.resolve().then(refreshCount);
    const interval = window.setInterval(refreshCount, 30000);
    return () => window.clearInterval(interval);
  }, [refreshCount]);

  useEffect(() => {
    if (!open) return undefined;
    const close = (event) => {
      if (event.key === 'Escape' || (event.type === 'mousedown' && !containerRef.current?.contains(event.target))) setOpen(false);
    };
    document.addEventListener('mousedown', close);
    document.addEventListener('keydown', close);
    return () => {
      document.removeEventListener('mousedown', close);
      document.removeEventListener('keydown', close);
    };
  }, [open]);

  const loadNotifications = () => {
    setLoading(true);
    setError('');
    getDiscussionNotifications({ limit: 20 })
      .then((result) => {
        setData(result);
        if (result.unreadCount) setUnread(result.unreadCount);
      })
      .catch((err) => setError(discussionError(err, 'Notifications could not be loaded.')))
      .finally(() => setLoading(false));
  };

  const toggle = () => {
    if (!open) {
      loadNotifications();
      refreshCount();
    }
    setOpen((value) => !value);
  };

  const openThread = async (notification) => {
    if (!notification.threadId) return;
    if (!notification.readAt && !notification.read) {
      try {
        await markDiscussionNotificationRead(notification.id);
        setUnread((count) => Math.max(0, count - 1));
      } catch { /* Navigation still works if read state cannot be updated. */ }
    }
    setOpen(false);
    if (notification.courseYearId !== undefined && notification.termId !== undefined) {
      onSelectCourse?.(`${notification.courseYearId}-${notification.termId}`);
    }
    navigate(`/discussion/${notification.threadId}`);
  };

  const readAll = async () => {
    try {
      await markAllDiscussionNotificationsRead();
      setUnread(0);
      setData((current) => ({ ...current, notifications: current.notifications.map((item) => ({ ...item, read: true, readAt: item.readAt || new Date().toISOString() })) }));
    } catch (err) { setError(discussionError(err)); }
  };

  return (
    <div ref={containerRef} className="relative">
      <button type="button" onClick={toggle} className="relative rounded-lg p-2 text-gray-600 transition hover:bg-gray-100 hover:text-gray-900" aria-label={`Discussion notifications${unread ? `, ${unread} unread` : ''}`} aria-expanded={open} aria-haspopup="dialog">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" className="h-5 w-5" aria-hidden="true"><path strokeLinecap="round" strokeLinejoin="round" d="M15 17h5l-1.4-1.4A2 2 0 0 1 18 14.2V11a6 6 0 0 0-12 0v3.2a2 2 0 0 1-.6 1.4L4 17h5m6 0v1a3 3 0 0 1-6 0v-1m6 0H9" /></svg>
        {unread > 0 && <span className="absolute -right-1 -top-1 min-w-5 rounded-full bg-blue-600 px-1 py-0.5 text-center text-[10px] font-bold leading-4 text-white">{unread > 99 ? '99+' : unread}</span>}
      </button>
      {open && (
        <section role="dialog" aria-label="Discussion notifications" className="absolute right-0 z-40 mt-2 w-[min(92vw,380px)] overflow-hidden rounded-xl border border-gray-200 bg-white shadow-xl">
          <header className="flex items-center justify-between border-b border-gray-100 px-4 py-3"><div><h2 className="font-semibold text-gray-900">Notifications</h2><p className="text-xs text-gray-500">Replies, recognition, and class updates</p></div>{unread > 0 && <button type="button" onClick={readAll} className="text-xs font-medium text-blue-700 hover:underline">Mark all read</button>}</header>
          <div className="max-h-[65vh] overflow-y-auto">
            {error && <p className="p-4 text-sm text-red-600" role="alert">{error}</p>}
            {loading && <p className="p-6 text-center text-sm text-gray-500" role="status">Loading notifications…</p>}
            {!loading && !error && data.notifications.length === 0 && <div className="p-8 text-center"><p className="text-sm font-medium text-gray-700">You’re all caught up</p><p className="mt-1 text-xs text-gray-500">New discussion activity will appear here.</p></div>}
            {!loading && <ul className="divide-y divide-gray-100">{data.notifications.map((notification) => {
              const isUnread = !notification.readAt && !notification.read;
              return <li key={notification.id}><button type="button" onClick={() => openThread(notification)} className={`w-full px-4 py-3 text-left hover:bg-gray-50 ${isUnread ? 'bg-blue-50/60' : ''}`}><div className="flex items-start gap-3"><span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${isUnread ? 'bg-blue-600' : 'bg-transparent'}`} aria-hidden="true" /><div className="min-w-0 flex-1"><p className="text-xs font-semibold text-blue-700">{EVENT_LABELS[notification.type || notification.eventType] || 'Discussion update'}</p><p className={`mt-0.5 text-sm text-gray-800 ${isUnread ? 'font-medium' : ''}`}>{notification.title || notification.threadTitle || notification.message || 'Open the discussion to read the update.'}</p>{notification.snippet && <p className="mt-1 line-clamp-2 text-xs text-gray-500">{notification.snippet}</p>}<p className="mt-1 text-xs text-gray-400">{formatRelativeDate(notification.createdAt)}</p></div></div></button></li>;
            })}</ul>}
          </div>
        </section>
      )}
    </div>
  );
}
