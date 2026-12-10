import { DiscussionBoard } from './DiscussionBoard';
import { DiscussionLoading } from './DiscussionUI';

export function Discussion({ course, user, coursesLoaded = false }) {
  if (!course && !coursesLoaded) return <DiscussionLoading label="Loading your courses…" />;
  if (!course) return <div className="rounded-xl border border-gray-200 bg-white p-12 text-center text-sm text-gray-500">No published courses are available for discussion.</div>;
  const readOnly = Boolean(user?.username === 'demo' || user?.demo || user?.isDemo || user?.readOnly || course?.readOnly);
  return (
    <>
      {readOnly && <p className="mb-4 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-800">You are using the read-only demo. You can browse discussions, but posting, voting, following, and other changes are disabled.</p>}
      <DiscussionBoard course={course} readOnly={readOnly} />
    </>
  );
}
