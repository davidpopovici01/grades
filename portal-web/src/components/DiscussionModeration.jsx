import { useState } from 'react';
import { discussionButtonClass } from './DiscussionUI';

export function DiscussionModeration({ thread, onModerate, onDelete, onRestore }) {
  const [feedback, setFeedback] = useState(thread.moderationFeedback || '');
  const [duplicateId, setDuplicateId] = useState(String(thread.duplicateOfId || thread.duplicateTargetId || ''));
  const [busy, setBusy] = useState(false);

  const run = async (body) => {
    setBusy(true);
    try { await onModerate(body); } catch { /* The thread displays the API error. */ } finally { setBusy(false); }
  };

  return (
    <details className="mt-4 rounded-xl border border-amber-200 bg-amber-50/60 p-4">
      <summary className="cursor-pointer text-sm font-semibold text-amber-900">Teacher moderation</summary>
      <div className="mt-4 space-y-4">
        <div className="flex flex-wrap gap-2">
          <button type="button" disabled={busy} onClick={() => run({ pinned: !thread.pinned })} className={discussionButtonClass}>{thread.pinned ? 'Unpin' : 'Pin to top'}</button>
          <button type="button" disabled={busy} onClick={() => run({ locked: !thread.locked })} className={discussionButtonClass}>{thread.locked ? 'Unlock discussion' : 'Lock discussion'}</button>
          <button type="button" disabled={busy} onClick={() => run({ hidden: !thread.hidden })} className={discussionButtonClass}>{thread.hidden ? 'Make visible' : 'Hide from students'}</button>
          {!thread.deleted ? <button type="button" onClick={onDelete} className={`${discussionButtonClass} text-red-700`}>Soft-delete</button> : <button type="button" onClick={onRestore} className={discussionButtonClass}>Restore post</button>}
        </div>
        {thread.pending && (
          <div className="rounded-lg border border-amber-200 bg-white p-3">
            <label className="block text-sm font-medium text-gray-700">Approval feedback (sent privately to the author)
              <textarea value={feedback} onChange={(event) => setFeedback(event.target.value)} rows={2} className="mt-1 w-full rounded-lg border border-gray-300 px-3 py-2 text-sm font-normal" placeholder="Explain changes needed, or add an optional note." />
            </label>
            <div className="mt-2 flex gap-2"><button type="button" disabled={busy} onClick={() => run({ approval: 'approved', feedback })} className="rounded-lg bg-emerald-600 px-3 py-1.5 text-sm font-medium text-white">Approve &amp; publish</button><button type="button" disabled={busy} onClick={() => run({ approval: 'declined', feedback })} className="rounded-lg bg-red-600 px-3 py-1.5 text-sm font-medium text-white">Decline</button></div>
          </div>
        )}
        <form onSubmit={(event) => { event.preventDefault(); if (duplicateId.trim()) run({ duplicateTargetId: duplicateId.trim() }); }} className="flex flex-col gap-2 sm:flex-row sm:items-end">
          <label className="flex-1 text-sm font-medium text-gray-700">Mark as duplicate of thread ID
            <input value={duplicateId} onChange={(event) => setDuplicateId(event.target.value)} className="mt-1 w-full rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm font-normal" placeholder="Canonical thread ID" />
          </label>
          <button type="submit" disabled={busy || !duplicateId.trim()} className={discussionButtonClass}>Link duplicate</button>
        </form>
        {thread.duplicateTarget && <p className="text-xs text-gray-600">Currently linked to: {thread.duplicateTarget.title || thread.duplicateTarget.id}</p>}
      </div>
    </details>
  );
}
