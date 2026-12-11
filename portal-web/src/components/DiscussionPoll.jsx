import { useState } from 'react';
import { discussionError, formatDiscussionDate } from '../discussionFormat';
import { discussionPrimaryButtonClass } from './DiscussionUI';

export function DiscussionPoll({ poll, threadId, admin, readOnly, onVote }) {
  const options = poll?.options || [];
  const initiallySelected = poll?.selectedOptionIds || options.filter((option) => option.selected || option.voted).map((option) => option.id) || [];
  const [selected, setSelected] = useState(initiallySelected);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [now] = useState(() => Date.now());
  if (!poll) return null;
  const opened = !poll.opensAt || new Date(poll.opensAt).getTime() <= now;
  const closed = Boolean(poll.closesAt && new Date(poll.closesAt).getTime() <= now);
  const hasVoted = Boolean(poll.hasVoted || poll.voted || initiallySelected.length);
  const canVote = !admin && !readOnly && opened && !closed && (!hasVoted || poll.allowRevote);
  const showResults = admin || poll.resultsVisible || poll.resultVisibility === 'always'
    || (poll.resultVisibility === 'after_vote' && hasVoted)
    || (poll.resultVisibility === 'after_close' && closed);
  const total = Number(poll.totalVotes || options.reduce((sum, option) => sum + Number(option.voteCount ?? option.count ?? 0), 0));

  const toggle = (optionId) => {
    setSelected((current) => {
      const exists = current.some((id) => String(id) === String(optionId));
      if (poll.multipleChoice) return exists ? current.filter((id) => String(id) !== String(optionId)) : [...current, optionId];
      return [optionId];
    });
  };

  const vote = async () => {
    if (!selected.length) {
      setError('Choose at least one answer.');
      return;
    }
    setSaving(true);
    setError('');
    try {
      await onVote(threadId, selected);
    } catch (err) {
      setError(discussionError(err, 'Your vote could not be saved.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className="mt-5 rounded-xl border border-violet-200 bg-violet-50/40 p-4" aria-labelledby={`poll-${threadId}`}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 id={`poll-${threadId}`} className="font-semibold text-gray-900">Class poll</h3>
          <p className="mt-1 text-xs text-gray-600">{poll.multipleChoice ? 'Choose one or more answers.' : 'Choose one answer.'} Votes are identified to your teacher; classmates only see permitted totals.</p>
        </div>
        <span className="rounded-full bg-violet-100 px-2 py-1 text-xs font-medium text-violet-800">{closed ? 'Closed' : opened ? 'Open' : 'Not open yet'}</span>
      </div>
      {(poll.opensAt || poll.closesAt) && <p className="mt-2 text-xs text-gray-500">{poll.opensAt && `Opens ${formatDiscussionDate(poll.opensAt)}`}{poll.opensAt && poll.closesAt && ' · '}{poll.closesAt && `Closes ${formatDiscussionDate(poll.closesAt)}`}</p>}

      {canVote ? (
        <fieldset className="mt-4 space-y-2">
          <legend className="sr-only">Poll choices</legend>
          {options.map((option) => (
            <label key={option.id} className="flex cursor-pointer items-start gap-3 rounded-lg border border-gray-200 bg-white px-3 py-2.5 text-sm hover:border-violet-300">
              <input type={poll.multipleChoice ? 'checkbox' : 'radio'} name={`poll-${threadId}`} checked={selected.some((id) => String(id) === String(option.id))} onChange={() => toggle(option.id)} className="mt-0.5" />
              <span>{option.text || option.label}</span>
            </label>
          ))}
          <button type="button" onClick={vote} disabled={saving} className={`${discussionPrimaryButtonClass} mt-2`}>{saving ? 'Saving vote…' : hasVoted ? 'Change my vote' : 'Submit vote'}</button>
        </fieldset>
      ) : !showResults ? (
        <div className="mt-4 rounded-lg border border-gray-200 bg-white p-4 text-sm text-gray-600">
          {hasVoted ? 'Your vote was recorded. Results will be available when the teacher’s visibility setting allows.' : !opened ? 'Voting has not opened yet.' : closed ? 'This poll is closed.' : 'Voting is unavailable.'}
        </div>
      ) : null}

      {showResults && (
        <div className="mt-4 space-y-3" aria-live="polite">
          {options.map((option) => {
            const count = Number(option.voteCount ?? option.count ?? 0);
            const percentage = Number(option.percentage ?? (total ? (count / total) * 100 : 0));
            const chosen = initiallySelected.some((id) => String(id) === String(option.id));
            return (
              <div key={option.id}>
                <div className="mb-1 flex items-center justify-between gap-3 text-sm">
                  <span className="text-gray-800">{option.text || option.label}{chosen && <span className="ml-2 text-xs font-medium text-violet-700">Your vote</span>}</span>
                  <span className="shrink-0 text-xs text-gray-500">{count} · {Math.round(percentage)}%</span>
                </div>
                <div className="h-2 overflow-hidden rounded-full bg-violet-100" role="meter" aria-valuenow={Math.round(percentage)} aria-valuemin={0} aria-valuemax={100} aria-label={`${option.text || option.label}: ${Math.round(percentage)} percent`}>
                  <div className="h-full rounded-full bg-violet-600" style={{ width: `${Math.min(100, Math.max(0, percentage))}%` }} />
                </div>
              </div>
            );
          })}
          <p className="text-xs text-gray-500">{total} {total === 1 ? 'vote' : 'votes'}{poll.participantCount !== undefined && ` · ${poll.participantCount} participants`}</p>
        </div>
      )}

      {admin && Array.isArray(poll.identifiedVotes) && poll.identifiedVotes.length > 0 && (
        <details className="mt-4 rounded-lg border border-violet-200 bg-white p-3 text-sm">
          <summary className="cursor-pointer font-medium text-gray-700">Identified votes (teacher only)</summary>
          <ul className="mt-2 space-y-1 text-xs text-gray-600">{poll.identifiedVotes.map((vote, index) => <li key={`${vote.studentId}-${vote.optionId}-${index}`}>{vote.name || vote.displayName || vote.username || `Student ${vote.studentId}`}: {options.find((option) => String(option.id) === String(vote.optionId))?.text || 'Choice'}</li>)}</ul>
        </details>
      )}
      {error && <p className="mt-3 text-sm text-red-600" role="alert">{error}</p>}
    </section>
  );
}
