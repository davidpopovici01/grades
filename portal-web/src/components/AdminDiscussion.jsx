import { useCallback, useEffect, useState } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { adminListCourses, getDiscussion } from '../api';
import { courseKey, useCourseSelection } from '../hooks/useCourseSelection';
import { AdminNav } from './AdminNav';
import { DiscussionBoard } from './DiscussionBoard';
import { DiscussionStats } from './DiscussionStats';
import { DiscussionKarma } from './DiscussionKarma';
import { DiscussionError, DiscussionLoading } from './DiscussionUI';
import { cardClass, textButtonClass, widePageClass } from '../ui';

export function AdminDiscussion({ stats = false, karma = false }) {
  const [courses, setCourses] = useState(null);
  const [error, setError] = useState('');
  const [resolvedThreadKey, setResolvedThreadKey] = useState('');
  const { selectedKey, selected, setSelectedKey } = useCourseSelection(courses);
  const { threadId } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  const normalPage = stats || karma;

  const redirectToLogin = useCallback(() => {
    navigate('/admin/login', { replace: true, state: { returnTo: location.pathname } });
  }, [navigate, location.pathname]);

  const loadCourses = useCallback(() => adminListCourses()
    .then((data) => {
      setCourses(data?.courses || []);
      setError('');
    })
    .catch((err) => {
      if (err.status === 401) {
        sessionStorage.removeItem('adminToken');
        redirectToLogin();
        return;
      }
      setError(err.message);
    }), [redirectToLogin]);

  useEffect(() => {
    if (!sessionStorage.getItem('adminToken')) {
      redirectToLogin();
      return;
    }
    loadCourses();
  }, [loadCourses, redirectToLogin]);

  useEffect(() => {
    if (!courses || !threadId || normalPage) return undefined;
    let active = true;
    getDiscussion(null, threadId, true)
      .then((data) => {
        window.dispatchEvent(new CustomEvent('admin-discussion:opened'));
        if (!active) return;
        const key = courseKey(data.thread);
        setSelectedKey(key);
        setResolvedThreadKey(`${threadId}:${key}`);
      })
      .catch((err) => {
        if (!active) return;
        if (err.status === 401) {
          sessionStorage.removeItem('adminToken');
          redirectToLogin();
          return;
        }
        setError(err.message);
      });
    return () => { active = false; };
  }, [courses, threadId, normalPage, setSelectedKey, redirectToLogin]);

  const waitingForThreadCourse = Boolean(threadId && !normalPage && resolvedThreadKey !== `${threadId}:${selectedKey}`);

  return (
    <div className={`min-h-screen bg-gray-50 ${normalPage ? '' : 'flex h-screen h-dvh flex-col overflow-hidden'}`}>
      <div className="shrink-0"><AdminNav courses={courses || []} selectedKey={selectedKey} onSelectCourse={setSelectedKey} wide crumb={stats ? 'Discussion statistics' : karma ? 'Karma leaderboard' : 'Class Q&A'} /></div>
      <main className={`${widePageClass} py-4 sm:py-6 ${normalPage ? '' : 'flex min-h-0 flex-1 flex-col overflow-y-auto lg:overflow-hidden'}`}>
        {error && <DiscussionError error={error} onRetry={loadCourses} />}
        {!courses && !error ? <DiscussionLoading label="Loading courses…" /> : courses?.length === 0 ? (
          <div className={`${cardClass} px-4 py-12 text-center text-sm text-gray-500 sm:px-6`}>Publish a course before starting class discussions.</div>
        ) : waitingForThreadCourse ? (
          <DiscussionLoading label="Loading discussion…" />
        ) : selected && (stats ? (
          <div className="space-y-5"><Link to="/admin/discussion" className={`${textButtonClass} text-blue-700 hover:underline`}>← Back to Class Q&amp;A</Link><DiscussionStats course={selected} admin /></div>
        ) : karma ? <DiscussionKarma course={selected} admin /> : <DiscussionBoard course={selected} admin />)}
      </main>
    </div>
  );
}
