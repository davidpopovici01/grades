import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  adminDownloadSubmissionFile,
  adminGetSubAssignment,
  adminGetSubmission,
  adminGetSubmissionFileText,
  adminListSubAssignmentSubmissions,
} from '../api';
import { formatSize, isViewable } from '../format';
import { buttonClass, cardClass, selectClass, textButtonClass, widePageClass } from '../ui';

// MAX_INLINE_BYTES caps automatic inline loading: larger viewable files (big
// .txt/.csv/.json uploads allowed by generic-file assignments) require an
// explicit click, so opening Scan Code never pulls hundreds of MB into <pre>s.
const MAX_INLINE_BYTES = 512 * 1024;

// fetchDetail loads a submission's file list plus the text of every reasonably
// sized viewable file, cached per submission id so flipping back and forth is
// instant.
function fetchDetail(cache, submission) {
  if (!cache.has(submission.id)) {
    const promise = adminGetSubmission(submission.id)
      .then(async (data) => {
        const sub = data?.submission || {};
        const files = data?.files || sub.files || [];
        const withText = await Promise.all(
          files.map(async (f) => {
            if (!isViewable(f.name)) return { ...f, text: null, tooLarge: false };
            if (f.size > MAX_INLINE_BYTES) return { ...f, text: null, tooLarge: true };
            const text = await adminGetSubmissionFileText(submission.id, f.name).catch(() => null);
            return { ...f, text, tooLarge: false };
          })
        );
        return { submission: sub, files: withText };
      })
      .catch((err) => {
        cache.delete(submission.id);
        throw err;
      });
    cache.set(submission.id, promise);
  }
  return cache.get(submission.id);
}

// AdminSubmissionScan is a quick-scan view: one student's latest submission at
// a time, all viewable files already open, with prev/next navigation for
// flipping through the whole roster.
export function AdminSubmissionScan() {
  const { id } = useParams();
  const navigate = useNavigate();
  const [assignment, setAssignment] = useState(null);
  const [students, setStudents] = useState(null);
  const [index, setIndex] = useState(0);
  const [detail, setDetail] = useState(null);
  const [error, setError] = useState(null);
  const cacheRef = useRef(new Map());

  useEffect(() => {
    if (!sessionStorage.getItem('adminToken')) {
      navigate('/admin/login');
      return;
    }
    Promise.all([adminGetSubAssignment(id), adminListSubAssignmentSubmissions(id)])
      .then(([a, s]) => {
        setAssignment(a?.assignment || null);
        setStudents((s?.students || []).filter((st) => st.latestSubmission));
      })
      .catch((err) => {
        if (err.status === 401) {
          sessionStorage.removeItem('adminToken');
          navigate('/admin/login');
          return;
        }
        setError(err.message);
      });
  }, [id, navigate]);

  const student = students?.[index] || null;
  const submissionId = student?.latestSubmission?.id || null;

  // Clear the shown detail when the current submission changes. This is a
  // state adjustment during render, kept out of the effect below.
  const [prevSubmissionId, setPrevSubmissionId] = useState(null);
  if (submissionId !== prevSubmissionId) {
    setPrevSubmissionId(submissionId);
    setDetail(null);
  }

  // Load the current student's submission, prefetch the neighbours, and reset
  // the scroll position so each student starts at the top of their code.
  useEffect(() => {
    if (!students || !student) return;
    let cancelled = false;
    fetchDetail(cacheRef.current, student.latestSubmission)
      .then((d) => {
        if (!cancelled) setDetail(d);
      })
      .catch((err) => {
        if (!cancelled) setError(err.message);
      });
    for (const n of [index + 1, index - 1]) {
      const neighbour = students[n];
      if (neighbour) fetchDetail(cacheRef.current, neighbour.latestSubmission).catch(() => {});
    }
    window.scrollTo(0, 0);
    return () => {
      cancelled = true;
    };
  }, [students, student, index]);

  // Arrow keys (and vim-style j/k) flip between students.
  useEffect(() => {
    if (!students || students.length === 0) return undefined;
    const onKey = (e) => {
      const tag = e.target?.tagName;
      if (tag === 'SELECT' || tag === 'INPUT' || tag === 'TEXTAREA') return;
      if (e.key === 'ArrowRight' || e.key === 'j') {
        setIndex((i) => Math.min(i + 1, students.length - 1));
      } else if (e.key === 'ArrowLeft' || e.key === 'k') {
        setIndex((i) => Math.max(i - 1, 0));
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [students]);

  if (error && !assignment) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50 px-4">
        <div className="text-center">
          <div className="text-red-600 mb-2">Failed to load assignment</div>
          <div className="text-sm text-gray-500">{error}</div>
        </div>
      </div>
    );
  }

  if (!assignment || !students) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50">
        <div className="text-gray-500">Loading...</div>
      </div>
    );
  }

  const navButtonClass = buttonClass;

  return (
    <div className="min-h-screen bg-gray-50">
      <div className="sticky top-0 z-10 border-b border-gray-200 bg-white shadow-sm">
        <div className={`${widePageClass} space-y-2 py-3`}>
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:gap-3">
            <div className="flex min-w-0 items-center gap-3">
              <Link
                to={`/admin/submissions/${id}`}
                className={`${textButtonClass} shrink-0`}
              >
                &larr; Back
              </Link>
              <span className="min-w-0 break-words text-sm font-medium text-gray-700 sm:truncate">{assignment.title}</span>
            </div>
            <div className="flex w-full min-w-0 flex-col gap-2 sm:ml-auto sm:w-auto sm:flex-row sm:flex-wrap sm:items-center">
              <select
                value={index}
                onChange={(e) => setIndex(Number(e.target.value))}
                className={`${selectClass} sm:w-auto sm:max-w-56`}
              >
                {students.map((s, i) => (
                  <option key={s.studentId} value={i}>
                    {s.firstName} {s.lastName} ({s.username})
                  </option>
                ))}
              </select>
              <div className="flex flex-wrap items-center gap-2">
                <button onClick={() => setIndex((i) => i - 1)} disabled={index === 0} className={navButtonClass}>
                  &lsaquo; Prev
                </button>
                <span className="whitespace-nowrap text-xs text-gray-400">
                  {index + 1} / {students.length}
                </span>
                <button
                  onClick={() => setIndex((i) => i + 1)}
                  disabled={index >= students.length - 1}
                  className={navButtonClass}
                >
                  Next &rsaquo;
                </button>
                <span className="hidden text-xs text-gray-400 lg:inline">&larr; &rarr; to flip</span>
              </div>
            </div>
          </div>
          {student && (
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-semibold text-gray-900">
                {student.firstName} {student.lastName}
              </span>
              <span className="text-xs text-gray-400">{student.username}</span>
              <span className="text-xs text-gray-500">
                {new Date(student.latestSubmission.submittedAt).toLocaleString()}
              </span>
              {student.latestSubmission.isLate && (
                <span className="px-1.5 py-0.5 rounded bg-amber-50 text-amber-700 text-xs font-medium">
                  late · cap {student.latestSubmission.capPercent}%
                </span>
              )}
              <span
                className={`text-xs font-medium ${student.publicFailed > 0 ? 'text-amber-700' : 'text-green-700'}`}
              >
                public {student.publicPassed}/{student.publicPassed + student.publicFailed}
              </span>
              <span
                className={`text-xs font-medium ${student.secretFailed > 0 ? 'text-amber-700' : 'text-green-700'}`}
              >
                secret {student.secretPassed}/{student.secretPassed + student.secretFailed}
              </span>
            </div>
          )}
        </div>
      </div>

      <main className={`${widePageClass} space-y-4 py-6`}>
        {error && (
          <div className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700">
            {error}
          </div>
        )}
        {students.length === 0 ? (
          <div className={`${cardClass} px-4 py-12 text-center text-gray-500 sm:px-6`}>
            No submissions yet.
          </div>
        ) : !detail ? (
          <div className="py-12 text-center text-gray-400">Loading...</div>
        ) : detail.files.length === 0 ? (
          <div className={`${cardClass} px-4 py-12 text-center text-gray-500 sm:px-6`}>
            This submission has no files.
          </div>
        ) : (
          detail.files.map((f) => (
            <ScanFileCard
              key={f.name}
              submissionId={detail.submission.id}
              file={f}
              onError={setError}
            />
          ))
        )}
      </main>
    </div>
  );
}

function ScanFileCard({ submissionId, file, onError }) {
  const [text, setText] = useState(file.text);
  const [loading, setLoading] = useState(false);
  const viewable = isViewable(file.name);

  const loadInline = () => {
    setLoading(true);
    adminGetSubmissionFileText(submissionId, file.name)
      .then((t) => setText(t))
      .catch((err) => onError(err.message))
      .finally(() => setLoading(false));
  };

  return (
    <div className={`${cardClass} overflow-hidden`}>
      <div className="flex flex-wrap items-center gap-2 border-b border-gray-100 px-4 py-2">
        <code className="min-w-0 break-all text-sm text-gray-800">{file.name}</code>
        <span className="whitespace-nowrap text-xs text-gray-400">{formatSize(file.size)}</span>
        <button
          onClick={() =>
            adminDownloadSubmissionFile(submissionId, file.name).catch((err) => onError(err.message))
          }
          className={`${textButtonClass} ml-auto text-xs`}
        >
          Download
        </button>
      </div>
      {text !== null ? (
        <pre className="overflow-x-auto whitespace-pre-wrap break-all p-4 font-mono text-xs text-gray-800">
          {text}
        </pre>
      ) : (
        <div className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm text-gray-400">
          {viewable ? (
            file.tooLarge ? (
              <>
                <span>Large file — not loaded automatically.</span>
                <button
                  onClick={loadInline}
                  disabled={loading}
                  className={`${textButtonClass} text-xs`}
                >
                  {loading ? 'Loading...' : 'View Inline'}
                </button>
              </>
            ) : (
              'Could not load this file inline — use Download.'
            )
          ) : (
            'This file type cannot be viewed inline — use Download.'
          )}
        </div>
      )}
    </div>
  );
}
