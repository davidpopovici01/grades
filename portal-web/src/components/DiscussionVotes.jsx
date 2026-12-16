import { reactionState } from '../discussionFormat';
import { discussionButtonClass } from './DiscussionUI';

export function DiscussionVotes({ item, question = false, admin = false, readOnly = false, onVote }) {
  if (readOnly || item.teacher || (!admin && item.mine)) return null;
  const upvote = reactionState(item, 'upvote');
  const downvote = reactionState(item, 'downvote');
  const voteClass = (active, negative = false) => `${discussionButtonClass} ${active ? negative ? 'border-red-300 bg-red-50 text-red-700' : 'border-blue-300 bg-blue-50 text-blue-700' : ''}`;

  return (
    <>
      {question && (
        <button type="button" onClick={() => onVote('upvote', !upvote.active)} aria-pressed={upvote.active} className={voteClass(upvote.active)}>
          Upvote{upvote.count > 0 ? ` · ${upvote.count}` : ''}
        </button>
      )}
      <button type="button" onClick={() => onVote('downvote', !downvote.active)} aria-pressed={downvote.active} className={voteClass(downvote.active, true)}>
        {admin ? 'Teacher downvote' : 'Downvote'}{downvote.count > 0 ? ` · ${downvote.count}` : ''}
      </button>
    </>
  );
}
