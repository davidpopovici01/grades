import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { getDiscussionKarma } from '../api';
import { discussionError } from '../discussionFormat';
import { KARMA_EARN_RULES, KARMA_LOSS_RULES, formatKarmaPoints, karmaCount } from '../discussionKarma';
import { DiscussionError, DiscussionLoading, discussionButtonClass } from './DiscussionUI';
import { cardClass } from '../ui';

const number = (value) => Number(value || 0).toLocaleString();

function KarmaBreakdown({ student, rules }) {
  return (
    <div className="space-y-5">
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {[['Earned', number(student.earned)], ['Lost', number(student.lost)], ['Net before minimum', number(student.net)], ['Displayed karma', number(student.karma)]].map(([label, value]) => (
          <div key={label} className="rounded-lg bg-gray-50 p-3">
            <dt className="text-xs text-gray-500">{label}</dt>
            <dd className="mt-1 text-lg font-semibold text-gray-900">{value}</dd>
          </div>
        ))}
      </dl>
      {[
        ['Earned points', KARMA_EARN_RULES, student.earnedByRule, false],
        ['Lost points', KARMA_LOSS_RULES, student.lostByRule, true],
      ].map(([title, fields, pointsByRule, loss]) => (
        <section key={title}>
          <h3 className="text-sm font-semibold text-gray-900">{title}</h3>
          <div className="mt-2 divide-y divide-gray-100 rounded-lg border border-gray-200">
            {fields.map((rule) => (
              <div key={rule.key} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1 px-3 py-2 text-sm sm:grid-cols-[minmax(0,1fr)_90px_90px_90px] sm:items-center">
                <span className="min-w-0 text-gray-700">{rule.label}</span>
                <span className="text-right font-medium text-gray-900 sm:order-last">{formatKarmaPoints(pointsByRule?.[rule.key], loss)}</span>
                <span className="text-xs text-gray-500">Count: {number(karmaCount(student, rule.count))}</span>
                <span className="text-right text-xs text-gray-500 sm:text-left">{rule.key === 'restrictionPenalty' ? 'chosen by teacher' : `${formatKarmaPoints(rules?.[rule.key], loss)} each`}</span>
              </div>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

function OwnKarma({ student, publicStudent, rules }) {
  if (!student) return null;
  const currentThreshold = Number(student.levelThreshold || 0);
  const nextThreshold = Number(student.nextLevelThreshold || 0);
  const interval = nextThreshold - currentThreshold;
  const progress = interval > 0 ? Math.max(0, Math.min(100, ((Number(student.karma || 0) - currentThreshold) / interval) * 100)) : 0;
  const publicRank = publicStudent?.rank ?? student.rank;
  return (
    <section className={`${cardClass} p-4 sm:p-5`} aria-labelledby="my-karma-heading">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <h2 id="my-karma-heading" className="text-lg font-semibold text-gray-900">My karma</h2>
          <p className="mt-1 text-sm text-gray-600">Level {number(student.level)} · {student.title}</p>
          <p className="mt-1 text-xs text-gray-500">Public leaderboard: {number(publicStudent?.karma ?? student.karma)} karma · Rank {number(publicRank)}</p>
        </div>
        <div className="text-left sm:text-right">
          <p className="text-3xl font-bold text-gray-900">{number(student.karma)}</p>
          <p className="text-xs text-gray-500">All-time karma</p>
        </div>
      </div>
      <dl className="mt-4 grid grid-cols-3 gap-3 text-sm">
        <div><dt className="text-xs text-gray-500">Earned</dt><dd className="mt-1 font-semibold text-emerald-700">{number(student.earned)}</dd></div>
        <div><dt className="text-xs text-gray-500">Lost</dt><dd className="mt-1 font-semibold text-red-700">{number(student.lost)}</dd></div>
        <div><dt className="text-xs text-gray-500">To next level</dt><dd className="mt-1 font-semibold text-gray-900">{number(student.pointsToNextLevel)}</dd></div>
      </dl>
      <div className="mt-3 h-2 overflow-hidden rounded-full bg-gray-100" role="progressbar" aria-label="Progress to next level" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(progress)}>
        <div className="h-full rounded-full bg-blue-600" style={{ width: `${progress}%` }} />
      </div>
      <p className="mt-2 text-xs text-gray-500">Next level at {number(student.nextLevelThreshold)} karma</p>
      <details className="mt-4 border-t border-gray-100 pt-4">
        <summary className="min-h-11 cursor-pointer py-2 text-sm font-medium text-blue-700 sm:min-h-9">Scoring breakdown</summary>
        <div className="mt-3"><KarmaBreakdown student={student} rules={rules} /></div>
      </details>
    </section>
  );
}

const leaderboardFields = [
  ['questions', 'Questions'],
  ['answers', 'Answers'],
  ['acceptedAnswers', 'Accepted'],
  ['helpfulReceived', 'Helpful'],
];

function Leaderboard({ rows, currentStudentId }) {
  return (
    <section className={`${cardClass} overflow-hidden`} aria-labelledby="karma-leaderboard-heading">
      <div className="border-b border-gray-200 px-4 py-4 sm:px-5">
        <h2 id="karma-leaderboard-heading" className="font-semibold text-gray-900">Leaderboard</h2>
        <p className="mt-1 text-xs text-gray-500">All-time · {rows.length} students</p>
      </div>
      <div className="divide-y divide-gray-100 lg:hidden">
        {rows.map((student) => {
          const current = String(student.studentId) === String(currentStudentId);
          return (
            <article key={student.studentId} aria-current={current ? 'true' : undefined} className={`p-4 ${current ? 'bg-blue-50' : ''}`}>
              <div className="flex items-start gap-3">
                <span className="w-8 shrink-0 text-lg font-semibold text-gray-500">#{number(student.rank)}</span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="break-words font-semibold text-gray-900">{student.name}</h3>
                    {current && <span className="rounded bg-blue-100 px-1.5 py-0.5 text-xs font-medium text-blue-800">You</span>}
                  </div>
                  <p className="mt-1 text-sm text-gray-600">Level {number(student.level)} · {student.title}</p>
                </div>
                <div className="shrink-0 text-right"><p className="text-xl font-bold text-gray-900">{number(student.karma)}</p><p className="text-xs text-gray-500">karma</p></div>
              </div>
              <dl className="mt-3 grid grid-cols-2 gap-x-4 gap-y-2 text-sm sm:grid-cols-4">
                {leaderboardFields.map(([key, label]) => <div key={key} className="flex justify-between gap-2"><dt className="text-gray-500">{label}</dt><dd className="font-medium text-gray-800">{number(student[key])}</dd></div>)}
              </dl>
            </article>
          );
        })}
      </div>
      <div className="hidden max-w-full overflow-x-auto lg:block">
        <table className="min-w-[960px] w-full divide-y divide-gray-200 text-sm">
          <thead className="bg-gray-50"><tr>{['Rank', 'Name', 'Level', 'Title', 'Karma', 'Questions', 'Answers', 'Accepted', 'Helpful'].map((label) => <th key={label} scope="col" className="whitespace-nowrap px-3 py-3 text-left text-xs font-semibold text-gray-600">{label}</th>)}</tr></thead>
          <tbody className="divide-y divide-gray-100">
            {rows.map((student) => {
              const current = String(student.studentId) === String(currentStudentId);
              return (
                <tr key={student.studentId} aria-current={current ? 'true' : undefined} className={current ? 'bg-blue-50' : 'hover:bg-gray-50'}>
                  <td className="whitespace-nowrap px-3 py-3 font-medium text-gray-600">{number(student.rank)}</td>
                  <td className="px-3 py-3 font-medium text-gray-900"><span className="break-words">{student.name}</span>{current && <span className="ml-2 rounded bg-blue-100 px-1.5 py-0.5 text-xs text-blue-800">You</span>}</td>
                  <td className="whitespace-nowrap px-3 py-3 text-gray-600">{number(student.level)}</td>
                  <td className="whitespace-nowrap px-3 py-3 text-gray-600">{student.title}</td>
                  <td className="whitespace-nowrap px-3 py-3 font-semibold text-gray-900">{number(student.karma)}</td>
                  {leaderboardFields.map(([key]) => <td key={key} className="whitespace-nowrap px-3 py-3 text-gray-600">{number(student[key])}</td>)}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {rows.length === 0 && <p className="p-8 text-center text-sm text-gray-500">No students are on this course roster.</p>}
    </section>
  );
}

function KarmaRules({ rules, levels }) {
  return (
    <details className={`${cardClass} p-4 sm:p-5`}>
      <summary className="min-h-11 cursor-pointer py-2 text-sm font-semibold text-gray-900 sm:min-h-9">How karma works</summary>
      <div className="mt-4 space-y-5">
        <div className="grid gap-5 lg:grid-cols-2">
          {[
            ['Earn', KARMA_EARN_RULES, false],
            ['Lose', KARMA_LOSS_RULES, true],
          ].map(([title, fields, loss]) => (
            <section key={title}>
              <h3 className="text-sm font-semibold text-gray-900">{title}</h3>
              <dl className="mt-2 divide-y divide-gray-100 rounded-lg border border-gray-200">
                {fields.map((rule) => <div key={rule.key} className="flex items-start justify-between gap-4 px-3 py-2 text-sm"><dt className="text-gray-600">{rule.label}</dt><dd className="shrink-0 font-medium text-gray-900">{rule.key === 'restrictionPenalty' ? 'Chosen by teacher' : formatKarmaPoints(rules?.[rule.key], loss)}</dd></div>)}
              </dl>
            </section>
          ))}
        </div>
        <section className="text-sm text-gray-600">
          <h3 className="font-semibold text-gray-900">Limits and reversal</h3>
          <ul className="mt-2 list-disc space-y-1 pl-5">
            <li>A question receives the threshold penalty at {number(rules?.downvoteThreshold)} student downvotes.</li>
            <li>Displayed karma starts at a minimum of {number(rules?.minimumDisplayedKarma)}; earned and lost points are shown before that minimum.</li>
            <li>Pending, scheduled, hidden, or deleted content earns no points until visible.</li>
            <li>Removing or switching a vote reverses its points. Reopening or replacing an accepted answer reverses acceptance points.</li>
            <li>Self-interactions and teacher-authored content do not earn karma. Casting a downvote earns nothing.</li>
            <li>One poll, one Me too, and one reaction award apply per student and thread. Multiple emoji on one thread count once.</li>
            <li>The public student leaderboard excludes anonymous and private activity. Full totals are visible to the student and teacher.</li>
          </ul>
        </section>
        <section>
          <h3 className="text-sm font-semibold text-gray-900">Levels</h3>
          <dl className="mt-2 grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
            {levels.map((level) => <div key={level.level} className="rounded-lg bg-gray-50 px-3 py-2 text-sm"><dt className="font-medium text-gray-900">Level {number(level.level)} · {level.title}</dt><dd className="mt-1 text-xs text-gray-500">{number(level.threshold)} karma</dd></div>)}
          </dl>
          <p className="mt-3 text-sm text-gray-600">After the last named level, each additional {number(rules?.laterLevelInterval)} karma advances one level.</p>
        </section>
      </div>
    </details>
  );
}

export function DiscussionKarma({ course, user, admin = false, coursesLoaded = true, coursesError = '', onRetry }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const request = useRef(0);

  const load = useCallback(() => {
    if (!course) return Promise.resolve();
    const currentRequest = ++request.current;
    setData(null);
    setError('');
    return getDiscussionKarma(course, admin)
      .then((result) => { if (currentRequest === request.current) setData(result); })
      .catch((err) => { if (currentRequest === request.current) setError(discussionError(err, 'Could not load karma.')); });
  }, [course, admin]);

  useEffect(() => {
    Promise.resolve().then(load);
    return () => { request.current += 1; };
  }, [load]);

  useEffect(() => {
    const refresh = () => load();
    window.addEventListener('discussion-karma:changed', refresh);
    return () => window.removeEventListener('discussion-karma:changed', refresh);
  }, [load]);

  if (!course && !coursesLoaded) return <DiscussionLoading label="Loading your courses…" />;
  if (!course && coursesError) return <DiscussionError error={coursesError} onRetry={onRetry} />;
  if (!course) return <div className={`${cardClass} p-12 text-center text-sm text-gray-500`}>No published courses are available for discussion.</div>;

  const currentStudentId = data?.self?.studentId ?? user?.studentId;
  return (
    <div className="min-w-0 space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-xl font-bold tracking-tight text-gray-900 sm:text-2xl">Karma leaderboard</h1>
          <p className="mt-1 text-sm text-gray-500">All-time course participation</p>
        </div>
        <Link to={admin ? '/admin/discussion' : '/discussion'} className={`${discussionButtonClass} self-start sm:self-auto`}>Back to Class Q&amp;A</Link>
      </div>
      {error && <DiscussionError error={error} onRetry={load} />}
      {!data && !error ? <DiscussionLoading label="Calculating karma…" /> : data && (
        <>
          {!admin && <OwnKarma student={data.self} publicStudent={data.publicSelf} rules={data.rules} />}
          <Leaderboard rows={data.leaderboard} currentStudentId={currentStudentId} />
          <KarmaRules rules={data.rules} levels={data.levels} />
          {admin && (
            <section className={`${cardClass} p-4 sm:p-5`} aria-labelledby="student-karma-breakdowns">
              <h2 id="student-karma-breakdowns" className="font-semibold text-gray-900">Student scoring breakdowns</h2>
              <div className="mt-3 divide-y divide-gray-100">
                {data.leaderboard.map((student) => (
                  <details key={student.studentId} className="py-2">
                    <summary className="min-h-11 cursor-pointer py-2 text-sm sm:min-h-9"><span className="font-medium text-gray-900">{student.name}</span><span className="ml-2 text-gray-500">{number(student.karma)} karma · {number(student.earned)} earned · {number(student.lost)} lost</span></summary>
                    <div className="pb-4 pt-2"><KarmaBreakdown student={student} rules={data.rules} /></div>
                  </details>
                ))}
              </div>
            </section>
          )}
        </>
      )}
    </div>
  );
}
