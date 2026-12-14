import { useCallback, useEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { adminListCourses, adminListStudents, adminResetPassword, adminUnpublishCourse } from '../api';
import { courseKey, useCourseSelection } from '../hooks/useCourseSelection';
import { buttonClass, cardClass, dangerTextButtonClass, textButtonClass, widePageClass } from '../ui';
import { AdminNav } from './AdminNav';

function formatPercent(value) {
  if (value === null || value === undefined || isNaN(value)) return '—';
  return `${value.toFixed(1)}%`;
}

const FLAG_STYLE = {
  missing: 'bg-red-50 text-red-700',
  cheat: 'bg-red-100 text-red-800',
  late: 'bg-amber-50 text-amber-700',
  redo: 'bg-orange-50 text-orange-700',
  pass: 'bg-green-50 text-green-700',
};

function FlagChip({ flag }) {
  return (
    <span className={`px-1 py-0.5 rounded text-[10px] font-medium ${FLAG_STYLE[flag] || 'bg-gray-100 text-gray-600'}`}>
      {flag}
    </span>
  );
}

function GradeCell({ cell }) {
  if (!cell) {
    return <span className="text-gray-300">—</span>;
  }
  // Follow the student overview: missing/redo mean "needs action" only while
  // pending (no score, or below the pass threshold) — computed server-side.
  const flags = (cell.flags || []).filter((f) => {
    if (f !== 'missing' && f !== 'redo') return true;
    return cell.pending?.[f] === true;
  });
  return (
    <div className="flex flex-col items-center gap-0.5">
      <span className="text-xs text-gray-700">{cell.label || '—'}</span>
      {flags.length > 0 && (
        <span className="flex flex-wrap justify-center gap-0.5">
          {flags.map((f) => <FlagChip key={f} flag={f} />)}
        </span>
      )}
    </div>
  );
}

// AdminCourseView keeps the /admin/courses/:courseYearId/:termId deep-link
// route working: it syncs the URL course into the shared selection and
// renders the same detail the Overview page shows.
export function AdminCourseView() {
  const { courseYearId, termId } = useParams();
  const [courses, setCourses] = useState(null);
  const { selectedKey, setSelectedKey } = useCourseSelection(
    courses,
    `${courseYearId}-${termId}`
  );
  const navigate = useNavigate();

  useEffect(() => {
    adminListCourses()
      .then((data) => setCourses(data?.courses || []))
      .catch(() => {});
  }, []);

  const handleSelectCourse = (key) => {
    const course = (courses || []).find((c) => courseKey(c) === key);
    if (course) {
      setSelectedKey(key);
      navigate(`/admin/courses/${course.courseYearId}/${course.termId}`);
    }
  };

  return (
    <div className="min-h-screen bg-gray-50">
      <AdminNav courses={courses} selectedKey={selectedKey} onSelectCourse={handleSelectCourse} wide />
      <AdminCourseDetail
        key={`${courseYearId}-${termId}`}
        courseYearId={parseInt(courseYearId, 10)}
        termId={parseInt(termId, 10)}
      />
    </div>
  );
}

// AdminCourseDetail shows the grades and accounts tables for one course. It
// is used by both the Overview page (selected via the header dropdown) and
// the deep-link route above.
export function AdminCourseDetail({ courseYearId, termId, onUnpublished }) {
  const [students, setStudents] = useState(null);
  const [assignments, setAssignments] = useState([]);
  const [courseInfo, setCourseInfo] = useState(null);
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [resetResult, setResetResult] = useState(null);
  const [unpublishing, setUnpublishing] = useState(false);
  const navigate = useNavigate();

  const load = useCallback(() => {
    const token = sessionStorage.getItem('adminToken');
    if (!token) {
      navigate('/admin/login');
      return Promise.resolve();
    }
    return adminListStudents(courseYearId, termId)
      .then((data) => {
        setStudents(data.students || []);
        setAssignments(data.assignments || []);
        setCourseInfo({
          courseName: data.courseName,
          courseYearName: data.courseYearName,
          termName: data.termName,
          publishedAt: data.publishedAt,
        });
      })
      .catch((err) => {
        if (err.status === 401) {
          sessionStorage.removeItem('adminToken');
          navigate('/admin/login');
          return;
        }
        setError(err.message);
      });
  }, [courseYearId, termId, navigate]);

  useEffect(() => {
    load().finally(() => setLoading(false));
  }, [load]);

  const handleRefresh = () => {
    setRefreshing(true);
    load().finally(() => setRefreshing(false));
  };

  const handleResetPassword = async (student) => {
    if (!window.confirm(`Reset password for ${student.firstName} ${student.lastName}?`)) return;
    try {
      const result = await adminResetPassword(student.studentId);
      setResetResult(result);
    } catch (err) {
      setError(err.message);
    }
  };

  const handleUnpublish = async () => {
    if (!window.confirm('Unpublish this course? This removes it and all student snapshots from the portal.')) return;
    setUnpublishing(true);
    try {
      await adminUnpublishCourse(courseYearId, termId);
      if (onUnpublished) {
        onUnpublished();
      } else {
        navigate('/admin');
      }
    } catch (err) {
      setError(err.message);
    } finally {
      setUnpublishing(false);
    }
  };

  if (loading) {
    return (
      <main className={`${widePageClass} py-6`}>
        <div className="py-20 text-center text-gray-500">Loading...</div>
      </main>
    );
  }

  if (error) {
    return (
      <main className={`${widePageClass} py-6`}>
        <div className="py-20 text-center">
          <div className="mb-2 text-red-600">Failed to load students</div>
          <div className="text-sm text-gray-500">{error}</div>
        </div>
      </main>
    );
  }

  // Show the most recent assignments on the left (the server sends oldest first).
  const orderedAssignments = [...assignments].reverse();

  return (
    <main className={`${widePageClass} space-y-6 py-6`}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="text-sm text-gray-500">
          {courseInfo?.publishedAt
            ? `Grades published ${new Date(courseInfo.publishedAt).toLocaleString()} — if this looks old, run grades publish on your laptop.`
            : ''}
        </div>
        <div className="flex flex-wrap items-center gap-2 sm:gap-3">
          <button
            onClick={handleRefresh}
            disabled={refreshing}
            className={buttonClass}
          >
            {refreshing ? 'Refreshing...' : 'Refresh'}
          </button>
          <button
            onClick={handleUnpublish}
            disabled={unpublishing}
            className={dangerTextButtonClass}
          >
            {unpublishing ? 'Unpublishing...' : 'Unpublish Course'}
          </button>
        </div>
      </div>

      {resetResult && (
        <div className="rounded-lg border border-green-200 bg-green-50 p-4 text-sm">
          <div className="font-medium text-green-900">Password reset for {resetResult.username}</div>
          <div className="mt-1 text-green-700">
            Temporary password: <code className="rounded border border-green-200 bg-white px-2 py-0.5">{resetResult.temporaryPassword}</code>
          </div>
          <button
            onClick={() => setResetResult(null)}
            className="mt-2 inline-flex min-h-11 items-center text-xs text-green-600 hover:text-green-800 sm:min-h-9"
          >
            Dismiss
          </button>
        </div>
      )}

      <div className={`${cardClass} overflow-hidden`}>
        <div className="border-b border-gray-100 px-4 py-4 sm:px-6">
          <h2 className="font-semibold text-gray-800">Grades Overview</h2>
        </div>
        {students.length === 0 ? (
          <div className="px-4 py-12 text-center text-gray-500 sm:px-6">No students published in this course.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="min-w-full border-collapse text-sm">
              <thead className="bg-gray-50 text-gray-600">
                <tr>
                  <th className="sticky left-0 z-30 min-w-40 bg-gray-50 px-4 py-3 text-left font-medium">Student</th>
                  <th className="whitespace-nowrap px-3 py-3 text-center font-medium">Final</th>
                  {orderedAssignments.map((a) => (
                    <th key={a.id} className="min-w-24 px-3 py-3 text-center font-medium" title={`${a.title} (${a.categoryName}, ${a.maxPoints} pts)`}>
                      <div className="mx-auto max-w-28 truncate">{a.title}</div>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {students.map((student) => (
                  <tr key={student.studentId}>
                    <td className="sticky left-0 z-20 bg-white px-4 py-2">
                      <div className="whitespace-nowrap font-medium text-gray-900">
                        {student.firstName} {student.lastName}
                      </div>
                      <div className="mt-0.5 flex flex-wrap items-center gap-1">
                        {student.missing > 0 && (
                          <span className="rounded bg-red-50 px-1 py-0.5 text-[10px] font-medium text-red-700">
                            {student.missing} missing
                          </span>
                        )}
                        {student.redo > 0 && (
                          <span className="rounded bg-orange-50 px-1 py-0.5 text-[10px] font-medium text-orange-700">
                            {student.redo} redo
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 text-center">
                      <span className="font-medium text-gray-900">{formatPercent(student.weightedTotal)}</span>
                      {student.letterGrade && (
                        <span className="ml-1 text-xs text-gray-500">({student.letterGrade})</span>
                      )}
                      {(student.extraCreditEnabled === true || (student.extraCreditEnabled !== false && (student.bonusPoints || 0) > 0)) && (
                        <span className={`ml-1 ${(student.bonusPoints || 0) > 0 ? 'text-green-600' : 'text-gray-400'}`}>
                          (+{Number(Number(student.bonusPoints || 0).toFixed(1)).toString()})
                        </span>
                      )}
                    </td>
                    {orderedAssignments.map((a) => (
                      <td key={a.id} className="whitespace-nowrap px-3 py-2 text-center">
                        <GradeCell cell={student.grades?.[a.id]} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className={`${cardClass} overflow-hidden`}>
        <div className="border-b border-gray-100 px-4 py-4 sm:px-6">
          <h2 className="font-semibold text-gray-800">Accounts</h2>
        </div>
        {students.length === 0 ? (
          <div className="px-4 py-12 text-center text-gray-500 sm:px-6">No students published in this course.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[36rem] text-sm">
              <thead className="bg-gray-50 text-gray-600">
                <tr>
                  <th className="px-4 py-3 text-left font-medium sm:px-6">Student</th>
                  <th className="px-4 py-3 text-left font-medium sm:px-6">Username</th>
                  <th className="px-4 py-3 text-right font-medium sm:px-6"></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-100">
                {students.map((student) => (
                  <tr key={student.studentId}>
                    <td className="px-4 py-3 sm:px-6">
                      <div className="font-medium text-gray-900">
                        {student.firstName} {student.lastName}
                      </div>
                      {student.chineseName && (
                        <div className="text-xs text-gray-400">{student.chineseName}</div>
                      )}
                    </td>
                    <td className="whitespace-nowrap px-4 py-3 text-gray-600 sm:px-6">{student.username || '—'}</td>
                    <td className="whitespace-nowrap px-4 py-3 text-right sm:px-6">
                      <button
                        onClick={() => handleResetPassword(student)}
                        className={textButtonClass}
                      >
                        Reset Password
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </main>
  );
}
