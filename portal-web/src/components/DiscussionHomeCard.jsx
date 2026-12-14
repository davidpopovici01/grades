import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { getDiscussions } from '../api';
import { discussionError, formatRelativeDate } from '../discussionFormat';

function DiscussionGroup({ title, threads, loading, error, emptyText, onRetry }) {
  return (
    <section className="min-w-0" aria-label={title}>
      <h3 className="text-sm font-semibold text-gray-800">{title}</h3>
      <div className="mt-2">
        {loading ? (
          <p className="py-2 text-sm text-gray-500" role="status">Loading…</p>
        ) : error ? (
          <div className="text-sm text-red-700" role="alert">
            <p>{error}</p>
            <button type="button" onClick={onRetry} className="mt-1 min-h-11 font-medium underline underline-offset-2 sm:min-h-9">Try again</button>
          </div>
        ) : threads.length > 0 ? (
          <ul className="divide-y divide-gray-100">
            {threads.map((thread) => (
              <li key={thread.id}>
                <Link to={`/discussion/${thread.id}`} className="block rounded-md px-2 py-2 hover:bg-blue-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-500">
                  <span className="block break-words text-sm font-medium text-gray-900">{thread.title}</span>
                  <span className="mt-0.5 block text-xs text-gray-500" title={thread.lastActivityAt || thread.createdAt}>
                    {formatRelativeDate(thread.lastActivityAt || thread.createdAt)}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        ) : (
          <p className="py-2 text-sm text-gray-500">{emptyText}</p>
        )}
      </div>
    </section>
  );
}

export function DiscussionHomeCard({ course }) {
  const [questions, setQuestions] = useState([]);
  const [questionsLoading, setQuestionsLoading] = useState(true);
  const [questionsError, setQuestionsError] = useState('');
  const [announcements, setAnnouncements] = useState([]);
  const [announcementsLoading, setAnnouncementsLoading] = useState(true);
  const [announcementsError, setAnnouncementsError] = useState('');
  const [retryVersion, setRetryVersion] = useState(0);
  const questionRequest = useRef(0);
  const announcementRequest = useRef(0);

  useEffect(() => {
    const request = ++questionRequest.current;
    getDiscussions(course, { filter: 'unread', type: 'question', limit: 3 })
      .then((data) => {
        if (request !== questionRequest.current) return;
        setQuestions(data.threads);
        setQuestionsError('');
      })
      .catch((err) => {
        if (request !== questionRequest.current) return;
        setQuestions([]);
        setQuestionsError(discussionError(err, 'Could not load questions.'));
      })
      .finally(() => {
        if (request === questionRequest.current) setQuestionsLoading(false);
      });
    return () => {
      if (questionRequest.current === request) questionRequest.current += 1;
    };
  }, [course, retryVersion]);

  useEffect(() => {
    const request = ++announcementRequest.current;
    getDiscussions(course, { filter: 'unread', type: 'announcement', limit: 3 })
      .then((data) => {
        if (request !== announcementRequest.current) return;
        setAnnouncements(data.threads);
        setAnnouncementsError('');
      })
      .catch((err) => {
        if (request !== announcementRequest.current) return;
        setAnnouncements([]);
        setAnnouncementsError(discussionError(err, 'Could not load announcements.'));
      })
      .finally(() => {
        if (request === announcementRequest.current) setAnnouncementsLoading(false);
      });
    return () => {
      if (announcementRequest.current === request) announcementRequest.current += 1;
    };
  }, [course, retryVersion]);

  const retry = () => {
    setQuestionsLoading(true);
    setAnnouncementsLoading(true);
    setRetryVersion((version) => version + 1);
  };

  return (
    <section className="overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm" aria-labelledby="home-discussion-heading">
      <div className="flex flex-col gap-2 border-b border-gray-100 px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
        <h2 id="home-discussion-heading" className="font-semibold text-gray-800">Class Q&amp;A</h2>
        <Link to="/discussion" className="inline-flex min-h-11 items-center text-sm font-medium text-blue-700 hover:underline sm:min-h-9">Open Class Q&amp;A</Link>
      </div>
      <div className="grid gap-5 p-4 sm:grid-cols-2 sm:p-6">
        <DiscussionGroup title="New or updated questions" threads={questions} loading={questionsLoading} error={questionsError} emptyText="No new or updated questions." onRetry={retry} />
        <DiscussionGroup title="Announcements" threads={announcements} loading={announcementsLoading} error={announcementsError} emptyText="No new or updated announcements." onRetry={retry} />
      </div>
    </section>
  );
}
