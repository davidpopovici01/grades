import { Link, useLocation } from 'react-router-dom';
import { discussionAuthor, discussionType, formatRelativeDate, reactionState } from '../discussionFormat';
import { DiscussionBadge, DiscussionEmpty } from './DiscussionUI';

function ThreadBadges({ thread }) {
  const question = thread.type === 'question' || !thread.type;
  const accepted = Boolean(thread.acceptedAnswerId || thread.resolved);
  return (
    <>
      {thread.unread && <DiscussionBadge tone="red"><span className="h-1.5 w-1.5 rounded-full bg-red-600" aria-hidden="true" />Unread</DiscussionBadge>}
      {accepted && <DiscussionBadge tone="green">✓ Accepted</DiscussionBadge>}
      {question && Number(thread.studentAnswerCount || 0) > 0 && <DiscussionBadge tone="green">Student answered</DiscussionBadge>}
      {question && Number(thread.teacherAnswerCount || 0) > 0 && <DiscussionBadge tone="amber">Teacher answered</DiscussionBadge>}
      {question && !accepted && Number(thread.answerCount || 0) === 0 && <DiscussionBadge tone="amber">Unanswered</DiscussionBadge>}
      {thread.pinned && <DiscussionBadge tone="amber">Pinned</DiscussionBadge>}
      {thread.private && <DiscussionBadge tone="violet">Private</DiscussionBadge>}
      {thread.endorsed && <DiscussionBadge tone="green">Endorsed</DiscussionBadge>}
      {thread.pending && <DiscussionBadge tone="amber">Pending</DiscussionBadge>}
      {thread.locked && <DiscussionBadge>Locked</DiscussionBadge>}
      {thread.hidden && <DiscussionBadge tone="red">Hidden</DiscussionBadge>}
      {thread.deleted && <DiscussionBadge tone="red">Deleted</DiscussionBadge>}
      {thread.scheduledAt && new Date(thread.scheduledAt) > new Date() && <DiscussionBadge tone="blue">Scheduled</DiscussionBadge>}
    </>
  );
}

export function DiscussionList({ threads, admin, loading, onNew, readOnly, selectedThreadId }) {
  const location = useLocation();
  if (!loading && threads.length === 0) {
    return (
      <DiscussionEmpty
        title="No posts match this view"
        action={!readOnly && <button type="button" onClick={onNew} className="min-h-11 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 sm:min-h-9">Start a discussion</button>}
      />
    );
  }

  return (
    <div className="shrink-0 overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm">
      <ul className="divide-y divide-gray-100" aria-label="Discussion posts">
        {threads.map((thread) => {
          const meToo = reactionState(thread, 'meToo');
          const accepted = Boolean(thread.acceptedAnswerId || thread.resolved);
          const selected = String(thread.id) === String(selectedThreadId || '');
          return (
            <li key={thread.id} className="relative">
              <Link
                to={{ pathname: `${admin ? '/admin' : ''}/discussion/${thread.id}`, search: location.search }}
                aria-current={selected ? 'page' : undefined}
                className={`relative block min-w-0 px-4 py-3 transition sm:px-5 ${accepted ? 'bg-gray-50 text-gray-600 hover:bg-gray-100' : thread.unread ? 'bg-red-50/40 hover:bg-red-50/70' : 'bg-white hover:bg-blue-50/40'} ${selected ? 'z-10 ring-2 ring-inset ring-blue-500' : ''}`}
              >
                <span className={`absolute inset-y-0 left-0 w-1 ${accepted ? 'bg-emerald-500' : thread.unread ? 'bg-red-500' : 'bg-transparent'}`} aria-hidden="true" />
                <div className="space-y-1.5">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <DiscussionBadge tone={thread.type === 'announcement' ? 'amber' : thread.type === 'poll' ? 'violet' : 'blue'}>{discussionType(thread)}</DiscussionBadge>
                    {thread.category?.name && <DiscussionBadge>{thread.category.name}</DiscussionBadge>}
                    {!thread.category?.name && thread.categoryName && <DiscussionBadge>{thread.categoryName}</DiscussionBadge>}
                    <ThreadBadges thread={thread} />
                  </div>
                  <h3 className={`break-words text-sm leading-5 [overflow-wrap:anywhere] sm:text-[15px] ${thread.unread ? 'font-bold' : 'font-semibold'} ${accepted ? 'text-gray-600' : 'text-gray-900'}`}>{thread.title}</h3>
                  <p className="line-clamp-2 break-words text-xs leading-5 text-gray-500">{thread.snippet || thread.body}</p>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500">
                    <span className="font-medium text-gray-600">{discussionAuthor(thread, admin)}</span>
                    {admin && thread.anonymous && <DiscussionBadge tone="violet">Anonymous to classmates</DiscussionBadge>}
                    <span title={thread.lastActivityAt || thread.createdAt}>{formatRelativeDate(thread.lastActivityAt || thread.createdAt)}</span>
                    {(thread.type === 'question' || !thread.type) && <span>{Number(thread.answerCount || 0)} {Number(thread.answerCount || 0) === 1 ? 'answer' : 'answers'}</span>}
                    {Number(thread.commentCount || 0) > 0 && <span>{Number(thread.commentCount)} comments</span>}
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
