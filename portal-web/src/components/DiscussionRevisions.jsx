import { useState } from 'react';
import { getDiscussionRevisions } from '../api';
import { discussionAuthor, discussionError, formatDiscussionDate } from '../discussionFormat';
import { MarkdownContent } from './MarkdownContent';

export function DiscussionRevisions({ threadId, entryId, admin = false }) {
  const [revisions, setRevisions] = useState(null);
  const [error, setError] = useState('');

  if (!admin) return <span className="text-xs text-gray-500">Edited</span>;

  const toggle = () => {
    if (revisions !== null) {
      setRevisions(null);
      return;
    }
    getDiscussionRevisions({ threadId, entryId }, admin)
      .then(setRevisions)
      .catch((err) => setError(discussionError(err)));
  };

  return (
    <span className="inline">
      <button type="button" onClick={toggle} className="text-xs text-gray-500 hover:text-blue-700 hover:underline" aria-expanded={revisions !== null}>Edited{revisions !== null ? ' · hide history' : ' · history'}</button>
      {error && <span className="ml-2 text-xs text-red-600">{error}</span>}
      {revisions !== null && (
        <div className="mt-3 space-y-3 rounded-lg border border-gray-200 bg-gray-50 p-3">
          <h4 className="text-xs font-semibold uppercase tracking-wide text-gray-600">Revision history</h4>
          {revisions.length === 0 ? <p className="text-xs text-gray-500">No revisions are available.</p> : revisions.map((revision) => (
            <details key={revision.id} className="rounded border border-gray-200 bg-white p-3">
              <summary className="cursor-pointer text-xs text-gray-600">{formatDiscussionDate(revision.createdAt)}{admin && ` · ${discussionAuthor(revision, true)}`}</summary>
              <div className="mt-3 grid gap-3 lg:grid-cols-2">
                <div><h5 className="mb-1 text-xs font-semibold text-red-700">Before</h5><div className="max-h-64 overflow-auto rounded bg-red-50 p-2"><MarkdownContent>{revision.beforeBody ?? revision.before?.body ?? revision.before?.Body ?? revision.before ?? ''}</MarkdownContent></div></div>
                <div><h5 className="mb-1 text-xs font-semibold text-green-700">After</h5><div className="max-h-64 overflow-auto rounded bg-green-50 p-2"><MarkdownContent>{revision.afterBody ?? revision.after?.body ?? revision.after?.Body ?? revision.after ?? ''}</MarkdownContent></div></div>
              </div>
            </details>
          ))}
        </div>
      )}
    </span>
  );
}
