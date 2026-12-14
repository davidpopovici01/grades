import { useEffect, useRef, useState } from 'react';
import { getDiscussions } from '../api';
import { discussionError } from '../discussionFormat';
import { DiscussionList } from './DiscussionList';
import { DiscussionThread } from './DiscussionThread';
import { DiscussionEmpty, DiscussionError, DiscussionLoading, discussionButtonClass } from './DiscussionUI';

export function DiscussionLanding({ course, admin, readOnly, categories, refreshVersion, onChanged, onEdit, onNew, onRead, onViewUnanswered }) {
  const [announcement, setAnnouncement] = useState(null);
  const [announcementLoading, setAnnouncementLoading] = useState(true);
  const [announcementError, setAnnouncementError] = useState('');
  const [unanswered, setUnanswered] = useState([]);
  const [unansweredLoading, setUnansweredLoading] = useState(true);
  const [unansweredError, setUnansweredError] = useState('');
  const [retryVersion, setRetryVersion] = useState(0);
  const announcementRequest = useRef(0);
  const unansweredRequest = useRef(0);

  useEffect(() => {
    const request = ++announcementRequest.current;
    getDiscussions(course, { type: 'announcement', sort: 'newest', limit: 1 }, admin)
      .then((data) => {
        if (request !== announcementRequest.current) return;
        setAnnouncement(data.threads[0] || null);
        setAnnouncementError('');
      })
      .catch((err) => {
        if (request !== announcementRequest.current) return;
        setAnnouncement(null);
        setAnnouncementError(discussionError(err, 'Could not load the latest announcement.'));
      })
      .finally(() => {
        if (request === announcementRequest.current) setAnnouncementLoading(false);
      });
    return () => {
      if (announcementRequest.current === request) announcementRequest.current += 1;
    };
  }, [course, admin, refreshVersion, retryVersion]);

  useEffect(() => {
    const request = ++unansweredRequest.current;
    getDiscussions(course, { filter: 'unanswered', type: 'question', limit: 5 }, admin)
      .then((data) => {
        if (request !== unansweredRequest.current) return;
        setUnanswered(data.threads);
        setUnansweredError('');
      })
      .catch((err) => {
        if (request !== unansweredRequest.current) return;
        setUnanswered([]);
        setUnansweredError(discussionError(err, 'Could not load unanswered questions.'));
      })
      .finally(() => {
        if (request === unansweredRequest.current) setUnansweredLoading(false);
      });
    return () => {
      if (unansweredRequest.current === request) unansweredRequest.current += 1;
    };
  }, [course, admin, refreshVersion, retryVersion]);

  const retry = () => {
    setAnnouncementLoading(true);
    setUnansweredLoading(true);
    setRetryVersion((version) => version + 1);
  };

  return (
    <div className="space-y-6">
      <section className="space-y-3" aria-labelledby="latest-announcement-heading">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="latest-announcement-heading" className="text-lg font-semibold text-gray-900">Announcement</h2>
          <button type="button" onClick={onViewUnanswered} className={discussionButtonClass}>View unanswered</button>
        </div>
        {announcementLoading ? (
          <div className="rounded-xl border border-gray-200 bg-white shadow-sm"><DiscussionLoading label="Loading announcement…" /></div>
        ) : announcementError ? (
          <DiscussionError error={announcementError} onRetry={retry} />
        ) : announcement ? (
          <DiscussionThread
            key={announcement.id}
            course={course}
            threadId={announcement.id}
            admin={admin}
            readOnly={readOnly}
            categories={categories}
            refreshVersion={refreshVersion}
            onChanged={onChanged}
            onEdit={onEdit}
            onRead={onRead}
            showBackLink={false}
          />
        ) : (
          <DiscussionEmpty title="No announcements yet." />
        )}
      </section>

      <section className="space-y-3" aria-labelledby="unanswered-questions-heading">
        <h2 id="unanswered-questions-heading" className="text-lg font-semibold text-gray-900">Unanswered questions</h2>
        {unansweredLoading ? (
          <div className="rounded-xl border border-gray-200 bg-white shadow-sm"><DiscussionLoading label="Loading unanswered questions…" /></div>
        ) : unansweredError ? (
          <DiscussionError error={unansweredError} onRetry={retry} />
        ) : unanswered.length > 0 ? (
          <DiscussionList threads={unanswered} admin={admin} loading={false} onNew={onNew} readOnly={readOnly} />
        ) : (
          <p className="rounded-xl border border-gray-200 bg-white p-4 text-sm text-gray-500 shadow-sm">No unanswered questions.</p>
        )}
      </section>
    </div>
  );
}
