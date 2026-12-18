import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import {
  createDiscussionEntry,
  deleteDiscussion,
  deleteDiscussionEntry,
  endorseDiscussionEntry,
  getDiscussion,
  moderateDiscussion,
  restoreDiscussion,
  restoreDiscussionEntry,
  setDiscussionAcceptance,
  setDiscussionBookmark,
  setDiscussionEntryReaction,
  setDiscussionFollow,
  setDiscussionReaction,
  updateDiscussionEntry,
  uploadDiscussionAttachments,
  voteDiscussionPoll,
} from '../api';
import { discussionAuthor, discussionError, discussionType, formatDiscussionDate, reactionState } from '../discussionFormat';
import { DiscussionAnswer } from './DiscussionAnswer';
import { DiscussionAttachments } from './DiscussionAttachments';
import { DiscussionComments } from './DiscussionComments';
import { DiscussionEntryForm } from './DiscussionEntryForm';
import { DiscussionModeration } from './DiscussionModeration';
import { DiscussionPoll } from './DiscussionPoll';
import { DiscussionRevisions } from './DiscussionRevisions';
import { DiscussionReactions } from './DiscussionReactions';
import { DiscussionVotes } from './DiscussionVotes';
import { DiscussionBadge, DiscussionError, DiscussionLoading, discussionButtonClass } from './DiscussionUI';
import { MarkdownContent } from './MarkdownContent';

export function DiscussionThread({ course, threadId, admin, readOnly, categories, refreshVersion = 0, onChanged, onEdit, onRead, showBackLink = true }) {
  const [detail, setDetail] = useState(null);
  const [error, setError] = useState('');
  const [actionError, setActionError] = useState('');
  const [notice, setNotice] = useState('');
  const [showAnswerForm, setShowAnswerForm] = useState(false);
  const headingRef = useRef(null);
  const location = useLocation();
  const backParams = new URLSearchParams(location.search);
  backParams.set('posts', '1');
  const backPath = `${admin ? '/admin/discussion' : '/discussion'}?${backParams.toString()}`;
  const detailRequest = useRef(0);

  const load = useCallback(() => {
    const request = ++detailRequest.current;
    return getDiscussion(course, threadId, admin)
      .then((data) => {
        if (admin) window.dispatchEvent(new CustomEvent('admin-discussion:opened'));
        if (request !== detailRequest.current) return data;
        setDetail(data);
        setError('');
        if (!readOnly) onRead?.(data.thread.id || threadId, data.thread.lastActivityAt);
        return data;
      })
      .catch((err) => {
        if (request === detailRequest.current) setError(discussionError(err, 'Could not load this discussion.'));
        throw err;
      });
  }, [course, threadId, admin, readOnly, onRead]);

  useEffect(() => {
    const request = ++detailRequest.current;
    let active = true;
    getDiscussion(course, threadId, admin)
      .then((data) => {
        if (admin) window.dispatchEvent(new CustomEvent('admin-discussion:opened'));
        if (!active || request !== detailRequest.current) return;
        setDetail(data);
        setError('');
        if (!readOnly) onRead?.(data.thread.id || threadId, data.thread.lastActivityAt);
      })
      .catch((err) => {
        if (active && request === detailRequest.current) setError(discussionError(err, 'Could not load this discussion.'));
      });
    return () => {
      active = false;
      if (detailRequest.current === request) detailRequest.current += 1;
    };
  }, [course, threadId, admin, readOnly, refreshVersion, onRead]);

  const run = async (promise, message = 'Discussion updated.') => {
    setActionError('');
    setNotice('');
    try {
      await promise;
    } catch (err) {
      setActionError(discussionError(err));
      throw err;
    }
    onChanged();
    setNotice(message);
    try {
      await load();
    } catch {
      setActionError('The change was saved, but this conversation could not be refreshed. Retry loading the conversation before making another change.');
    }
  };

  if (!detail && !error) return <DiscussionLoading label="Loading conversation…" />;
  if (!detail) return <DiscussionError error={error} onRetry={() => load().catch(() => {})} />;

  const { thread, answers, comments, permissions } = detail;
  const meToo = reactionState(thread, 'meToo');
  const locked = Boolean(thread.locked && !admin);
  const canAnswer = !readOnly && !locked && permissions.canAnswer !== false && (thread.type === 'question' || !thread.type);
  const sortAnswers = (items) => [...items].sort((a, b) => {
    if (String(a.id) === String(thread.acceptedAnswerId)) return -1;
    if (String(b.id) === String(thread.acceptedAnswerId)) return 1;
    if (a.endorsed !== b.endorsed) return a.endorsed ? -1 : 1;
    return new Date(a.createdAt) - new Date(b.createdAt);
  });
  const teacherAnswers = sortAnswers(answers.filter((answer) => answer.teacher));
  const studentAnswers = sortAnswers(answers.filter((answer) => !answer.teacher));

  const uploadEntryImages = async (entryId, images) => {
    if (!images.length || !entryId) return;
    try {
      await uploadDiscussionAttachments({ threadId: thread.id, entryId }, images, admin);
    } catch (err) {
      setActionError(`The text was saved, but some images were not uploaded: ${discussionError(err)} Edit the contribution to retry only its images.`);
    }
  };

  const createEntry = async (body, images, kind = 'comment') => {
    const entryKind = body.staffOnly ? 'staff_note' : kind;
    await run((async () => {
      const result = await createDiscussionEntry(course, { body: body.body, anonymous: body.anonymous, threadId: thread.id, kind: entryKind, parentId: body.parentId || null, answerId: body.answerId || null }, admin);
      const entry = result?.entry || result;
      await uploadEntryImages(entry?.id, images);
    })(), kind === 'answer' ? 'Your answer was posted.' : 'Your comment was posted.');
  };

  const updateEntry = async (entry, body, images = []) => {
    await run((async () => {
      await updateDiscussionEntry(entry.id, { body: body.body, anonymous: body.anonymous }, admin);
      await uploadEntryImages(entry.id, images);
    })());
  };

  const renderAnswer = (answer) => <DiscussionAnswer key={answer.id} answer={answer} thread={{ ...thread, permissions }} admin={admin} readOnly={readOnly || locked} onAccept={(answerId) => run(setDiscussionAcceptance(thread.id, answerId, admin), answerId ? 'Answer accepted.' : 'Question reopened.').catch(() => {})} onEndorse={(entry, endorsed) => run(endorseDiscussionEntry(entry.id, endorsed), endorsed ? 'Answer endorsed.' : 'Endorsement removed.').catch(() => {})} onReaction={(entry, reaction, active) => run(setDiscussionEntryReaction(entry.id, reaction, active, admin)).catch(() => {})} comments={comments} onUpdate={updateEntry} onCreate={createEntry} onDelete={(entry) => window.confirm('Delete this answer?') && run(deleteDiscussionEntry(entry.id, admin), 'Answer deleted.').catch(() => {})} onRestore={(entry) => run(restoreDiscussionEntry(entry.id), 'Answer restored.').catch(() => {})} />;

  return (
    <div className="min-w-0 space-y-4">
      {showBackLink && <Link to={backPath} className="inline-flex min-h-11 items-center gap-2 text-sm font-medium text-blue-700 hover:underline lg:hidden">← Back to all posts</Link>}
      <article className="min-w-0 rounded-xl border border-gray-200 bg-white p-4 shadow-sm sm:p-6">
        <div className="flex flex-wrap items-center gap-2">
          <DiscussionBadge tone={thread.type === 'announcement' ? 'amber' : thread.type === 'poll' ? 'violet' : 'blue'}>{discussionType(thread)}</DiscussionBadge>
          {(thread.category?.name || thread.categoryName || categories.find((category) => String(category.id) === String(thread.categoryId))?.name) && <DiscussionBadge>{thread.category?.name || thread.categoryName || categories.find((category) => String(category.id) === String(thread.categoryId))?.name}</DiscussionBadge>}
          {thread.acceptedAnswerId && <DiscussionBadge tone="green">✓ Accepted answer</DiscussionBadge>}
          {thread.pinned && <DiscussionBadge tone="amber">Pinned</DiscussionBadge>}
          {thread.private && <DiscussionBadge tone="violet">Private to teacher</DiscussionBadge>}
          {thread.locked && <DiscussionBadge>Locked</DiscussionBadge>}
          {thread.pending && <DiscussionBadge tone="amber">Pending approval</DiscussionBadge>}
          {thread.hidden && <DiscussionBadge tone="red">Hidden</DiscussionBadge>}
          {thread.deleted && <DiscussionBadge tone="red">Deleted</DiscussionBadge>}
          {thread.scheduledAt && new Date(thread.scheduledAt) > new Date() && <DiscussionBadge tone="blue">Scheduled {formatDiscussionDate(thread.scheduledAt)}</DiscussionBadge>}
        </div>
        <h1 ref={headingRef} tabIndex={-1} className="mt-4 break-words text-2xl font-bold leading-tight text-gray-950 [overflow-wrap:anywhere]">{thread.title}</h1>
        <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-gray-500">
          <span className="font-medium text-gray-700">{discussionAuthor(thread, admin)}</span>
          {admin && thread.anonymous && <DiscussionBadge tone="violet">Anonymous to classmates</DiscussionBadge>}
          {thread.teacher && <DiscussionBadge tone="amber">Teacher</DiscussionBadge>}
          <span aria-hidden="true">·</span><time dateTime={thread.createdAt}>{formatDiscussionDate(thread.createdAt)}</time>
          {(thread.editedAt || Number(thread.revisionCount || 0) > 0) && <><span aria-hidden="true">·</span><DiscussionRevisions threadId={thread.id} admin={admin} /></>}
        </div>

        {thread.duplicateTargetId && <div className="mt-4 rounded-lg border border-blue-200 bg-blue-50 p-3 text-sm text-blue-800">Marked as a duplicate. <Link to={{ pathname: `${admin ? '/admin' : ''}/discussion/${thread.duplicateTargetId}`, search: location.search }} className="font-medium underline">Open the canonical discussion</Link>.</div>}
        {(admin || thread.mine) && thread.moderationFeedback && <div className="mt-4 rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900"><span className="font-semibold">Moderation feedback:</span> {thread.moderationFeedback}</div>}
        <MarkdownContent className="mt-5 min-w-0 break-words [overflow-wrap:anywhere]">{thread.body}</MarkdownContent>
        <DiscussionAttachments attachments={thread.attachments || []} admin={admin} />
        {thread.poll && <DiscussionPoll key={thread.poll.id || thread.id} poll={thread.poll} threadId={thread.id} admin={admin} readOnly={readOnly || locked} onVote={(id, optionIds) => run(voteDiscussionPoll(id, optionIds, admin), 'Your vote was recorded.')} />}

        <div className="mt-5 flex flex-wrap items-center gap-2 border-t border-gray-100 pt-4">
          {thread.type === 'question' && !thread.deleted && <DiscussionVotes item={thread} question admin={admin} readOnly={readOnly} onVote={(reaction, active) => run(setDiscussionReaction(thread.id, reaction, active, admin)).catch(() => {})} />}
          {!admin && !readOnly && thread.type === 'question' && <button type="button" onClick={() => run(setDiscussionReaction(thread.id, 'meToo', !meToo.active))} aria-pressed={meToo.active} className={`${discussionButtonClass} ${meToo.active ? 'border-blue-300 bg-blue-50 text-blue-700' : ''}`}>I have this question too{meToo.count > 0 ? ` · ${meToo.count}` : ''}</button>}
          {!admin && !readOnly && <button type="button" onClick={() => run(setDiscussionFollow(thread.id, !thread.following), thread.following ? 'You will no longer follow this thread.' : 'You are following this thread.')} aria-pressed={thread.following} className={discussionButtonClass}>{thread.following ? 'Following' : 'Follow'}</button>}
          {!admin && !readOnly && <button type="button" onClick={() => run(setDiscussionBookmark(thread.id, !thread.bookmarked), thread.bookmarked ? 'Bookmark removed.' : 'Bookmarked for later.')} aria-pressed={thread.bookmarked} className={discussionButtonClass}>{thread.bookmarked ? 'Bookmarked' : 'Bookmark'}</button>}
          <DiscussionReactions thread={thread} admin={admin} readOnly={readOnly} onReaction={(emoji, active) => run(setDiscussionReaction(thread.id, emoji, active)).catch(() => {})} />
          {(thread.canEdit || thread.mine || admin) && !thread.deleted && <button type="button" onClick={() => onEdit(thread)} className={discussionButtonClass}>Edit post</button>}
          {!admin && (thread.canDelete || thread.mine) && !thread.deleted && <button type="button" onClick={() => window.confirm('Delete this post? You may not be able to undo this.') && run(deleteDiscussion(thread.id), 'Post deleted.').catch(() => {})} className={`${discussionButtonClass} text-red-700`}>Delete</button>}
        </div>

        {admin && <DiscussionModeration thread={thread} onModerate={(body) => run(moderateDiscussion(thread.id, body))} onDelete={() => run(deleteDiscussion(thread.id, true), 'Post soft-deleted.').catch(() => {})} onRestore={() => run(restoreDiscussion(thread.id), 'Post restored.').catch(() => {})} />}
      </article>

      <div aria-live="polite" aria-atomic="true">
        {notice && <p className="rounded-lg border border-green-200 bg-green-50 px-3 py-2 text-sm text-green-700">{notice}</p>}
        {actionError && <DiscussionError error={actionError} />}
      </div>


      {canAnswer && (
        <section>
          {!showAnswerForm ? <button type="button" onClick={() => setShowAnswerForm(true)} className="w-full rounded-xl border border-blue-200 bg-blue-50 px-4 py-3 text-left text-sm font-medium text-blue-800 hover:bg-blue-100">Write an answer…</button> : (
            <DiscussionEntryForm kind="answer" admin={admin} autoFocus onCancel={() => setShowAnswerForm(false)} onSubmit={async (body, images) => { await createEntry(body, images, 'answer'); setShowAnswerForm(false); headingRef.current?.focus(); }} />
          )}
        </section>
      )}
      {locked && <p className="rounded-lg bg-gray-100 px-4 py-3 text-sm text-gray-600">This discussion is locked. New answers and comments are disabled.</p>}

      {(thread.type === 'question' || !thread.type) && <>
        {teacherAnswers.length > 0 && <section aria-labelledby="teacher-answers-heading">
          <h2 id="teacher-answers-heading" className="mb-3 text-lg font-semibold text-gray-900">{teacherAnswers.length === 1 ? 'Teacher answer' : 'Teacher answers'} ({Number(thread.teacherAnswerCount ?? teacherAnswers.filter((answer) => !answer.deleted).length)})</h2>
          <div className="space-y-4">{teacherAnswers.map(renderAnswer)}</div>
        </section>}
        <section aria-labelledby="student-answers-heading">
          <h2 id="student-answers-heading" className="mb-3 text-lg font-semibold text-gray-900">Student answers ({Number(thread.studentAnswerCount ?? studentAnswers.filter((answer) => !answer.deleted).length)})</h2>
          <div className="space-y-4">
            {studentAnswers.map(renderAnswer)}
            {studentAnswers.length === 0 && <p className="rounded-xl border border-dashed border-gray-300 bg-white p-6 text-center text-sm text-gray-500">No student answers yet.</p>}
          </div>
        </section>
      </>}

      <div className="rounded-xl border border-gray-200 bg-white p-4 shadow-sm sm:p-5">
        <DiscussionComments threadId={thread.id} comments={comments} admin={admin} readOnly={readOnly || locked} onCreate={(body, images) => createEntry(body, images)} onUpdate={updateEntry} onDelete={(entry) => run(deleteDiscussionEntry(entry.id, admin), 'Comment deleted.').catch(() => {})} onRestore={(entry) => run(restoreDiscussionEntry(entry.id), 'Comment restored.').catch(() => {})} />
      </div>
    </div>
  );
}
