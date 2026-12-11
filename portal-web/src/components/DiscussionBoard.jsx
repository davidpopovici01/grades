import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { createDiscussion, getDiscussionCategories, getDiscussions, updateDiscussion, uploadDiscussionAttachments } from '../api';
import { discussionError } from '../discussionFormat';
import { DiscussionComposer } from './DiscussionComposer';
import { DiscussionEmpty, DiscussionError, discussionPrimaryButtonClass } from './DiscussionUI';
import { DiscussionFilters } from './DiscussionFilters';
import { DiscussionList } from './DiscussionList';
import { DiscussionStats } from './DiscussionStats';
import { DiscussionThread } from './DiscussionThread';
import { DiscussionCourseSettings } from './DiscussionCourseSettings';

const INITIAL_FILTERS = { search: '', filter: 'all', type: '', categoryId: '', sort: 'activity', from: '', to: '' };

export function DiscussionBoard({ course, admin = false, readOnly = false, accountId = 'account' }) {
  const { threadId } = useParams();
  const navigate = useNavigate();
  const [filters, setFilters] = useState(INITIAL_FILTERS);
  const [feed, setFeed] = useState({ threads: [], nextCursor: '', total: 0 });
  const [categories, setCategories] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [composer, setComposer] = useState(null);
  const [cursor, setCursor] = useState('');
  const [cursorHistory, setCursorHistory] = useState([]);
  const [showStats, setShowStats] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [refreshVersion, setRefreshVersion] = useState(0);

  const basePath = admin ? '/admin/discussion' : '/discussion';
  const courseIdentity = `${course.courseYearId}-${course.termId}`;
  const previousCourse = useRef(courseIdentity);
  const feedRequest = useRef(0);
  const categoryRequest = useRef(0);
  useEffect(() => {
    if (previousCourse.current !== courseIdentity) {
      previousCourse.current = courseIdentity;
      setComposer(null);
      setCursor('');
      setCursorHistory([]);
      setNotice('');
      if (threadId) navigate(basePath);
    }
  }, [courseIdentity, threadId, navigate, basePath]);
  const changeFilters = (next) => {
    setFilters(next);
    setCursor('');
    setCursorHistory([]);
  };

  const loadFeed = useCallback(() => {
    if (!course) return Promise.resolve();
    const request = ++feedRequest.current;
    setLoading(true);
    setError('');
    return getDiscussions(course, { ...filters, cursor, limit: 25 }, admin)
      .then((data) => { if (request === feedRequest.current) setFeed(data); })
      .catch((err) => { if (request === feedRequest.current) setError(discussionError(err, 'Could not load discussions.')); })
      .finally(() => { if (request === feedRequest.current) setLoading(false); });
  }, [course, filters, cursor, admin]);

  useEffect(() => {
    const timer = window.setTimeout(loadFeed, filters.search ? 300 : 0);
    return () => window.clearTimeout(timer);
  }, [loadFeed, filters.search, refreshVersion]);

  useEffect(() => {
    if (!course) return;
    const request = ++categoryRequest.current;
    getDiscussionCategories(course, admin)
      .then((data) => { if (request === categoryRequest.current) setCategories(data); })
      .catch((err) => { if (request === categoryRequest.current) setError(discussionError(err)); });
  }, [course, admin, refreshVersion]);

  const refresh = () => {
    setRefreshVersion((version) => version + 1);
  };

  const submitPost = async (body, images, editing) => {
    const result = editing
      ? await updateDiscussion(editing.id, body, admin)
      : await createDiscussion(course, body, admin);
    const saved = result?.thread || result;
    const id = saved?.id || editing?.id;
    if (images.length && id) {
      try {
        await uploadDiscussionAttachments({ threadId: id }, images, admin);
      } catch (err) {
        setNotice(`The post was saved, but its images were not uploaded: ${discussionError(err)} Edit the post to try again.`);
      }
    }
    setComposer(null);
    refresh();
    if (id) navigate(`${basePath}/${id}`);
    return saved;
  };

  const nextPage = () => {
    if (!feed.nextCursor) return;
    setCursorHistory((history) => [...history, cursor]);
    setCursor(feed.nextCursor);
  };

  const previousPage = () => {
    const previous = cursorHistory[cursorHistory.length - 1] || '';
    setCursorHistory((history) => history.slice(0, -1));
    setCursor(previous);
  };

  return (
    <div className="space-y-5">
      <header className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <div className="flex items-center gap-3">
            <h1 className="text-2xl font-bold tracking-tight text-gray-900">Class Q&amp;A</h1>
            {feed.unreadCount > 0 && <span className="rounded-full bg-blue-100 px-2 py-0.5 text-xs font-semibold text-blue-700">{feed.unreadCount} unread</span>}
          </div>
          <p className="mt-1 max-w-2xl text-sm leading-6 text-gray-600">
            Ask questions, share ideas, and learn together. Anonymous posts hide your name from classmates, never from your teacher.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {admin ? (
            <>
              <Link to="/admin/discussion/stats" className="rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50">Statistics</Link>
              <button type="button" onClick={() => setShowSettings(true)} className="rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50">Course settings</button>
            </>
          ) : (
            <button type="button" onClick={() => setShowStats((value) => !value)} className="rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm font-medium text-gray-700 hover:bg-gray-50" aria-expanded={showStats}>My activity</button>
          )}
          <button type="button" onClick={() => setComposer({})} disabled={readOnly || !course} className={discussionPrimaryButtonClass}>
            {readOnly ? 'Demo is read-only' : 'New post'}
          </button>
        </div>
      </header>

      {error && <DiscussionError error={error} onRetry={refresh} />}
      {notice && <p className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-800" role="status">{notice}</p>}
      {showStats && !admin && <DiscussionStats course={course} onClose={() => setShowStats(false)} />}
      {showSettings && admin && <DiscussionCourseSettings course={course} categories={categories} onClose={() => setShowSettings(false)} onChanged={refresh} />}

      <div className={`grid items-start gap-5 ${threadId ? 'lg:grid-cols-[minmax(300px,380px)_minmax(0,1fr)]' : 'lg:grid-cols-[minmax(280px,350px)_minmax(0,1fr)]'}`}>
        <aside className={`space-y-4 ${threadId ? 'hidden lg:block' : ''}`} aria-label="Discussion feed">
          <DiscussionFilters filters={filters} categories={categories} admin={admin} onChange={changeFilters} onClear={() => changeFilters(INITIAL_FILTERS)} />
          <DiscussionList threads={feed.threads} admin={admin} loading={loading} onNew={() => setComposer({})} readOnly={readOnly} />
          {(cursorHistory.length > 0 || feed.nextCursor) && (
            <nav className="flex items-center justify-between" aria-label="Discussion pages">
              <button type="button" onClick={previousPage} disabled={!cursorHistory.length} className="rounded-lg border border-gray-300 bg-white px-3 py-1.5 text-sm disabled:opacity-40">Previous</button>
              <span className="text-xs text-gray-500">Page {cursorHistory.length + 1}</span>
              <button type="button" onClick={nextPage} disabled={!feed.nextCursor} className="rounded-lg border border-gray-300 bg-white px-3 py-1.5 text-sm disabled:opacity-40">Next</button>
            </nav>
          )}
        </aside>

        <section className="min-w-0" aria-label={threadId ? 'Selected discussion' : 'Discussion overview'}>
          {threadId ? (
            <DiscussionThread key={`${threadId}-${admin}`} course={course} threadId={threadId} admin={admin} readOnly={readOnly} categories={categories} refreshVersion={refreshVersion} onChanged={refresh} onEdit={(thread) => setComposer({ editing: thread })} />
          ) : (
            <div className="hidden rounded-xl border border-blue-100 bg-gradient-to-br from-white to-blue-50 p-6 shadow-sm lg:block">
              <DiscussionEmpty title="Select a post to join the conversation" action={!readOnly && <button type="button" onClick={() => setComposer({})} className={discussionPrimaryButtonClass}>Ask a question</button>}>
                Search the feed before posting—your question may already have an accepted answer. You can follow posts and bookmark them for later.
              </DiscussionEmpty>
            </div>
          )}
        </section>
      </div>

      {composer && (
        <DiscussionComposer
          key={courseIdentity}
          course={course}
          admin={admin}
          accountId={accountId}
          categories={categories}
          editing={composer.editing}
          onClose={() => setComposer(null)}
          onSubmit={submitPost}
        />
      )}
    </div>
  );
}
