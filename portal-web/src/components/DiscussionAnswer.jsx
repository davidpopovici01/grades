import { useState } from 'react';
import { discussionAuthor, formatDiscussionDate, reactionState } from '../discussionFormat';
import { DiscussionAttachments } from './DiscussionAttachments';
import { DiscussionComments } from './DiscussionComments';
import { DiscussionEntryForm } from './DiscussionEntryForm';
import { DiscussionRevisions } from './DiscussionRevisions';
import { DiscussionBadge } from './DiscussionUI';
import { DiscussionVotes } from './DiscussionVotes';
import { MarkdownContent } from './MarkdownContent';

export function DiscussionAnswer({ answer, thread, comments = [], admin, readOnly, onAccept, onEndorse, onReaction, onCreate, onUpdate, onDelete, onRestore }) {
  const [editing, setEditing] = useState(false);
  const accepted = String(thread.acceptedAnswerId || '') === String(answer.id) || answer.accepted;
  const helpful = reactionState(answer, 'helpful');
  const canAccept = !readOnly && (admin || thread.canAccept || thread.mine || thread.permissions?.canAccept);

  return (
    <article id={`answer-${answer.id}`} className={`rounded-xl border bg-white p-4 shadow-sm sm:p-5 ${accepted ? 'border-emerald-300 ring-1 ring-emerald-100' : answer.endorsed ? 'border-blue-200' : 'border-gray-200'}`}>
      <div className="flex flex-wrap items-center gap-2">
        {accepted && <DiscussionBadge tone="green">✓ Accepted answer</DiscussionBadge>}
        {answer.endorsed && <DiscussionBadge tone="blue">Teacher endorsed</DiscussionBadge>}
        {answer.deleted && <DiscussionBadge tone="red">Deleted</DiscussionBadge>}
        <span className="text-sm font-semibold text-gray-800">{discussionAuthor(answer, admin)}</span>
        {admin && answer.anonymous && <DiscussionBadge tone="violet">Anonymous to classmates</DiscussionBadge>}
        {answer.teacher && <DiscussionBadge tone="amber">Teacher</DiscussionBadge>}
        <time className="text-xs text-gray-500" dateTime={answer.createdAt}>{formatDiscussionDate(answer.createdAt)}</time>
        {(answer.editedAt || Number(answer.revisionCount || 0) > 0) && <DiscussionRevisions threadId={thread.id} entryId={answer.id} admin={admin} />}
      </div>

      {answer.deleted ? <p className="mt-4 text-sm italic text-gray-400">This answer was deleted.</p> : editing && (!readOnly || admin) ? (
        <div className="mt-4"><DiscussionEntryForm kind="answer" admin={admin} editing={answer} onCancel={() => setEditing(false)} onSubmit={async (body, images) => { await onUpdate(answer, body, images); setEditing(false); }} /></div>
      ) : (
        <><MarkdownContent className="mt-3">{answer.body}</MarkdownContent><DiscussionAttachments attachments={answer.attachments || []} admin={admin} /></>
      )}

      <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-gray-100 pt-3 text-sm">
        {!admin && !readOnly && !answer.mine && !answer.deleted && <button type="button" onClick={() => onReaction(answer, 'helpful', !helpful.active)} aria-pressed={helpful.active} className={`rounded-lg border px-3 py-1.5 text-xs font-medium ${helpful.active ? 'border-blue-300 bg-blue-50 text-blue-700' : 'border-gray-300 text-gray-600 hover:bg-gray-50'}`}>Upvote · {helpful.count}</button>}
        {!answer.deleted && (answer.mine || readOnly || admin) && <span className="rounded-lg bg-gray-50 px-3 py-1.5 text-xs text-gray-600">Upvote · {helpful.count}</span>}
        {!answer.deleted && !thread.deleted && <DiscussionVotes item={answer} admin={admin} readOnly={readOnly} onVote={(reaction, active) => onReaction(answer, reaction, active)} />}
        {canAccept && !answer.deleted && <button type="button" onClick={() => onAccept(accepted ? null : answer.id)} className={`rounded-lg border px-3 py-1.5 text-xs font-medium ${accepted ? 'border-emerald-300 text-emerald-700 hover:bg-emerald-50' : 'border-gray-300 text-gray-600 hover:bg-gray-50'}`}>{accepted ? 'Reopen question' : 'Accept answer'}</button>}
        {admin && !answer.deleted && <button type="button" onClick={() => onEndorse(answer, !answer.endorsed)} aria-pressed={answer.endorsed} className={`rounded-lg border px-3 py-1.5 text-xs font-medium ${answer.endorsed ? 'border-blue-300 bg-blue-50 text-blue-700' : 'border-gray-300 text-gray-600 hover:bg-gray-50'}`}>{answer.endorsed ? 'Remove endorsement' : 'Endorse'}</button>}
        {(!readOnly || admin) && (answer.canEdit || answer.mine || admin) && !answer.deleted && <button type="button" onClick={() => setEditing(true)} className="px-2 text-xs text-gray-600 hover:underline">Edit</button>}
        {(!readOnly || admin) && (answer.canDelete || answer.mine || admin) && !answer.deleted && <button type="button" onClick={() => onDelete(answer)} className="px-2 text-xs text-red-600 hover:underline">Delete</button>}
        {admin && answer.deleted && <button type="button" onClick={() => onRestore(answer)} className="px-2 text-xs text-blue-700 hover:underline">Restore</button>}
      </div>
      <DiscussionComments threadId={thread.id} answerId={answer.id} comments={comments} admin={admin} readOnly={readOnly} targetDeleted={answer.deleted} onCreate={onCreate} onUpdate={onUpdate} onDelete={onDelete} onRestore={onRestore} />
    </article>
  );
}
