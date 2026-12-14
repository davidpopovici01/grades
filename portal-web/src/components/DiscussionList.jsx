import { Link } from 'react-router-dom';
import { discussionAuthor, discussionType, formatRelativeDate, reactionState } from '../discussionFormat';
import { DiscussionBadge, DiscussionEmpty } from './DiscussionUI';

function ThreadBadges({ thread }) {
  return (
    <>
      {thread.pinned && <DiscussionBadge tone="amber">Pinned</DiscussionBadge>}
      {thread.private && <DiscussionBadge tone="violet">Private</DiscussionBadge>}
      {(thread.acceptedAnswerId || thread.resolved) && <DiscussionBadge tone="green">Resolved</DiscussionBadge>}
      {thread.endorsed && <DiscussionBadge tone="green">Endorsed</DiscussionBadge>}
      {thread.pending && <DiscussionBadge tone="amber">Pending</DiscussionBadge>}
      {thread.locked && <DiscussionBadge>Locked</DiscussionBadge>}
      {thread.hidden && <DiscussionBadge tone="red">Hidden</DiscussionBadge>}
      {thread.deleted && <DiscussionBadge tone="red">Deleted</DiscussionBadge>}
      {thread.scheduledAt && new Date(thread.scheduledAt) > new Date() && <DiscussionBadge tone="blue">Scheduled</DiscussionBadge>}
    </>
  );
}

export function DiscussionList({ threads, admin, loading, onNew, readOnly }) {
  if (!loading && threads.length === 0) {
    return (
      <DiscussionEmpty
        title="No posts match this view"
        action={!readOnly && <button type="button" onClick={onNew} className="min-h-11 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 sm:min-h-9">Start a discussion</button>}
      />
    );
  }

  return (
    <div className="overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm">
      <ul className="divide-y divide-gray-100" aria-label="Discussion posts">
        {threads.map((thread) => {
          const meToo = reactionState(thread, 'meToo');
          return (
            <li key={thread.id} className="relative">
              <Link
                to={`${admin ? '/admin' : ''}/discussion/${thread.id}`}
                className={`block min-w-0 px-4 py-4 transition hover:bg-blue-50/50 sm:px-5 ${thread.unread ? 'border-l-4 border-l-blue-600 bg-blue-50/30 pl-3 sm:pl-4' : ''}`}
              >
                <div className="space-y-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <DiscussionBadge tone={thread.type === 'announcement' ? 'amber' : thread.type === 'poll' ? 'violet' : 'blue'}>{discussionType(thread)}</DiscussionBadge>
                    {thread.category?.name && <DiscussionBadge>{thread.category.name}</DiscussionBadge>}
                    {!thread.category?.name && thread.categoryName && <DiscussionBadge>{thread.categoryName}</DiscussionBadge>}
                    <ThreadBadges thread={thread} />
                    {thread.unread && <span className="sr-only">Unread</span>}
                  </div>
                  <h3 className={`break-words text-base leading-6 text-gray-900 [overflow-wrap:anywhere] ${thread.unread ? 'font-bold' : 'font-semibold'}`}>{thread.title}</h3>
                  <p className="line-clamp-2 break-words text-sm leading-5 text-gray-500">{thread.snippet || thread.body}</p>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500">
                    <span className="font-medium text-gray-700">{discussionAuthor(thread, admin)}</span>
                    <span title={thread.lastActivityAt || thread.createdAt}>{formatRelativeDate(thread.lastActivityAt || thread.createdAt)}</span>
                    {(thread.type === 'question' || !thread.type) && <span>{Number(thread.answerCount || 0)} {Number(thread.answerCount || 0) === 1 ? 'answer' : 'answers'}</span>}
                    <span>{Number(thread.commentCount || 0)} comments</span>
                    {meToo.count > 0 && <span>{meToo.count} me too</span>}
                    {thread.following && <span>Following</span>}
                  </div>
                </div>
              </Link>
            </li>
          );
        })}
      </ul>
      {loading && <div className="border-t border-gray-100 px-4 py-3 text-center text-xs text-gray-500" role="status">Refreshing posts…</div>}
    </div>
  );
}
