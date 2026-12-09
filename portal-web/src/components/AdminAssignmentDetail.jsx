import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  adminGetSubAssignment,
  adminListCourses,
  adminUploadSubTest,
  adminDeleteSubTest,
  adminListSubAssignmentSubmissions,
  adminRunSubTests,
  adminGetSubmission,
  adminDeleteSubmission,
  adminDownloadSubmissionFile,
  adminGetSubmissionFileText,
  adminGetSubTestFile,
  adminUpdateSubTest,
  adminGetSampleFiles,
  adminGetSampleFile,
  adminPutSampleFile,
  adminDeleteSampleFile,
  adminRunSample,
  adminGetBasecodeFiles,
  adminGetBasecodeFile,
  adminPutBasecodeFile,
  adminDeleteBasecodeFile,
  adminRunPlagiarism,
  adminGetPlagiarism,
  adminDownloadPlagReport,
  adminDownloadSubmissionsZip,
  adminCreateSession,
  adminGetSubQueue,
  adminUploadAssignmentResources,
  adminDownloadAssignmentResource,
  adminDeleteAssignmentResource,
} from '../api';
import { formatSize, isViewable } from '../format';
import { useCourseSelection } from '../hooks/useCourseSelection';
import { AdminNav } from './AdminNav';
import { TestRunStatus } from './TestRunStatus';

function filenamesList(value) {
  if (Array.isArray(value)) return value;
  return (value || '').split('\n').map((s) => s.trim()).filter(Boolean);
}

// similarity may arrive as 0-1 or 0-100 depending on the backend export.
function similarityPercent(value) {
  if (value === null || value === undefined || isNaN(value)) return 0;
  return value <= 1 ? value * 100 : value;
}

function VisibilityBadge({ visibility }) {
  const secret = visibility === 'secret';
  return (
    <span
      className={`px-2 py-0.5 rounded-full text-xs font-medium ${
        secret ? 'bg-purple-50 text-purple-700' : 'bg-gray-100 text-gray-600'
      }`}
    >
      {secret ? 'secret' : 'public'}
    </span>
  );
}

export function AdminAssignmentDetail() {
  const { id } = useParams();
  const assignmentId = parseInt(id, 10);
  const navigate = useNavigate();

  const [assignment, setAssignment] = useState(null);
  const [courses, setCourses] = useState(null);
  const { selectedKey, setSelectedKey } = useCourseSelection(courses);
  const [tests, setTests] = useState([]);
  const [resources, setResources] = useState([]);
  const [students, setStudents] = useState(null);
  const [queue, setQueue] = useState(null);
  const [plag, setPlag] = useState(null);
  const [diffPlag, setDiffPlag] = useState(null);
  const [plagTool, setPlagTool] = useState('jplag');
  const [error, setError] = useState(null);
  const [notice, setNotice] = useState(null);
  const [loadFailed, setLoadFailed] = useState(false);

  const [testFiles, setTestFiles] = useState([]);
  const [resourceFiles, setResourceFiles] = useState([]);
  const [uploadingResources, setUploadingResources] = useState(false);
  const [testVisibility, setTestVisibility] = useState('public');
  const [testView, setTestView] = useState({});
  const [testEdit, setTestEdit] = useState({});
  const [testSaving, setTestSaving] = useState(null);
  const [sampleFiles, setSampleFiles] = useState(null);
  const [sampleEditor, setSampleEditor] = useState(null);
  const [sampleSaving, setSampleSaving] = useState(false);
  const [sampleUploading, setSampleUploading] = useState(false);
  const [sampleResults, setSampleResults] = useState(null);
  const [sampleRunning, setSampleRunning] = useState(false);
  const [basecodeFiles, setBasecodeFiles] = useState(null);
  const [basecodeEditor, setBasecodeEditor] = useState(null);
  const [basecodeSaving, setBasecodeSaving] = useState(false);
  const [uploadingTest, setUploadingTest] = useState(false);
  const [runningAll, setRunningAll] = useState(false);
  const [runningStudent, setRunningStudent] = useState(null);
  const [plagStarting, setPlagStarting] = useState(false);
  const [expanded, setExpanded] = useState({});
  const testFileInputRef = useRef(null);
  const resourceFileInputRef = useRef(null);
  const sampleFileInputRef = useRef(null);
  const queueWasActive = useRef(false);
  const expandedRef = useRef(expanded);
  useEffect(() => {
    expandedRef.current = expanded;
  }, [expanded]);

  // refreshExpanded re-fetches the given [studentId, detail] entries in place
  // so an open row keeps showing live test-run states.
  const refreshExpanded = useCallback((entries) => {
    for (const [sid, detail] of entries) {
      const subId = detail?.submission?.id;
      if (!subId) continue;
      adminGetSubmission(subId)
        .then((data) =>
          setExpanded((prev) =>
            prev[sid] && prev[sid] !== 'loading' ? { ...prev, [sid]: data } : prev
          )
        )
        .catch(() => {});
    }
  }, []);

  const handleAuthError = useCallback(
    (err) => {
      if (err.status === 401) {
        sessionStorage.removeItem('adminToken');
        navigate('/admin/login');
        return true;
      }
      return false;
    },
    [navigate]
  );

  const loadAssignment = useCallback(
    () =>
      adminGetSubAssignment(assignmentId).then((data) => {
        setAssignment(data?.assignment || null);
        setTests(data?.tests || []);
        setResources(data?.resources || []);
      }),
    [assignmentId]
  );

  const loadStudents = useCallback(
    () =>
      adminListSubAssignmentSubmissions(assignmentId).then((data) => {
        setStudents(data?.students || []);
      }),
    [assignmentId]
  );

  const loadPlagiarism = useCallback(
    () =>
      adminGetPlagiarism(assignmentId, 'jplag')
        .then((data) => setPlag(data || null))
        .catch(() => {}),
    [assignmentId]
  );

  const loadDiffPlag = useCallback(
    () =>
      adminGetPlagiarism(assignmentId, 'diff')
        .then((data) => setDiffPlag(data || null))
        .catch(() => {}),
    [assignmentId]
  );

  const loadSample = useCallback(
    () =>
      adminGetSampleFiles(assignmentId)
        .then((data) => setSampleFiles(data?.files || []))
        .catch(() => {}),
    [assignmentId]
  );

  const loadBasecode = useCallback(
    () =>
      adminGetBasecodeFiles(assignmentId)
        .then((data) => setBasecodeFiles(data?.files || []))
        .catch(() => {}),
    [assignmentId]
  );

  useEffect(() => {
    if (!sessionStorage.getItem('adminToken')) {
      navigate('/admin/login');
      return;
    }
    Promise.all([loadAssignment(), loadStudents(), loadPlagiarism(), loadDiffPlag(), loadSample(), loadBasecode()]).catch((err) => {
      if (handleAuthError(err)) return;
      setLoadFailed(true);
      setError(err.message);
    });
  }, [navigate, loadAssignment, loadStudents, loadPlagiarism, loadDiffPlag, loadSample, loadBasecode, handleAuthError]);

  useEffect(() => {
    adminListCourses()
      .then((data) => setCourses(data?.courses || []))
      .catch(() => {});
  }, []);

  // Poll the worker queue; while it is active, refresh the grid so running
  // spinners and finished results show up live.
  useEffect(() => {
    let cancelled = false;
    const poll = () => {
      adminGetSubQueue()
        .then((data) => {
          if (cancelled) return;
          setQueue(data);
          const active = (data?.depth || 0) + (data?.running || 0) > 0;
          if (active) {
            loadStudents();
          }
          if (queueWasActive.current && !active) {
            loadPlagiarism();
            loadDiffPlag();
            // Final refresh of any open submission details now that the
            // queue has drained.
            refreshExpanded(
              Object.entries(expandedRef.current).filter(([, d]) => d && d !== 'loading')
            );
          }
          queueWasActive.current = active;
        })
        .catch(() => {});
    };
    poll();
    const timer = setInterval(poll, 5000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [loadStudents, loadPlagiarism, loadDiffPlag, refreshExpanded]);

  // While an expanded submission detail has queued/running test runs, poll it
  // every 3 s until all of its runs reach a terminal state.
  useEffect(() => {
    const active = Object.entries(expanded).filter(
      ([, detail]) =>
        detail &&
        detail !== 'loading' &&
        (detail.runs || []).some((r) => r.status === 'queued' || r.status === 'running')
    );
    if (active.length === 0) return undefined;
    const timer = setInterval(() => refreshExpanded(active), 3000);
    return () => clearInterval(timer);
  }, [expanded, refreshExpanded]);

  // While a plagiarism run of either tool is queued/running, poll its status.
  const plagRunning = plag?.run?.status === 'queued' || plag?.run?.status === 'running';
  const diffRunning = diffPlag?.run?.status === 'queued' || diffPlag?.run?.status === 'running';
  useEffect(() => {
    if (!plagRunning && !diffRunning) return undefined;
    const timer = setInterval(() => {
      loadPlagiarism();
      loadDiffPlag();
    }, 4000);
    return () => clearInterval(timer);
  }, [plagRunning, diffRunning, loadPlagiarism, loadDiffPlag]);

  const uploadResources = async () => {
    if (resourceFiles.length === 0) {
      setError('Choose at least one resource file.');
      return;
    }
    setUploadingResources(true);
    setError(null);
    setNotice(null);
    try {
      const data = await adminUploadAssignmentResources(assignmentId, resourceFiles);
      setResourceFiles([]);
      if (resourceFileInputRef.current) resourceFileInputRef.current.value = '';
      await loadAssignment();
      const uploaded = data?.uploaded || [];
      const failed = data?.failed || [];
      if (uploaded.length > 0) {
        setNotice(`Uploaded ${uploaded.length} resource${uploaded.length === 1 ? '' : 's'}.`);
      }
      if (failed.length > 0) {
        setError(`Some uploads failed — ${failed.map((file) => `${file.name}: ${file.error}`).join('; ')}`);
      }
    } catch (err) {
      setError(err.message);
    } finally {
      setUploadingResources(false);
    }
  };

  const downloadResource = (file) => {
    setError(null);
    adminDownloadAssignmentResource(assignmentId, file.name)
      .catch((err) => setError(err.message));
  };

  const deleteResource = (file) => {
    if (!window.confirm(`Delete resource "${file.name}"?`)) return;
    setError(null);
    setNotice(null);
    adminDeleteAssignmentResource(assignmentId, file.name)
      .then(() => loadAssignment())
      .then(() => setNotice(`Deleted "${file.name}".`))
      .catch((err) => setError(err.message));
  };

  const uploadTest = async () => {
    if (testFiles.length === 0) {
      setError('Choose at least one harness file.');
      return;
    }
    setUploadingTest(true);
    setError(null);
    setNotice(null);
    const failures = [];
    let uploaded = 0;
    try {
      for (const file of testFiles) {
        try {
          await adminUploadSubTest(assignmentId, file, testVisibility);
          uploaded += 1;
        } catch (err) {
          failures.push(`${file.name}: ${err.message}`);
        }
      }
      setTestFiles([]);
      if (testFileInputRef.current) testFileInputRef.current.value = '';
      setTestVisibility('public');
      await loadAssignment();
      if (uploaded > 0) setNotice(`Uploaded ${uploaded} test${uploaded === 1 ? '' : 's'}.`);
      if (failures.length > 0) setError(`Some uploads failed — ${failures.join('; ')}`);
    } catch (err) {
      setError(err.message);
    } finally {
      setUploadingTest(false);
    }
  };

  const deleteTest = (test) => {
    if (!window.confirm(`Delete test "${test.name}"?`)) return;
    setError(null);
    setNotice(null);
    adminDeleteSubTest(assignmentId, test.id)
      .then(() => loadAssignment())
      .catch((err) => setError(err.message));
  };

  const toggleTestView = (test) => {
    if (testView[test.id]) {
      setTestView((prev) => {
        const next = { ...prev };
        delete next[test.id];
        return next;
      });
      return;
    }
    setTestView((prev) => ({ ...prev, [test.id]: true }));
    adminGetSubTestFile(assignmentId, test.id)
      .then((text) => setTestView((prev) => ({ ...prev, [test.id]: text })))
      .catch((err) => {
        setTestView((prev) => {
          const next = { ...prev };
          delete next[test.id];
          return next;
        });
        setError(err.message);
      });
  };

  const startTestEdit = (test) => {
    const open = (text) => setTestEdit((prev) => ({
      ...prev,
      [test.id]: { content: text, filename: test.filename || test.name },
    }));
    if (typeof testView[test.id] === 'string') {
      open(testView[test.id]);
      return;
    }
    adminGetSubTestFile(assignmentId, test.id)
      .then((text) => {
        setTestView((prev) => ({ ...prev, [test.id]: text }));
        open(text);
      })
      .catch((err) => setError(err.message));
  };

  const cancelTestEdit = (test) => {
    setTestEdit((prev) => {
      const next = { ...prev };
      delete next[test.id];
      return next;
    });
  };

  const saveTestEdit = (test) => {
    const edit = testEdit[test.id];
    if (!edit) return;
    const filename = edit.filename.trim();
    if (!filename) {
      setError('Give the test file a name.');
      return;
    }
    const { content } = edit;
    setTestSaving(test.id);
    setError(null);
    setNotice(null);
    adminUpdateSubTest(assignmentId, test.id, content, filename)
      .then(() => {
        setTestView((prev) => ({ ...prev, [test.id]: content }));
        cancelTestEdit(test);
        setNotice(`Test "${filename}" saved.`);
        return loadAssignment();
      })
      .catch((err) => setError(err.message))
      .finally(() => setTestSaving(null));
  };

  const uploadSampleFiles = async (files) => {
    if (files.length === 0) return;
    setSampleUploading(true);
    setError(null);
    setNotice(null);
    const failures = [];
    let uploaded = 0;
    try {
      for (const file of files) {
        try {
          const content = await file.text();
          await adminPutSampleFile(assignmentId, file.name, content);
          uploaded += 1;
        } catch (err) {
          failures.push(`${file.name}: ${err.message}`);
        }
      }
      if (sampleFileInputRef.current) sampleFileInputRef.current.value = '';
      await loadSample();
      if (uploaded > 0) setNotice(`Uploaded ${uploaded} sample file${uploaded === 1 ? '' : 's'}.`);
      if (failures.length > 0) setError(`Some uploads failed — ${failures.join('; ')}`);
    } catch (err) {
      setError(err.message);
    } finally {
      setSampleUploading(false);
    }
  };

  const editSampleFile = (file) => {
    setError(null);
    adminGetSampleFile(assignmentId, file.name)
      .then((text) => setSampleEditor({ name: file.name, content: text, isNew: false }))
      .catch((err) => setError(err.message));
  };

  const saveSampleFile = () => {
    if (!sampleEditor || !sampleEditor.name.trim()) {
      setError('Give the sample file a name.');
      return;
    }
    setSampleSaving(true);
    setError(null);
    setNotice(null);
    adminPutSampleFile(assignmentId, sampleEditor.name.trim(), sampleEditor.content)
      .then(() => {
        setSampleEditor(null);
        setNotice('Sample file saved.');
        return loadSample();
      })
      .catch((err) => setError(err.message))
      .finally(() => setSampleSaving(false));
  };

  const deleteSampleFile = (file) => {
    if (!window.confirm(`Delete sample file "${file.name}"?`)) return;
    setError(null);
    setNotice(null);
    adminDeleteSampleFile(assignmentId, file.name)
      .then(() => {
        if (sampleEditor?.name === file.name) setSampleEditor(null);
        return loadSample();
      })
      .catch((err) => setError(err.message));
  };

  const runSample = () => {
    setSampleRunning(true);
    setError(null);
    setNotice(null);
    adminRunSample(assignmentId)
      .then((data) => setSampleResults(data?.results || []))
      .catch((err) => setError(err.message))
      .finally(() => setSampleRunning(false));
  };

  const editBasecodeFile = (file) => {
    setError(null);
    adminGetBasecodeFile(assignmentId, file.name)
      .then((text) => setBasecodeEditor({ name: file.name, content: text, isNew: false }))
      .catch((err) => setError(err.message));
  };

  const saveBasecodeFile = () => {
    if (!basecodeEditor || !basecodeEditor.name.trim()) {
      setError('Give the base code file a name.');
      return;
    }
    setBasecodeSaving(true);
    setError(null);
    setNotice(null);
    adminPutBasecodeFile(assignmentId, basecodeEditor.name.trim(), basecodeEditor.content)
      .then(() => {
        setBasecodeEditor(null);
        setNotice('Base code file saved.');
        return loadBasecode();
      })
      .catch((err) => setError(err.message))
      .finally(() => setBasecodeSaving(false));
  };

  const deleteBasecodeFile = (file) => {
    if (!window.confirm(`Delete base code file "${file.name}"?`)) return;
    setError(null);
    setNotice(null);
    adminDeleteBasecodeFile(assignmentId, file.name)
      .then(() => {
        if (basecodeEditor?.name === file.name) setBasecodeEditor(null);
        return loadBasecode();
      })
      .catch((err) => setError(err.message));
  };

  const runAll = () => {
    setRunningAll(true);
    setError(null);
    setNotice(null);
    adminRunSubTests(assignmentId)
      .then((data) => setNotice(`Queued ${data?.queued ?? 0} test run(s). Results appear when the queue drains.`))
      .catch((err) => setError(err.message))
      .finally(() => setRunningAll(false));
  };

  const runForStudent = (studentId) => {
    setRunningStudent(studentId);
    setError(null);
    setNotice(null);
    adminRunSubTests(assignmentId, studentId)
      .then((data) => setNotice(`Queued ${data?.queued ?? 0} test run(s).`))
      .catch((err) => setError(err.message))
      .finally(() => setRunningStudent(null));
  };

  const toggleExpand = (student) => {
    const sid = student.studentId;
    if (expanded[sid]) {
      setExpanded((prev) => {
        const next = { ...prev };
        delete next[sid];
        return next;
      });
      return;
    }
    if (!student.latestSubmission) return;
    setExpanded((prev) => ({ ...prev, [sid]: 'loading' }));
    adminGetSubmission(student.latestSubmission.id)
      .then((data) => setExpanded((prev) => ({ ...prev, [sid]: data })))
      .catch((err) => {
        setError(err.message);
        setExpanded((prev) => {
          const next = { ...prev };
          delete next[sid];
          return next;
        });
      });
  };

  const deleteSubmission = (studentId, submissionId) => {
    if (!window.confirm('Delete this submission? This removes the submission and its files and cannot be undone.')) return;
    setError(null);
    setNotice(null);
    adminDeleteSubmission(submissionId)
      .then(() => {
        // Collapse the now-deleted expanded row, then refresh the grid.
        setExpanded((prev) => {
          const next = { ...prev };
          delete next[studentId];
          return next;
        });
        return loadStudents();
      })
      .catch((err) => setError(err.message));
  };

  const viewPlagReport = () => {
    setError(null);
    adminCreateSession()
      .then(() => {
        const reportURL = `${window.location.origin}/api/admin/submissions/assignments/${assignmentId}/plagiarism/report`;
        window.open(`${window.location.origin}/overview?file=${encodeURIComponent(reportURL)}`, '_blank');
      })
      .catch((err) => setError(err.message));
  };

  const startPlagiarism = (tool) => {
    setPlagStarting(true);
    setError(null);
    setNotice(null);
    adminRunPlagiarism(assignmentId, tool)
      .then(() => {
        setNotice(tool === 'diff' ? 'Diff check queued.' : 'Plagiarism check queued.');
        return tool === 'diff' ? loadDiffPlag() : loadPlagiarism();
      })
      .catch((err) => setError(err.message))
      .finally(() => setPlagStarting(false));
  };

  if (loadFailed) {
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

  const inputClass =
    'px-3 py-2 border border-gray-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500';
  // JPlag is unavailable for generic file submissions; the diff check covers them.
  const isFilesAssignment = assignment.language === 'files';
  const activePlagTool = isFilesAssignment ? 'diff' : plagTool;
  const activePlag = activePlagTool === 'diff' ? diffPlag : plag;
  const activePlagStatus = activePlag?.run?.status;
  const pairs = [...(activePlag?.pairs || [])].sort(
    (a, b) => similarityPercent(b.similarity) - similarityPercent(a.similarity)
  );

  return (
    <div className="min-h-screen bg-gray-50">
      <AdminNav
        courses={courses}
        selectedKey={selectedKey}
        onSelectCourse={setSelectedKey}
        crumb={assignment.title}
      />
      <main className="max-w-5xl mx-auto px-4 py-6 space-y-4">
        {error && (
          <div className="text-sm text-red-700 bg-red-50 border border-red-200 px-3 py-2 rounded-lg">
            {error}
          </div>
        )}
        {notice && (
          <div className="text-sm text-green-700 bg-green-50 border border-green-200 px-3 py-2 rounded-lg">
            {notice}
          </div>
        )}

        <div className="bg-white rounded-xl border border-gray-200 p-6 shadow-sm space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-lg font-semibold text-gray-900">{assignment.title}</h2>
              <span
                className={`px-2 py-0.5 rounded-full text-xs font-medium ${
                  assignment.language === 'python'
                    ? 'bg-green-50 text-green-700'
                    : 'bg-blue-50 text-blue-700'
                }`}
              >
                {assignment.language}
              </span>
              {!assignment.isOpen && (
                <span className="px-2 py-0.5 rounded-full text-xs font-medium bg-gray-100 text-gray-500">
                  Closed
                </span>
              )}
            </div>
            <Link
              to="/admin/submissions"
              state={{ editId: assignmentId }}
              className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition"
            >
              Edit
            </Link>
          </div>
          <div className="text-sm text-gray-500">
            {assignment.dueAt ? `Due ${new Date(assignment.dueAt).toLocaleString()}` : 'No due date'}
            {' · '}Late cap {assignment.lateCapPercent}%
            {' · '}Max {formatSize(assignment.maxFileBytes)} per file, {formatSize(assignment.maxTotalBytes)} total
          </div>
          <div className="flex flex-wrap items-center gap-1">
            <span className="text-xs text-gray-400 mr-1">Required files:</span>
            {filenamesList(assignment.expectedFilenames).map((name) => (
              <code key={name} className="px-1.5 py-0.5 bg-gray-50 border border-gray-200 rounded text-xs text-gray-700">
                {name}
              </code>
            ))}
          </div>
          {assignment.instructions && (
            <p className="text-sm text-gray-600 whitespace-pre-wrap">{assignment.instructions}</p>
          )}
        </div>

        <div className="bg-white rounded-xl border border-gray-200 shadow-sm overflow-hidden">
          <div className="px-6 py-4 border-b border-gray-100">
            <h2 className="font-semibold text-gray-800">Resources</h2>
            <p className="mt-1 text-xs text-gray-500">
              Specifications, rubrics, and other files for students to download and read. Maximum 100 MB per file.
            </p>
          </div>
          <div className="px-6 py-4 border-b border-gray-100 bg-gray-50 flex flex-wrap items-center gap-2">
            <input
              ref={resourceFileInputRef}
              type="file"
              multiple
              onChange={(e) => setResourceFiles(Array.from(e.target.files || []))}
              disabled={uploadingResources}
              className="text-sm text-gray-600"
            />
            <button
              onClick={uploadResources}
              disabled={uploadingResources || resourceFiles.length === 0}
              className="px-3 py-2 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
            >
              {uploadingResources ? 'Uploading...' : 'Upload Resources'}
            </button>
          </div>
          {resources.length === 0 ? (
            <div className="px-6 py-4 text-sm text-gray-400">No resources uploaded yet.</div>
          ) : (
            <div className="divide-y divide-gray-100">
              {resources.map((file) => (
                <div key={file.name} className="px-6 py-3 flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-center gap-2 min-w-0">
                    <code className="text-sm text-gray-900 break-all">{file.name}</code>
                    <span className="text-xs text-gray-400 whitespace-nowrap">
                      {formatSize(file.size)} · {new Date(file.modified).toLocaleDateString()}
                    </span>
                  </div>
                  <div className="flex items-center gap-3 shrink-0">
                    <button
                      onClick={() => downloadResource(file)}
                      className="text-sm text-blue-600 hover:text-blue-700 font-medium"
                    >
                      Download
                    </button>
                    <button
                      onClick={() => deleteResource(file)}
                      className="text-sm text-red-600 hover:text-red-700 font-medium"
                    >
                      Delete
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {(assignment.language === 'java' || assignment.language === 'python') && (
        <div className="bg-white rounded-xl border border-gray-200 shadow-sm overflow-hidden">
          <div className="px-6 py-4 border-b border-gray-100">
            <h2 className="font-semibold text-gray-800">Tests</h2>
          </div>
          <div className="px-6 py-4 border-b border-gray-100 bg-gray-50 space-y-3">
            <p className="text-xs text-gray-500">
              Harness contract: the file runs in a folder next to the student's submitted files
              (Java harnesses are compiled together with the student's <code>.java</code> files;
              Python harnesses are run with <code>python3</code>). It must print one line per
              check: <code className="font-mono">PASS: &lt;label&gt;</code> or{' '}
              <code className="font-mono">FAIL: &lt;label&gt;</code>. Public test results are
              visible to students; secret results are admin-only.
            </p>
            <details className="text-xs text-gray-500">
              <summary className="cursor-pointer text-blue-600 hover:text-blue-700 font-medium">
                Show example {assignment.language === 'java' ? 'Java' : 'Python'} harness
              </summary>
              {assignment.language === 'java' ? (
                <div className="mt-2 space-y-2">
                  <pre className="bg-white border border-gray-200 rounded p-2 overflow-x-auto font-mono">
{`// BasicTests.java — the file name must match the public class name.
// It is compiled together with the student's .java files.
public class BasicTests {
    public static void main(String[] args) {
        check("adds two numbers", Calculator.add(2, 3) == 5);
        check("handles negatives", Calculator.add(-1, 1) == 0);
    }

    static void check(String label, boolean condition) {
        System.out.println((condition ? "PASS: " : "FAIL: ") + label);
    }
}`}
                  </pre>
                  <p>Calls the student's code directly (here: a <code>Calculator</code> class with a static <code>add</code>). A compile error in the student's code counts as a failed run with the compiler output attached.</p>
                </div>
              ) : (
                <div className="mt-2 space-y-2">
                  <pre className="bg-white border border-gray-200 rounded p-2 overflow-x-auto font-mono">
{`# BasicTests.py — run with python3, next to the student's files
import calculator  # the student's calculator.py

def check(label, condition):
    print(("PASS: " if condition else "FAIL: ") + label)

check("adds two numbers", calculator.add(2, 3) == 5)
check("handles negatives", calculator.add(-1, 1) == 0)`}
                  </pre>
                  <p>Imports the student's module and calls their functions. Wrap risky calls in try/except if a student crash should count as one FAIL instead of aborting the whole harness.</p>
                </div>
              )}
            </details>
            <div className="flex flex-wrap items-center gap-2">
              <input
                ref={testFileInputRef}
                type="file"
                multiple
                accept={assignment.language === 'java' ? '.java' : '.py'}
                onChange={(e) => setTestFiles(Array.from(e.target.files || []))}
                disabled={uploadingTest}
                className="text-sm text-gray-600"
              />
              <label className="flex items-center gap-1 text-sm text-gray-700">
                <input
                  type="radio"
                  name="visibility"
                  checked={testVisibility === 'public'}
                  onChange={() => setTestVisibility('public')}
                />
                Public
              </label>
              <label className="flex items-center gap-1 text-sm text-gray-700">
                <input
                  type="radio"
                  name="visibility"
                  checked={testVisibility === 'secret'}
                  onChange={() => setTestVisibility('secret')}
                />
                Secret
              </label>
              <button
                onClick={uploadTest}
                disabled={uploadingTest || testFiles.length === 0}
                className="px-3 py-2 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
              >
                {uploadingTest ? 'Uploading...' : 'Upload Tests'}
              </button>
            </div>
          </div>
          {tests.length === 0 ? (
            <div className="px-6 py-4 text-sm text-gray-400">No tests uploaded yet.</div>
          ) : (
            <div className="divide-y divide-gray-100">
              {tests.map((test) => (
                <div key={test.id} className="px-6 py-3">
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex items-center gap-2 min-w-0">
                      <span className="text-sm font-medium text-gray-900 break-all">{test.filename || test.name}</span>
                      <VisibilityBadge visibility={test.visibility} />
                      <span className="text-xs text-gray-400">{formatSize(test.size)}</span>
                    </div>
                    <div className="flex items-center gap-3 shrink-0">
                      <button
                        onClick={() => toggleTestView(test)}
                        className="text-sm text-blue-600 hover:text-blue-700 font-medium"
                      >
                        {testView[test.id] ? 'Hide' : 'View'}
                      </button>
                      <button
                        onClick={() => startTestEdit(test)}
                        className="text-sm text-blue-600 hover:text-blue-700 font-medium"
                      >
                        Edit
                      </button>
                      <button
                        onClick={() => deleteTest(test)}
                        className="text-sm text-red-600 hover:text-red-700 font-medium"
                      >
                        Delete
                      </button>
                    </div>
                  </div>
                  {testEdit[test.id] !== undefined ? (
                    <div className="mt-2 space-y-2">
                      <label className="block text-xs font-medium text-gray-600">
                        Filename
                        <input
                          type="text"
                          value={testEdit[test.id].filename}
                          onChange={(e) => setTestEdit((prev) => ({
                            ...prev,
                            [test.id]: { ...prev[test.id], filename: e.target.value },
                          }))}
                          className={`${inputClass} mt-1 w-full font-mono`}
                        />
                      </label>
                      <textarea
                        rows={16}
                        value={testEdit[test.id].content}
                        onChange={(e) => setTestEdit((prev) => ({
                          ...prev,
                          [test.id]: { ...prev[test.id], content: e.target.value },
                        }))}
                        className="w-full text-xs bg-white border border-gray-300 rounded-lg p-3 font-mono text-gray-800 focus:outline-none focus:ring-2 focus:ring-blue-500"
                        spellCheck={false}
                      />
                      <div className="flex items-center gap-2">
                        <button
                          onClick={() => saveTestEdit(test)}
                          disabled={testSaving === test.id}
                          className="px-3 py-1.5 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
                        >
                          {testSaving === test.id ? 'Saving...' : 'Save'}
                        </button>
                        <button
                          onClick={() => cancelTestEdit(test)}
                          disabled={testSaving === test.id}
                          className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 disabled:opacity-50 transition"
                        >
                          Cancel
                        </button>
                        <span className="text-xs text-gray-400">Saving overwrites the harness file immediately.</span>
                      </div>
                    </div>
                  ) : (
                    testView[test.id] && (
                      <pre className="mt-2 max-h-96 overflow-auto text-xs bg-gray-50 border border-gray-200 rounded-lg p-3 whitespace-pre-wrap break-all font-mono text-gray-800">
                        {testView[test.id] === true ? 'Loading...' : testView[test.id]}
                      </pre>
                    )
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
        )}

        {(assignment.language === 'java' || assignment.language === 'python') && (
        <div className="bg-white rounded-xl border border-gray-200 shadow-sm overflow-hidden">
          <div className="px-6 py-4 border-b border-gray-100 flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-semibold text-gray-800">Sample Solution</h2>
            <div className="flex items-center gap-2">
              <label className={`px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition cursor-pointer ${sampleUploading ? 'opacity-50' : ''}`}>
                <input
                  ref={sampleFileInputRef}
                  type="file"
                  multiple
                  onChange={(e) => uploadSampleFiles(Array.from(e.target.files || []))}
                  disabled={sampleUploading}
                  className="hidden"
                />
                {sampleUploading ? 'Uploading...' : 'Upload Files'}
              </label>
              <button
                onClick={() => setSampleEditor({ name: '', content: '', isNew: true })}
                className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition"
              >
                Add File
              </button>
              <button
                onClick={runSample}
                disabled={sampleRunning || (sampleFiles || []).length === 0}
                className="px-3 py-1.5 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
              >
                {sampleRunning ? 'Running...' : 'Run Tests on Sample'}
              </button>
            </div>
          </div>
          <div className="px-6 py-3 border-b border-gray-100 bg-gray-50">
            <p className="text-xs text-gray-500">
              Files here act as a reference submission: "Run Tests on Sample" executes every test above
              against them and shows the full output, so you can verify your harnesses before students submit.
            </p>
          </div>
          {sampleEditor && (
            <div className="px-6 py-4 border-b border-gray-100 space-y-2">
              {sampleEditor.isNew ? (
                <input
                  type="text"
                  value={sampleEditor.name}
                  onChange={(e) => setSampleEditor((prev) => ({ ...prev, name: e.target.value }))}
                  placeholder={assignment.language === 'java' ? 'Welcome.java' : 'main.py'}
                  className={inputClass}
                />
              ) : (
                <code className="text-xs text-gray-700">{sampleEditor.name}</code>
              )}
              <textarea
                rows={14}
                value={sampleEditor.content}
                onChange={(e) => setSampleEditor((prev) => ({ ...prev, content: e.target.value }))}
                placeholder={assignment.language === 'java' ? 'public class Welcome { ... }' : '# sample solution'}
                className="w-full text-xs bg-white border border-gray-300 rounded-lg p-3 font-mono text-gray-800 focus:outline-none focus:ring-2 focus:ring-blue-500"
                spellCheck={false}
              />
              <div className="flex items-center gap-2">
                <button
                  onClick={saveSampleFile}
                  disabled={sampleSaving || !sampleEditor.name.trim()}
                  className="px-3 py-1.5 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
                >
                  {sampleSaving ? 'Saving...' : 'Save'}
                </button>
                <button
                  onClick={() => setSampleEditor(null)}
                  disabled={sampleSaving}
                  className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 disabled:opacity-50 transition"
                >
                  Cancel
                </button>
              </div>
            </div>
          )}
          {(sampleFiles || []).length === 0 ? (
            <div className="px-6 py-4 text-sm text-gray-400">No sample files yet.</div>
          ) : (
            <div className="divide-y divide-gray-100">
              {sampleFiles.map((file) => (
                <div key={file.name} className="px-6 py-3 flex items-center justify-between gap-3">
                  <div className="flex items-center gap-2 min-w-0">
                    <code className="text-sm text-gray-900 break-all">{file.name}</code>
                    <span className="text-xs text-gray-400">{formatSize(file.size)}</span>
                  </div>
                  <div className="flex items-center gap-3 shrink-0">
                    <button
                      onClick={() => editSampleFile(file)}
                      className="text-sm text-blue-600 hover:text-blue-700 font-medium"
                    >
                      Edit
                    </button>
                    <button
                      onClick={() => deleteSampleFile(file)}
                      className="text-sm text-red-600 hover:text-red-700 font-medium"
                    >
                      Delete
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
          {sampleResults && (
            <div className="px-6 py-4 border-t border-gray-100 space-y-2">
              <div className="text-xs font-semibold uppercase tracking-wide text-gray-500">
                Sample run results
              </div>
              {sampleResults.length === 0 ? (
                <div className="text-sm text-gray-400">No tests to run.</div>
              ) : (
                sampleResults.map((run) => (
                  <div key={run.testId} className="bg-white border border-gray-200 rounded-lg px-3 py-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-medium text-gray-900">{run.testName}</span>
                      <VisibilityBadge visibility={run.visibility} />
                      <TestRunStatus run={run} />
                    </div>
                    {run.output && (
                      <pre className="mt-2 max-h-48 overflow-auto text-xs bg-gray-50 border border-gray-100 rounded p-2 whitespace-pre-wrap break-all font-mono text-gray-800">
                        {run.output}
                      </pre>
                    )}
                  </div>
                ))
              )}
            </div>
          )}
        </div>
        )}

        <div className="bg-white rounded-xl border border-gray-200 shadow-sm overflow-hidden">
          <div className="px-6 py-4 border-b border-gray-100 flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-semibold text-gray-800">Submissions</h2>
            <div className="flex items-center gap-3">
              {queue && (
                <span className="text-xs text-gray-400">
                  Queue: {queue.depth} queued · {queue.running} running
                </span>
              )}
              <Link
                to={`/admin/submissions/${assignmentId}/scan`}
                className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition"
              >
                Scan Code
              </Link>
              <button
                onClick={loadStudents}
                className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition"
              >
                Refresh
              </button>
              <button
                onClick={() => adminDownloadSubmissionsZip(assignmentId).catch((err) => setError(err.message))}
                className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition"
              >
                Download All (zip)
              </button>
              {(assignment.language === 'java' || assignment.language === 'python') && (
                <button
                  onClick={runAll}
                  disabled={runningAll}
                  className="px-3 py-1.5 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
                >
                  {runningAll ? 'Queueing...' : 'Run All Tests'}
                </button>
              )}
            </div>
          </div>
          {students.length === 0 ? (
            <div className="px-6 py-12 text-center text-gray-500">No students in this course.</div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="bg-gray-50 text-gray-600">
                  <tr>
                    <th className="text-left px-6 py-3 font-medium">Student</th>
                    <th className="text-left px-6 py-3 font-medium">Latest Submission</th>
                    <th className="text-left px-6 py-3 font-medium">Public</th>
                    <th className="text-left px-6 py-3 font-medium">Secret</th>
                    <th className="text-right px-6 py-3 font-medium"></th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-100">
                  {students.map((student) => {
                    const detail = expanded[student.studentId];
                    return [
                      <tr key={student.studentId} className="align-top">
                        <td className="px-6 py-3">
                          <div className="flex items-center gap-2 font-medium text-gray-900">
                            {student.firstName} {student.lastName}
                            {student.running && (
                              <span
                                title="Tests running"
                                className="inline-block h-3.5 w-3.5 animate-spin rounded-full border-2 border-blue-600 border-t-transparent"
                              />
                            )}
                          </div>
                          <div className="text-xs text-gray-400">{student.username}</div>
                        </td>
                        <td className="px-6 py-3">
                          {student.latestSubmission ? (
                            <div className="flex items-center gap-2">
                              <span className="text-gray-600">
                                {new Date(student.latestSubmission.submittedAt).toLocaleString()}
                              </span>
                              {student.latestSubmission.isLate && (
                                <span className="px-1.5 py-0.5 rounded bg-amber-50 text-amber-700 text-xs font-medium">
                                  late · cap {student.latestSubmission.capPercent}%
                                </span>
                              )}
                            </div>
                          ) : (
                            <span className="text-gray-400">—</span>
                          )}
                        </td>
                        <td className="px-6 py-3">
                          {student.latestSubmission ? (
                            <span
                              title={`${student.publicPassed} passed, ${student.publicFailed} failed`}
                              className={`text-xs font-medium ${student.publicFailed > 0 ? 'text-amber-700' : 'text-green-700'}`}
                            >
                              {student.publicPassed} / {student.publicPassed + student.publicFailed}
                            </span>
                          ) : (
                            <span className="text-gray-400">—</span>
                          )}
                        </td>
                        <td className="px-6 py-3">
                          {student.latestSubmission ? (
                            <span
                              title={`${student.secretPassed} passed, ${student.secretFailed} failed`}
                              className={`text-xs font-medium ${student.secretFailed > 0 ? 'text-amber-700' : 'text-green-700'}`}
                            >
                              {student.secretPassed} / {student.secretPassed + student.secretFailed}
                            </span>
                          ) : (
                            <span className="text-gray-400">—</span>
                          )}
                          {student.untested && student.latestSubmission && (
                            <span className="ml-2 px-1.5 py-0.5 rounded bg-gray-100 text-gray-500 text-xs font-medium">
                              untested
                            </span>
                          )}
                        </td>
                        <td className="px-6 py-3 text-right whitespace-nowrap">
                          <button
                            onClick={() => runForStudent(student.studentId)}
                            disabled={!student.latestSubmission || runningStudent === student.studentId}
                            className="text-blue-600 hover:text-blue-700 text-sm font-medium disabled:opacity-40 mr-3"
                          >
                            {runningStudent === student.studentId ? 'Queueing...' : 'Run'}
                          </button>
                          {student.latestSubmission && (
                            <button
                              onClick={() => toggleExpand(student)}
                              className="text-gray-600 hover:text-gray-900 text-sm font-medium"
                            >
                              {detail ? 'Hide' : 'Details'}
                            </button>
                          )}
                        </td>
                      </tr>,
                      detail ? (
                        <tr key={`${student.studentId}-detail`} className="bg-gray-50">
                          <td colSpan={5} className="px-6 py-4">
                            {detail === 'loading' ? (
                              <div className="text-sm text-gray-400">Loading...</div>
                            ) : (
                              <SubmissionDetail
                                detail={detail}
                                onDelete={() => deleteSubmission(student.studentId, detail.submission?.id)}
                              />
                            )}
                          </td>
                        </tr>
                      ) : null,
                    ];
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="bg-white rounded-xl border border-gray-200 shadow-sm overflow-hidden">
          <div className="px-6 py-4 border-b border-gray-100 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-3">
              <h2 className="font-semibold text-gray-800">Plagiarism Check</h2>
              {!isFilesAssignment && (
                <div className="flex rounded-lg border border-gray-200 overflow-hidden text-xs font-medium">
                  <button
                    onClick={() => setPlagTool('jplag')}
                    className={`px-3 py-1.5 transition ${activePlagTool === 'jplag' ? 'bg-blue-600 text-white' : 'bg-white text-gray-600 hover:bg-gray-50'}`}
                  >
                    JPlag
                  </button>
                  <button
                    onClick={() => setPlagTool('diff')}
                    className={`px-3 py-1.5 transition ${activePlagTool === 'diff' ? 'bg-blue-600 text-white' : 'bg-white text-gray-600 hover:bg-gray-50'}`}
                  >
                    Diff Check
                  </button>
                </div>
              )}
            </div>
            <button
              onClick={() => startPlagiarism(activePlagTool)}
              disabled={plagStarting || activePlagStatus === 'queued' || activePlagStatus === 'running'}
              className="px-3 py-1.5 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
            >
              {plagStarting
                ? 'Queueing...'
                : activePlagStatus === 'queued' || activePlagStatus === 'running'
                  ? `Running (${activePlagStatus})...`
                  : activePlagTool === 'diff'
                    ? 'Run Diff Check'
                    : 'Run Plagiarism Check'}
            </button>
          </div>
          {isFilesAssignment && (
            <div className="px-6 py-2 border-b border-gray-100 text-xs text-gray-500">
              JPlag is unavailable for generic file assignments; the built-in diff check compares them instead.
            </div>
          )}
          {activePlag?.run && (
            <div className="px-6 py-3 border-b border-gray-100 text-xs text-gray-500">
              Last run: {activePlag.run.status} · started {new Date(activePlag.run.createdAt).toLocaleString()}
              {activePlag.run.finishedAt ? ` · finished ${new Date(activePlag.run.finishedAt).toLocaleString()}` : ''}
              {activePlag.run.message && (
                <div className="mt-1 text-amber-700">{activePlag.run.message}</div>
              )}
              {activePlagTool === 'jplag' && activePlag.run.status === 'done' && activePlag.run.reportPath && (
                <div className="mt-2 flex flex-wrap items-center gap-2">
                  <button
                    onClick={viewPlagReport}
                    className="px-3 py-1.5 text-xs font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 transition"
                  >
                    View Full Report
                  </button>
                  <button
                    onClick={() => adminDownloadPlagReport(assignmentId).catch((err) => setError(err.message))}
                    className="px-3 py-1.5 text-xs font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition"
                  >
                    Download
                  </button>
                  <span>Side-by-side code comparisons open in a new tab.</span>
                </div>
              )}
              {activePlagTool === 'diff' && activePlag.run.status === 'done' && pairs.length > 0 && (
                <div className="mt-1">Click a pair below to open the side-by-side diff.</div>
              )}
            </div>
          )}
          <div className="px-6 py-4 border-b border-gray-100 bg-gray-50 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-semibold uppercase tracking-wide text-gray-500">
                Base code (optional)
              </div>
              <button
                onClick={() => setBasecodeEditor({ name: '', content: '', isNew: true })}
                className="px-2 py-1 text-xs font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 transition"
              >
                Add File
              </button>
            </div>
            <p className="text-xs text-gray-500">
              Starter/template code handed out to all students. It is subtracted from every submission
              before comparing, so shared boilerplate does not inflate similarity. Applies to the next run.
            </p>
            {basecodeEditor && (
              <div className="space-y-2">
                {basecodeEditor.isNew ? (
                  <input
                    type="text"
                    value={basecodeEditor.name}
                    onChange={(e) => setBasecodeEditor((prev) => ({ ...prev, name: e.target.value }))}
                    placeholder={assignment.language === 'java' ? 'Template.java' : 'template.py'}
                    className={inputClass}
                  />
                ) : (
                  <code className="text-xs text-gray-700">{basecodeEditor.name}</code>
                )}
                <textarea
                  rows={10}
                  value={basecodeEditor.content}
                  onChange={(e) => setBasecodeEditor((prev) => ({ ...prev, content: e.target.value }))}
                  className="w-full text-xs bg-white border border-gray-300 rounded-lg p-3 font-mono text-gray-800 focus:outline-none focus:ring-2 focus:ring-blue-500"
                  spellCheck={false}
                />
                <div className="flex items-center gap-2">
                  <button
                    onClick={saveBasecodeFile}
                    disabled={basecodeSaving || !basecodeEditor.name.trim()}
                    className="px-3 py-1.5 text-sm font-medium text-white bg-blue-600 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition"
                  >
                    {basecodeSaving ? 'Saving...' : 'Save'}
                  </button>
                  <button
                    onClick={() => setBasecodeEditor(null)}
                    disabled={basecodeSaving}
                    className="px-3 py-1.5 text-sm font-medium text-gray-700 bg-white border border-gray-300 rounded-lg hover:bg-gray-50 disabled:opacity-50 transition"
                  >
                    Cancel
                  </button>
                </div>
              </div>
            )}
            {(basecodeFiles || []).length === 0 && !basecodeEditor ? (
              <div className="text-xs text-gray-400">No base code.</div>
            ) : (
              !basecodeEditor && (
                <div className="space-y-1">
                  {basecodeFiles.map((file) => (
                    <div key={file.name} className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-2 min-w-0">
                        <code className="text-xs text-gray-700 break-all">{file.name}</code>
                        <span className="text-xs text-gray-400">{formatSize(file.size)}</span>
                      </div>
                      <div className="flex items-center gap-3 shrink-0">
                        <button
                          onClick={() => editBasecodeFile(file)}
                          className="text-xs text-blue-600 hover:text-blue-700 font-medium"
                        >
                          Edit
                        </button>
                        <button
                          onClick={() => deleteBasecodeFile(file)}
                          className="text-xs text-red-600 hover:text-red-700 font-medium"
                        >
                          Delete
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )
            )}
          </div>
          {pairs.length === 0 ? (
            <div className="px-6 py-4 text-sm text-gray-400">
              {activePlag?.run
                ? activePlag.run.status === 'done'
                  ? 'No similar pairs found.'
                  : ''
                : activePlagTool === 'diff'
                  ? 'No diff check run yet.'
                  : 'No plagiarism run yet.'}
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="bg-gray-50 text-gray-600">
                  <tr>
                    <th className="text-left px-6 py-3 font-medium">Student A</th>
                    <th className="text-left px-6 py-3 font-medium">Student B</th>
                    <th className="text-right px-6 py-3 font-medium">Similarity</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-100">
                  {pairs.map((pair, idx) => {
                    const pct = similarityPercent(pair.similarity);
                    const hot = pct > 70;
                    const clickable = activePlagTool === 'diff';
                    return (
                      <tr
                        key={`${pair.studentA}-${pair.studentB}-${idx}`}
                        className={`${hot ? 'bg-red-50' : ''} ${clickable ? 'cursor-pointer hover:bg-blue-50' : ''}`}
                        onClick={
                          clickable
                            ? () =>
                                navigate(
                                  `/admin/submissions/${assignmentId}/plag-diff/${pair.studentA}/${pair.studentB}`
                                )
                            : undefined
                        }
                      >
                        <td className={`px-6 py-3 ${hot ? 'text-red-700 font-medium' : 'text-gray-900'}`}>
                          {pair.nameA || pair.studentA}
                        </td>
                        <td className={`px-6 py-3 ${hot ? 'text-red-700 font-medium' : 'text-gray-900'}`}>
                          {pair.nameB || pair.studentB}
                        </td>
                        <td className={`px-6 py-3 text-right font-medium ${hot ? 'text-red-700' : 'text-gray-900'}`}>
                          {pct.toFixed(1)}%
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </main>
    </div>
  );
}

function SubmissionDetail({ detail, onDelete }) {
  const [downloadError, setDownloadError] = useState(null);
  const [viewing, setViewing] = useState({}); // name -> text content, true while loading
  const submission = detail?.submission || {};
  const files = detail?.files || submission.files || [];
  const runs = detail?.runs || [];

  const download = (name) => {
    setDownloadError(null);
    adminDownloadSubmissionFile(submission.id, name).catch((err) => setDownloadError(err.message));
  };

  const toggleView = (name) => {
    setDownloadError(null);
    if (viewing[name]) {
      setViewing((prev) => {
        const next = { ...prev };
        delete next[name];
        return next;
      });
      return;
    }
    setViewing((prev) => ({ ...prev, [name]: true }));
    adminGetSubmissionFileText(submission.id, name)
      .then((text) => setViewing((prev) => ({ ...prev, [name]: text })))
      .catch((err) => {
        setViewing((prev) => {
          const next = { ...prev };
          delete next[name];
          return next;
        });
        setDownloadError(err.message);
      });
  };

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="text-xs text-gray-500">
          Submitted {submission.submittedAt ? new Date(submission.submittedAt).toLocaleString() : '—'}
          {submission.isLate && ` · late (cap ${submission.capPercent}%)`}
        </div>
        {onDelete && submission.id && (
          <button
            onClick={onDelete}
            className="text-sm text-red-600 hover:text-red-700 font-medium"
          >
            Delete submission
          </button>
        )}
      </div>

      <div>
        <div className="text-xs font-semibold uppercase tracking-wide text-gray-500 mb-1">Files</div>
        <div className="space-y-2">
          {files.map((f) => (
            <div key={f.name}>
              <div className="flex flex-wrap items-center gap-2">
                <code className="text-xs text-gray-700">{f.name}</code>
                <span className="text-xs text-gray-400">{formatSize(f.size)}</span>
                {isViewable(f.name) && (
                  <button
                    onClick={() => toggleView(f.name)}
                    className="text-xs text-blue-600 hover:text-blue-700 font-medium"
                  >
                    {viewing[f.name] ? 'Hide' : 'View'}
                  </button>
                )}
                <button
                  onClick={() => download(f.name)}
                  className="text-xs text-blue-600 hover:text-blue-700 font-medium"
                >
                  Download
                </button>
              </div>
              {viewing[f.name] && (
                <pre className="mt-1 max-h-96 overflow-auto text-xs bg-gray-50 border border-gray-200 rounded-lg p-3 whitespace-pre-wrap break-all font-mono text-gray-800">
                  {viewing[f.name] === true ? 'Loading...' : viewing[f.name]}
                </pre>
              )}
            </div>
          ))}
        </div>
        {downloadError && <div className="text-xs text-red-600 mt-1">{downloadError}</div>}
      </div>

      <div>
        <div className="text-xs font-semibold uppercase tracking-wide text-gray-500 mb-1">
          Test Runs ({runs.length})
        </div>
        {runs.length === 0 ? (
          <div className="text-sm text-gray-400">No runs for this submission yet.</div>
        ) : (
          <div className="space-y-2">
            {runs.map((run) => (
              <div key={run.id} className="bg-white border border-gray-200 rounded-lg px-3 py-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-medium text-gray-900">{run.testName}</span>
                  <VisibilityBadge visibility={run.visibility} />
                  <TestRunStatus run={run} />
                  <span className="text-xs text-gray-400">
                    by {run.triggeredBy}
                    {run.finishedAt ? ` · ${new Date(run.finishedAt).toLocaleString()}` : ''}
                  </span>
                </div>
                {run.output && (
                  <pre className="mt-2 max-h-48 overflow-auto text-xs bg-gray-50 border border-gray-100 rounded p-2 whitespace-pre-wrap">
                    {run.output}
                  </pre>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
