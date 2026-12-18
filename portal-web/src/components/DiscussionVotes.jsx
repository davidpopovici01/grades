import { reactionState } from '../discussionFormat';
import { discussionButtonClass } from './DiscussionUI';

export function DiscussionVotes({ item, question = false, admin = false, readOnly = false, onVote }) {
  const upvote = reactionState(item, 'upvote');
  const downvote = reactionState(item, 'downvote');
  if (readOnly || item.teacher || (!admin && item.mine)) {
    return <span className="rounded-lg bg-gray-50 px-3 py-1.5 text-xs text-gray-600">{question ? `Upvote · ${upvote.count} · Downvote · ${downvote.count}` : `Downvote · ${downvote.count}`}</span>;
  }
  const voteClass = (active, negative = false) => `${discussionButtonClass} ${active ? negative ? 'border-red-300 bg-red-50 text-red-700' : 'border-blue-300 bg-blue-50 text-blue-700' : ''}`;

  return (
    <>
      {question && (
        <button type="button" onClick={() => onVote('upvote', !upvote.active)} aria-pressed={upvote.active} aria-label={`Upvote, ${upvote.count}`} className={voteClass(upvote.active)}>
          ▲ Upvote · {upvote.count}
        </button>
      )}
      <button type="button" onClick={() => onVote('downvote', !downvote.active)} aria-pressed={downvote.active} aria-label={`${admin ? 'Teacher downvote' : 'Downvote'}, ${downvote.count}`} className={voteClass(downvote.active, true)}>
        ▼ {admin ? 'Teacher downvote' : 'Downvote'} · {downvote.count}
      </button>
    </>
  );
}
