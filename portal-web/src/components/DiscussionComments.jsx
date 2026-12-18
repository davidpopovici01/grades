import { useState } from 'react';
import { discussionAuthor, formatDiscussionDate } from '../discussionFormat';
import { DiscussionAttachments } from './DiscussionAttachments';
import { DiscussionEntryForm } from './DiscussionEntryForm';
import { DiscussionRevisions } from './DiscussionRevisions';
import { DiscussionBadge } from './DiscussionUI';
import { MarkdownContent } from './MarkdownContent';

function Comment({ comment, replies, allComments, threadId, answerId, admin, readOnly, onCreate, onUpdate, onDelete, onRestore, depth = 0 }) {
  const [replying, setReplying] = useState(false);
  const [editing, setEditing] = useState(false);
  const childComments = replies || allComments.filter((item) => String(item.parentId) === String(comment.id));

  return (
    <li className={depth > 0 && depth < 3 ? 'border-l-2 border-gray-100 pl-3' : ''}>
      <article className="py-3">
        <div className="flex flex-wrap items-center gap-2 text-xs text-gray-500">
          <span className="font-semibold text-gray-700">{discussionAuthor(comment, admin)}</span>
          {admin && comment.anonymous && <DiscussionBadge tone="violet">Anonymous to classmates</DiscussionBadge>}
          {comment.teacher && <DiscussionBadge tone="amber">Teacher</DiscussionBadge>}
          {comment.staffOnly && <DiscussionBadge tone="violet">Staff only</DiscussionBadge>}
          <time dateTime={comment.createdAt}>{formatDiscussionDate(comment.createdAt)}</time>
          {(comment.editedAt || revisionCount(comment) > 0) && <DiscussionRevisions threadId={threadId} entryId={comment.id} admin={admin} />}
        </div>
        {comment.deleted ? <p className="mt-2 text-sm italic text-gray-400">This comment was deleted.</p> : editing && (!readOnly || admin) ? (
          <div className="mt-2"><DiscussionEntryForm admin={admin} editing={comment} onCancel={() => setEditing(false)} onSubmit={async (body) => { await onUpdate(comment, body); setEditing(false); }} /></div>
        ) : (
          <><MarkdownContent className="mt-1 min-w-0 break-words [overflow-wrap:anywhere]">{comment.body}</MarkdownContent><DiscussionAttachments attachments={comment.attachments || []} admin={admin} /></>
        )}
        <div className="mt-1 flex flex-wrap gap-3 text-xs">
          {!readOnly && !comment.deleted && !comment.staffOnly && <button type="button" onClick={() => setReplying((value) => !value)} className="inline-flex min-h-11 items-center font-medium text-blue-700 hover:underline sm:min-h-9">Reply</button>}
          {(!readOnly || admin) && (comment.canEdit || comment.mine || admin) && !comment.deleted && <button type="button" onClick={() => setEditing(true)} className="inline-flex min-h-11 items-center text-gray-600 hover:underline sm:min-h-9">Edit</button>}
          {(!readOnly || admin) && (comment.canDelete || comment.mine || admin) && !comment.deleted && <button type="button" onClick={() => onDelete(comment)} className="inline-flex min-h-11 items-center text-red-600 hover:underline sm:min-h-9">Delete</button>}
          {admin && comment.deleted && <button type="button" onClick={() => onRestore(comment)} className="inline-flex min-h-11 items-center text-blue-700 hover:underline sm:min-h-9">Restore</button>}
        </div>
        {replying && <div className="mt-2"><p className="mb-1 text-xs text-gray-500">Replying to {discussionAuthor(comment, admin)}</p><DiscussionEntryForm admin={admin} autoFocus onCancel={() => setReplying(false)} onSubmit={async (body, images) => { await onCreate({ ...body, parentId: comment.id, answerId }, images); setReplying(false); }} /></div>}
      </article>
      {childComments.length > 0 && <ul className={depth >= 3 ? '' : 'ml-3 sm:ml-5'}>{childComments.map((child) => <Comment key={child.id} comment={child} allComments={allComments} threadId={threadId} answerId={answerId} admin={admin} readOnly={readOnly} onCreate={onCreate} onUpdate={onUpdate} onDelete={onDelete} onRestore={onRestore} depth={depth + 1} />)}</ul>}
    </li>
  );
}

function revisionCount(comment) {
  return Number(comment.revisionCount || 0);
}

export function DiscussionComments({ threadId, answerId = null, comments = [], admin, readOnly, targetDeleted = false, onCreate, onUpdate, onDelete, onRestore }) {
  const commentsReadOnly = readOnly || targetDeleted;
  const relevant = comments.filter((comment) => answerId
    ? String(comment.answerId || '') === String(answerId) || String(comment.parentId || '') === String(answerId)
    : !comment.answerId);
  const roots = relevant.filter((comment) => !comment.parentId || String(comment.parentId) === String(answerId));
  const [showForm, setShowForm] = useState(false);

  return (
    <section className="mt-4 border-t border-gray-100 pt-3" aria-label={answerId ? 'Answer comments' : 'Thread comments'}>
      <div className="flex items-center justify-between gap-3">
        <h4 className="text-sm font-semibold text-gray-800">Comments <span className="font-normal text-gray-500">{relevant.length}</span></h4>
        {!commentsReadOnly && <button type="button" onClick={() => setShowForm((value) => !value)} className="inline-flex min-h-11 items-center text-sm font-medium text-blue-700 hover:underline sm:min-h-9" aria-expanded={showForm}>Add comment</button>}
      </div>
      {relevant.length > 0 ? <ul className="divide-y divide-gray-100">{roots.map((comment) => <Comment key={comment.id} comment={comment} allComments={relevant} threadId={threadId} answerId={answerId} admin={admin} readOnly={commentsReadOnly} onCreate={onCreate} onUpdate={onUpdate} onDelete={onDelete} onRestore={onRestore} />)}</ul> : <p className="py-3 text-xs text-gray-500">No comments yet.</p>}
      {showForm && <div className="mt-2"><DiscussionEntryForm admin={admin} autoFocus onCancel={() => setShowForm(false)} onSubmit={async (body, images) => { await onCreate({ ...body, answerId }, images); setShowForm(false); }} /></div>}
    </section>
  );
}
