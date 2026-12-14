import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { createDiscussion, getDiscussionCategories, getDiscussions, updateDiscussion, uploadDiscussionAttachments } from '../api';
import { discussionError } from '../discussionFormat';
import { DiscussionComposer } from './DiscussionComposer';
import { DiscussionError, discussionButtonClass, discussionPrimaryButtonClass } from './DiscussionUI';
import { DiscussionFilters } from './DiscussionFilters';
import { DiscussionLanding } from './DiscussionLanding';
import { DiscussionList } from './DiscussionList';
import { DiscussionStats } from './DiscussionStats';
import { DiscussionThread } from './DiscussionThread';
import { DiscussionCourseSettings } from './DiscussionCourseSettings';

const INITIAL_FILTERS = { search: '', filter: 'all', type: '', categoryId: '', sort: 'activity', from: '', to: '' };
const activityTime = (value) => {
  const time = Date.parse(value);
  return Number.isNaN(time) ? 0 : time;
};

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
  const readThreads = useRef(new Map());
  useEffect(() => {
    if (previousCourse.current !== courseIdentity) {
      previousCourse.current = courseIdentity;
      readThreads.current.clear();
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
  const showLanding = !threadId
    && !filters.search
    && filters.filter === 'all'
    && !filters.type
    && !filters.categoryId
    && !filters.from
    && !filters.to
    && filters.sort === 'activity';

  const loadFeed = useCallback(() => {
    if (!course) return Promise.resolve();
    const request = ++feedRequest.current;
    setLoading(true);
    setError('');
    return getDiscussions(course, { ...filters, cursor, limit: 25 }, admin)
      .then((data) => {
        if (request !== feedRequest.current) return;
        const threads = data.threads.map((thread) => {
          const key = String(thread.id);
          const readActivity = readThreads.current.get(key);
          if (readActivity === undefined) return thread;
          if (activityTime(thread.lastActivityAt) > readActivity) {
            readThreads.current.delete(key);
            return thread;
          }
          return { ...thread, unread: false };
        });
        setFeed({ ...data, threads });
      })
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

  const handleRead = useCallback((id, lastActivityAt) => {
    const key = String(id);
    const readActivity = activityTime(lastActivityAt);
    const previous = readThreads.current.get(key);
    if (previous === undefined || readActivity > previous) readThreads.current.set(key, readActivity);
    setFeed((current) => ({
      ...current,
      threads: current.threads.map((thread) => String(thread.id) === key && readActivity >= activityTime(thread.lastActivityAt)
        ? { ...thread, unread: false }
        : thread),
    }));
  }, []);

  const viewUnanswered = () => changeFilters({ ...INITIAL_FILTERS, filter: 'unanswered' });

  return (
    <div className="space-y-5">
      <header className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <h1 className="text-2xl font-bold tracking-tight text-gray-900">Class Q&amp;A</h1>
        <div className="flex flex-wrap gap-2">
          {admin ? (
            <>
              <Link to="/admin/discussion/stats" className={discussionButtonClass}>Statistics</Link>
              <button type="button" onClick={() => setShowSettings(true)} className={discussionButtonClass}>Course settings</button>
            </>
          ) : (
            <button type="button" onClick={() => setShowStats((value) => !value)} className={discussionButtonClass} aria-expanded={showStats}>My activity</button>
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

      <div className={`grid items-start gap-5 ${threadId ? 'lg:grid-cols-[minmax(300px,380px)_minmax(0,1fr)]' : showLanding ? 'lg:grid-cols-[minmax(280px,350px)_minmax(0,1fr)]' : ''}`}>
        <aside className={`min-w-0 space-y-4 ${threadId ? 'hidden lg:block' : ''} ${showLanding ? 'order-2 lg:order-1' : ''}`} aria-label="Discussion feed">
          <DiscussionFilters filters={filters} categories={categories} admin={admin} onChange={changeFilters} onClear={() => changeFilters(INITIAL_FILTERS)} />
          <DiscussionList threads={feed.threads} admin={admin} loading={loading} onNew={() => setComposer({})} readOnly={readOnly} />
          {(cursorHistory.length > 0 || feed.nextCursor) && (
            <nav className="flex items-center justify-between gap-2" aria-label="Discussion pages">
              <button type="button" onClick={previousPage} disabled={!cursorHistory.length} className={discussionButtonClass}>Previous</button>
              <span className="whitespace-nowrap text-xs text-gray-500">Page {cursorHistory.length + 1}</span>
              <button type="button" onClick={nextPage} disabled={!feed.nextCursor} className={discussionButtonClass}>Next</button>
            </nav>
          )}
        </aside>

        {(threadId || showLanding) && (
          <section className={`min-w-0 ${showLanding ? 'order-1 lg:order-2' : ''}`} aria-label={threadId ? 'Selected discussion' : 'Discussion overview'}>
            {threadId ? (
              <DiscussionThread key={`${threadId}-${admin}`} course={course} threadId={threadId} admin={admin} readOnly={readOnly} categories={categories} refreshVersion={refreshVersion} onChanged={refresh} onEdit={(thread) => setComposer({ editing: thread })} onRead={handleRead} />
            ) : (
              <DiscussionLanding
                key={courseIdentity}
                course={course}
                admin={admin}
                readOnly={readOnly}
                categories={categories}
                refreshVersion={refreshVersion}
                onChanged={refresh}
                onEdit={(thread) => setComposer({ editing: thread })}
                onNew={() => setComposer({})}
                onRead={handleRead}
                onViewUnanswered={viewUnanswered}
              />
            )}
          </section>
        )}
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
