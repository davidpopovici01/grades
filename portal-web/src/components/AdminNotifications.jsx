import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { getAdminNotifications, markAdminNotificationRead, markAllAdminNotificationsRead } from '../api';
import { discussionError, formatRelativeDate } from '../discussionFormat';

export function AdminNotifications({ onSelectCourse }) {
  const [notifications, setNotifications] = useState([]);
  const [unread, setUnread] = useState(0);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [pending, setPending] = useState(null);
  const containerRef = useRef(null);
  const buttonRef = useRef(null);
  const panelRef = useRef(null);
  const requestVersion = useRef(0);
  const mutationVersion = useRef(0);
  const mutationPending = useRef(0);
  const navigate = useNavigate();

  const load = useCallback(async (showLoading = false) => {
    const request = ++requestVersion.current;
    const mutation = mutationVersion.current;
    if (showLoading) {
      setLoading(true);
      setError('');
    }
    try {
      const result = await getAdminNotifications();
      if (request !== requestVersion.current || mutation !== mutationVersion.current || mutationPending.current > 0) return;
      setNotifications(result.notifications);
      setUnread(result.unreadCount);
      setError('');
    } catch (err) {
      if (request !== requestVersion.current || mutation !== mutationVersion.current || mutationPending.current > 0) return;
      setError(discussionError(err, 'Could not load notifications.'));
    } finally {
      if (request === requestVersion.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    Promise.resolve().then(load);
    const interval = window.setInterval(() => load(), 30000);
    const refreshAfterOpen = () => load();
    window.addEventListener('admin-discussion:opened', refreshAfterOpen);
    return () => {
      window.clearInterval(interval);
      window.removeEventListener('admin-discussion:opened', refreshAfterOpen);
    };
  }, [load]);

  useEffect(() => {
    if (!open) return undefined;
    panelRef.current?.focus();

    const handleMouseDown = (event) => {
      if (!containerRef.current?.contains(event.target)) setOpen(false);
    };
    const handleKeyDown = (event) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        setOpen(false);
        buttonRef.current?.focus();
        return;
      }
      if (event.key !== 'Tab') return;
      const panel = panelRef.current;
      const focusable = Array.from(panel?.querySelectorAll('button:not([disabled])') || []);
      if (focusable.length === 0) {
        event.preventDefault();
        return;
      }
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && (document.activeElement === first || document.activeElement === panel)) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && (document.activeElement === last || document.activeElement === panel)) {
        event.preventDefault();
        first.focus();
      }
    };

    document.addEventListener('mousedown', handleMouseDown);
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handleMouseDown);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  const toggle = () => {
    if (!open) load(true);
    setOpen((value) => !value);
  };

  const markRead = async (notification) => {
    if (notification.readAt) return;
    mutationVersion.current += 1;
    mutationPending.current += 1;
    setPending(notification.id);
    try {
      const result = await markAdminNotificationRead(notification.id);
      mutationVersion.current += 1;
      const readAt = new Date().toISOString();
      setNotifications((current) => current.map((item) => item.id === notification.id ? { ...item, readAt } : item));
      setUnread(Number(result?.unreadCount ?? 0));
      setError('');
      window.dispatchEvent(new CustomEvent('admin-notifications:changed'));
    } catch (err) {
      setError(discussionError(err, 'Could not mark notification read.'));
    } finally {
      mutationPending.current -= 1;
      setPending(null);
    }
  };

  const openThread = async (notification) => {
    if (!notification.threadId || pending !== null) return;
    await markRead(notification);
    setOpen(false);
    if (notification.courseYearId !== undefined && notification.termId !== undefined) {
      onSelectCourse?.(`${notification.courseYearId}-${notification.termId}`);
    }
    navigate(`/admin/discussion/${encodeURIComponent(notification.threadId)}`);
  };

  const readOne = async (notification) => {
    await markRead(notification);
    panelRef.current?.focus();
  };

  const readAll = async () => {
    if (pending !== null) return;
    mutationVersion.current += 1;
    mutationPending.current += 1;
    setPending('all');
    let completed = false;
    try {
      await markAllAdminNotificationsRead();
      mutationVersion.current += 1;
      completed = true;
      setError('');
      window.dispatchEvent(new CustomEvent('admin-notifications:changed'));
    } catch (err) {
      setError(discussionError(err, 'Could not mark notifications read.'));
    } finally {
      mutationPending.current -= 1;
      setPending(null);
      panelRef.current?.focus();
    }
    if (completed) await load();
  };

  return (
    <div ref={containerRef} className="relative">
      <button
        ref={buttonRef}
        type="button"
        onClick={toggle}
        className="relative inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-lg text-gray-600 transition hover:bg-gray-100 hover:text-gray-900 sm:h-9 sm:w-9"
        aria-label={`Question notifications${unread ? `, ${unread} unread` : ''}`}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-controls="admin-notifications-panel"
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" className="h-5 w-5" aria-hidden="true"><path strokeLinecap="round" strokeLinejoin="round" d="M15 17h5l-1.4-1.4A2 2 0 0 1 18 14.2V11a6 6 0 0 0-12 0v3.2a2 2 0 0 1-.6 1.4L4 17h5m6 0v1a3 3 0 0 1-6 0v-1m6 0H9" /></svg>
        {unread > 0 && <span className="absolute -right-1 -top-1 min-w-5 rounded-full bg-red-600 px-1 py-0.5 text-center text-[10px] font-bold leading-4 text-white" aria-hidden="true">{unread > 99 ? '99+' : unread}</span>}
      </button>
      {open && (
        <section
          ref={panelRef}
          id="admin-notifications-panel"
          role="dialog"
          aria-labelledby="admin-notifications-title"
          tabIndex={-1}
          className="absolute right-0 z-40 mt-2 w-[min(380px,calc(100vw-2rem))] overflow-hidden rounded-xl border border-gray-200 bg-white shadow-xl focus:outline-none"
        >
          <header className="flex items-center justify-between gap-2 border-b border-gray-100 px-4 py-3">
            <h2 id="admin-notifications-title" className="font-semibold text-gray-900">Notifications</h2>
            <div className="flex items-center gap-2">
              {unread > 0 && <button type="button" onClick={readAll} disabled={pending !== null} className="min-h-9 text-xs font-medium text-blue-700 hover:underline disabled:cursor-not-allowed disabled:opacity-50">{pending === 'all' ? 'Marking…' : 'Mark all read'}</button>}
              <button type="button" onClick={() => { setOpen(false); buttonRef.current?.focus(); }} className="inline-flex h-9 w-9 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 hover:text-gray-900" aria-label="Close notifications">
                <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.8" className="h-4 w-4" aria-hidden="true"><path strokeLinecap="round" d="m5 5 10 10M15 5 5 15" /></svg>
              </button>
            </div>
          </header>
          <div className="max-h-[65vh] overflow-y-auto overscroll-contain">
            {error && <div className="border-b border-red-100 bg-red-50 px-4 py-3 text-sm text-red-700" role="alert"><p>{error}</p><button type="button" onClick={() => load(true)} className="mt-1 min-h-9 font-medium text-red-800 hover:underline">Try again</button></div>}
            {loading && <p className="p-6 text-center text-sm text-gray-500" role="status">Loading notifications…</p>}
            {!loading && !error && notifications.length === 0 && <p className="p-8 text-center text-sm text-gray-500">No notifications.</p>}
            {!loading && notifications.length > 0 && <ul className="divide-y divide-gray-100">{notifications.map((notification) => {
              const isUnread = !notification.readAt;
              return (
                <li key={notification.id} className={`flex items-start ${isUnread ? 'bg-red-50/60' : ''}`}>
                  <button type="button" onClick={() => openThread(notification)} disabled={pending !== null} className="min-w-0 flex-1 px-4 py-3 text-left hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-60">
                    <span className="flex items-start gap-3">
                      <span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${isUnread ? 'bg-red-600' : 'bg-transparent'}`} aria-hidden="true" />
                      <span className="min-w-0 flex-1">
                        <span className="block break-words text-xs font-medium text-blue-700">{notification.courseName || 'Course'} · {notification.authorName || 'Student'}{notification.anonymous && <span className="text-violet-700"> · Anonymous to classmates</span>}</span>
                        <span className={`mt-0.5 block break-words text-sm text-gray-800 ${isUnread ? 'font-medium' : ''}`}>{notification.title || notification.threadTitle || 'New question'}</span>
                        <time className="mt-1 block text-xs text-gray-400" dateTime={notification.createdAt}>{formatRelativeDate(notification.createdAt)}</time>
                      </span>
                    </span>
                  </button>
                  {isUnread && <button type="button" onClick={() => readOne(notification)} disabled={pending !== null} className="mr-2 mt-2 min-h-9 shrink-0 rounded-md px-2 text-xs font-medium text-blue-700 hover:bg-blue-100 hover:underline disabled:cursor-not-allowed disabled:opacity-50">{pending === notification.id ? 'Marking…' : 'Mark read'}</button>}
                </li>
              );
            })}</ul>}
          </div>
        </section>
      )}
    </div>
  );
}
