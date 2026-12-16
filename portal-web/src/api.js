const API_BASE = '/api';

async function apiFetch(path, options = {}) {
  const res = await fetch(`${API_BASE}${path}`, {
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      ...options.headers,
    },
    ...options,
  });

  if (res.status === 401 && !path.startsWith('/admin/')) {
    window.dispatchEvent(new CustomEvent('auth:unauthorized'));
  }

  const data = await res.json().catch(() => null);

  if (!res.ok) {
    const error = new Error(data?.error || `HTTP ${res.status}`);
    error.status = res.status;
    error.data = data;
    throw error;
  }

  return data;
}

export const login = (username, password) =>
  apiFetch('/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  });

export const logout = () =>
  apiFetch('/logout', { method: 'POST' });

export const getMe = () =>
  apiFetch('/me');

export const getGrades = () =>
  apiFetch('/grades');

export const adminFetch = (path, options = {}) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return apiFetch(path, {
    ...options,
    headers: {
      Authorization: `Bearer ${token}`,
      ...options.headers,
    },
  });
};

export const adminListCourses = () =>
  adminFetch('/admin/courses');

export const adminActivity = (limit = 100) =>
  adminFetch(`/admin/activity?limit=${limit}`);

export const getAdminNotifications = () =>
  adminFetch('/admin/notifications').then((data) => ({
    notifications: Array.isArray(data?.notifications) ? data.notifications : [],
    unreadCount: Number(data?.unreadCount ?? 0),
  }));

export const markAdminNotificationRead = (notificationId) =>
  adminFetch(`/admin/notifications/${encodeURIComponent(notificationId)}`, { method: 'POST' });

export const markAllAdminNotificationsRead = () =>
  adminFetch('/admin/notifications', { method: 'POST' });

export const adminListStudents = (courseYearId, termId) =>
  adminFetch(`/admin/courses/${courseYearId}/${termId}/students`);

export const adminResetPassword = (studentId) =>
  adminFetch(`/admin/students/${studentId}/reset-password`, { method: 'POST' });

export const adminUnpublishCourse = (courseYearId, termId) =>
  adminFetch(`/admin/courses/${courseYearId}/${termId}`, { method: 'DELETE' });

export const getMaterials = () =>
  apiFetch('/materials');

export const materialDownloadURL = (courseYearId, termId, categoryId, name) =>
  `${API_BASE}/materials/download/${courseYearId}/${termId}/${categoryId ? `${encodeURIComponent(categoryId)}/` : ''}${encodeURIComponent(name)}`;

const materialsQuery = (courseYearId, termId, extra = '') =>
  `courseYearId=${courseYearId}&termId=${termId}${extra}`;

export const adminListMaterials = (courseYearId, termId) =>
  adminFetch(`/admin/materials?${materialsQuery(courseYearId, termId)}`);

export const adminUploadMaterials = (courseYearId, termId, categoryId, files) => {
  const token = sessionStorage.getItem('adminToken') || '';
  const form = new FormData();
  for (const file of files) {
    form.append('file', file);
  }
  const category = categoryId ? `&category=${encodeURIComponent(categoryId)}` : '';
  // No Content-Type header: the browser sets the multipart boundary.
  return fetch(`${API_BASE}/admin/materials/upload?${materialsQuery(courseYearId, termId, category)}`, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
    body: form,
  }).then(async (res) => {
    const data = await res.json().catch(() => null);
    if (!res.ok) {
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    return data;
  });
};

// adminDownloadMaterial downloads one material file (teacher side).
export const adminDownloadMaterial = (courseYearId, termId, categoryId, name) => {
  const token = sessionStorage.getItem('adminToken') || '';
  const query = materialsQuery(courseYearId, termId, `&file=${encodeURIComponent(name)}${categoryId ? `&category=${encodeURIComponent(categoryId)}` : ''}`);
  return fetch(`${API_BASE}/admin/materials/download?${query}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  });
};

export const adminDeleteMaterial = (courseYearId, termId, categoryId, name) =>
  adminFetch(`/admin/materials/delete?${materialsQuery(courseYearId, termId, `&file=${encodeURIComponent(name)}${categoryId ? `&category=${encodeURIComponent(categoryId)}` : ''}`)}`, {
    method: 'DELETE',
  });

export const adminRenameMaterial = (courseYearId, termId, categoryId, file, newName) =>
  adminFetch(`/admin/materials/rename?${materialsQuery(courseYearId, termId)}`, {
    method: 'POST',
    body: JSON.stringify({ category: categoryId || '', file, newName }),
  });

export const adminMoveMaterial = (courseYearId, termId, fromCategory, toCategory, file) =>
  adminFetch(`/admin/materials/move?${materialsQuery(courseYearId, termId)}`, {
    method: 'POST',
    body: JSON.stringify({ fromCategory: fromCategory || '', toCategory: toCategory || '', file }),
  });

export const adminCreateCategory = (courseYearId, termId, name) =>
  adminFetch(`/admin/materials/categories?${materialsQuery(courseYearId, termId)}`, {
    method: 'POST',
    body: JSON.stringify({ name }),
  });

export const adminRenameCategory = (courseYearId, termId, id, name) =>
  adminFetch(`/admin/materials/categories/rename?${materialsQuery(courseYearId, termId)}`, {
    method: 'POST',
    body: JSON.stringify({ id, name }),
  });

export const adminReorderCategories = (courseYearId, termId, ids) =>
  adminFetch(`/admin/materials/categories/reorder?${materialsQuery(courseYearId, termId)}`, {
    method: 'POST',
    body: JSON.stringify({ ids }),
  });

export const adminDeleteCategory = (courseYearId, termId, id) =>
  adminFetch(`/admin/materials/categories?${materialsQuery(courseYearId, termId, `&id=${encodeURIComponent(id)}`)}`, {
    method: 'DELETE',
  });

// ---- Code submissions (student) ----

export const getSubmissions = () =>
  apiFetch('/submissions');

export const getSubmissionDetail = (assignmentId) =>
  apiFetch(`/submissions/${assignmentId}`);

export const uploadSubmissionFiles = (assignmentId, files, confirmLate = false) => {
  const form = new FormData();
  for (const file of files) {
    form.append('file', file);
  }
  if (confirmLate) {
    form.append('confirmLate', 'true');
  }
  // No Content-Type header: the browser sets the multipart boundary.
  return fetch(`${API_BASE}/submissions/${assignmentId}/files`, {
    method: 'POST',
    credentials: 'same-origin',
    body: form,
  }).then(async (res) => {
    if (res.status === 401) {
      window.dispatchEvent(new CustomEvent('auth:unauthorized'));
    }
    const data = await res.json().catch(() => null);
    if (!res.ok) {
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      error.data = data;
      throw error;
    }
    return data;
  });
};

export const runMyTests = (assignmentId) =>
  apiFetch(`/submissions/${assignmentId}/test`, { method: 'POST' });

// uploadSubmissionSlot uploads one file into its per-file slot; the server
// stores it under the slot's canonical name regardless of the picked name.
export const uploadSubmissionSlot = (assignmentId, name, file, confirmLate = false) => {
  const form = new FormData();
  if (confirmLate) {
    form.append('confirmLate', 'true');
  }
  form.append('file', file);
  // No Content-Type header: the browser sets the multipart boundary.
  return fetch(`${API_BASE}/submissions/${assignmentId}/slot/${encodeURIComponent(name)}`, {
    method: 'POST',
    credentials: 'same-origin',
    body: form,
  }).then(async (res) => {
    if (res.status === 401) {
      window.dispatchEvent(new CustomEvent('auth:unauthorized'));
    }
    const data = await res.json().catch(() => null);
    if (!res.ok) {
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      error.data = data;
      throw error;
    }
    return data;
  });
};

export const deleteSubmissionSlot = (assignmentId, name) =>
  apiFetch(`/submissions/${assignmentId}/slot/${encodeURIComponent(name)}`, { method: 'DELETE' });

// downloadSubmissionSlot fetches a staged (not yet submitted) file.
export const downloadSubmissionSlot = (assignmentId, name) =>
  fetch(`${API_BASE}/submissions/${assignmentId}/slot/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new Error(data?.error || `HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    a.click();
    URL.revokeObjectURL(url);
  });

// getSubmissionFileText fetches a submitted file as text for inline viewing.
export const getSubmissionFileText = (submissionId, name) =>
  fetch(`${API_BASE}/submission-files/${submissionId}/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new Error(data?.error || `HTTP ${res.status}`);
    }
    return res.text();
  });

// downloadSubmissionFile downloads one file of a past submission attempt.
export const downloadSubmissionFile = (submissionId, name) =>
  fetch(`${API_BASE}/submission-files/${submissionId}/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new Error(data?.error || `HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    a.click();
    URL.revokeObjectURL(url);
  });

// submitSubmission finalizes the staged draft into a submission attempt.
export const submitSubmission = (assignmentId, confirmLate = false) =>
  apiFetch(`/submissions/${assignmentId}/submit${confirmLate ? '?confirmLate=true' : ''}`, { method: 'POST' });

// ---- Code submissions (admin) ----

export const adminListSubAssignments = (courseYearId, termId) =>
  adminFetch(`/admin/submissions/assignments?courseYearId=${courseYearId}&termId=${termId}`);

export const adminCreateSubAssignment = (body) =>
  adminFetch('/admin/submissions/assignments', {
    method: 'POST',
    body: JSON.stringify(body),
  });

export const adminGetSubAssignment = (id) =>
  adminFetch(`/admin/submissions/assignments/${id}`);

export const adminUpdateSubAssignment = (id, body) =>
  adminFetch(`/admin/submissions/assignments/${id}`, {
    method: 'PUT',
    body: JSON.stringify(body),
  });

export const adminSetSubAssignmentCompleted = (id, completed) =>
  adminFetch(`/admin/submissions/assignments/${id}`, {
    method: 'PATCH',
    body: JSON.stringify({ completed }),
  });

export const adminDeleteSubAssignment = (id) =>
  adminFetch(`/admin/submissions/assignments/${id}`, { method: 'DELETE' });

export const assignmentResourceDownloadURL = (assignmentId, name) =>
  `${API_BASE}/submissions/${assignmentId}/resources/${encodeURIComponent(name)}`;

export const adminUploadAssignmentResources = (assignmentId, files) => {
  const token = sessionStorage.getItem('adminToken') || '';
  const form = new FormData();
  for (const file of files) {
    form.append('file', file);
  }
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/resources`, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
    body: form,
  }).then(async (res) => {
    const data = await res.json().catch(() => null);
    if (!res.ok) {
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    return data;
  });
};

export const adminDownloadAssignmentResource = (assignmentId, name) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/resources/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  });
};

export const adminDeleteAssignmentResource = (assignmentId, name) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/resources/${encodeURIComponent(name)}`, { method: 'DELETE' });

export const adminUploadSubTest = (assignmentId, file, visibility) => {
  const token = sessionStorage.getItem('adminToken') || '';
  const form = new FormData();
  form.append('file', file);
  form.append('visibility', visibility);
  // No Content-Type header: the browser sets the multipart boundary.
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/tests`, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
    body: form,
  }).then(async (res) => {
    const data = await res.json().catch(() => null);
    if (!res.ok) {
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      error.data = data;
      throw error;
    }
    return data;
  });
};

export const adminDeleteSubTest = (assignmentId, testId) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/tests/${testId}`, { method: 'DELETE' });

// adminGetSubTestFile fetches a test harness file as text for inline preview.
export const adminGetSubTestFile = (assignmentId, testId) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/tests/${testId}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new Error(data?.error || `HTTP ${res.status}`);
    }
    return res.text();
  });
};

// adminUpdateSubTest overwrites a test harness and updates its filename.
export const adminUpdateSubTest = (assignmentId, testId, content, filename) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/tests/${testId}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content, filename }),
  });

export const adminGetSampleFiles = (assignmentId) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/sample`);

// adminGetSampleFile fetches one sample solution file as text.
export const adminGetSampleFile = (assignmentId, name) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/sample/files/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new Error(data?.error || `HTTP ${res.status}`);
    }
    return res.text();
  });
};

// adminPutSampleFile creates or overwrites one sample solution file.
export const adminPutSampleFile = (assignmentId, name, content) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/sample/files/${encodeURIComponent(name)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'text/plain' },
    body: content,
  });

export const adminDeleteSampleFile = (assignmentId, name) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/sample/files/${encodeURIComponent(name)}`, { method: 'DELETE' });

// adminRunSample runs every test of the assignment against the sample
// solution files and returns the per-test results synchronously.
export const adminRunSample = (assignmentId) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/sample/run`, { method: 'POST' });

export const adminGetBasecodeFiles = (assignmentId) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/basecode`);

// adminGetBasecodeFile fetches one base code file as text.
export const adminGetBasecodeFile = (assignmentId, name) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/basecode/files/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new Error(data?.error || `HTTP ${res.status}`);
    }
    return res.text();
  });
};

// adminPutBasecodeFile creates or overwrites one base code file.
export const adminPutBasecodeFile = (assignmentId, name, content) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/basecode/files/${encodeURIComponent(name)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'text/plain' },
    body: content,
  });

export const adminDeleteBasecodeFile = (assignmentId, name) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/basecode/files/${encodeURIComponent(name)}`, { method: 'DELETE' });

export const adminListSubAssignmentSubmissions = (assignmentId) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/submissions`);

export const adminRunSubTests = (assignmentId, studentPk) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/run${studentPk ? `?student=${studentPk}` : ''}`, { method: 'POST' });

export const adminGetSubmission = (submissionId) =>
  adminFetch(`/admin/submissions/submissions/${submissionId}`);

export const adminSubmissionsDisk = () =>
  adminFetch('/admin/submissions/disk');

// adminClearSubAssignmentSubmissions deletes every student submission for the
// assignment (DB rows and files) but keeps the assignment, tests, and basecode.
export const adminClearSubAssignmentSubmissions = (id) =>
  adminFetch(`/admin/submissions/assignments/${id}/submissions`, { method: 'DELETE' });

// adminDeleteSubmission deletes one submission attempt (DB row and files).
export const adminDeleteSubmission = (id) =>
  adminFetch(`/admin/submissions/submissions/${id}`, { method: 'DELETE' });

// adminGetSubmissionFileText fetches a submission file as text for inline viewing.
export const adminGetSubmissionFileText = (submissionId, name) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/submissions/${submissionId}/files/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    return res.text();
  });
};

// adminDownloadSubmissionsZip downloads every enrolled student's latest
// submission for an assignment as one zip, one folder per student.
export const adminDownloadSubmissionsZip = (assignmentId) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/download`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    const blob = await res.blob();
    const disposition = res.headers.get('Content-Disposition') || '';
    const match = disposition.match(/filename="?([^";]+)"?/);
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = match ? match[1] : `submissions-assignment-${assignmentId}.zip`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  });
};

export const adminDownloadSubmissionFile = (submissionId, name) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/submissions/${submissionId}/files/${encodeURIComponent(name)}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  });
};

// adminRunPlagiarism / adminGetPlagiarism operate on one plagiarism tool:
// 'jplag' (default) or 'diff' (the built-in diff check).
export const adminRunPlagiarism = (assignmentId, tool) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/plagiarism${tool ? `?tool=${tool}` : ''}`, { method: 'POST' });

export const adminGetPlagiarism = (assignmentId, tool) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/plagiarism${tool ? `?tool=${tool}` : ''}`);

// adminGetPairDiff loads the side-by-side line diff of two students' latest
// submissions for the diff-check view.
export const adminGetPairDiff = (assignmentId, studentA, studentB) =>
  adminFetch(`/admin/submissions/assignments/${assignmentId}/plagiarism/diff?a=${studentA}&b=${studentB}`);

// adminDownloadPlagReport downloads the full JPlag report of the latest
// finished run; the server picks the extension (.jplag for JPlag 6, .zip for
// older runs).
export const adminDownloadPlagReport = (assignmentId) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/submissions/assignments/${assignmentId}/plagiarism/report`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    const blob = await res.blob();
    const disposition = res.headers.get('Content-Disposition') || '';
    const match = disposition.match(/filename="?([^";]+)"?/);
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = match ? match[1] : `plag-report-assignment-${assignmentId}.jplag`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  });
};

export const adminGetSubQueue = () =>
  adminFetch('/admin/submissions/queue');

// adminCreateSession sets an HttpOnly cookie carrying the admin token so
// browser-embedded admin tools (the JPlag report viewer) can call admin
// endpoints without an Authorization header.
export const adminCreateSession = () =>
  adminFetch('/admin/session', { method: 'POST' });

// ---- Class discussions ----

const discussionQuery = (course, params = {}) => {
  const query = new URLSearchParams();
  if (course?.courseYearId !== undefined) query.set('courseYearId', course.courseYearId);
  if (course?.termId !== undefined) query.set('termId', course.termId);
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '' && value !== false) {
      query.set(key, String(value));
    }
  });
  const encoded = query.toString();
  return encoded ? `?${encoded}` : '';
};

const discussionPath = (admin, path) => `${admin ? '/admin' : ''}${path}`;

const discussionFetch = (admin, path, options = {}) =>
  (admin ? adminFetch : apiFetch)(discussionPath(admin, path), options);

const jsonOptions = (method, body) => ({
  method,
  ...(body === undefined ? {} : { body: JSON.stringify(body) }),
});

const listFrom = (data, ...keys) => {
  for (const key of keys) {
    if (Array.isArray(data?.[key])) return data[key];
  }
  return Array.isArray(data) ? data : [];
};

function normalizeDiscussionItem(item) {
  const poll = item.poll ? {
    ...item.poll,
    resultVisibility: item.poll.resultVisibility || item.poll.resultsVisibility,
    participantCount: item.poll.participantCount ?? item.poll.voterCount,
    options: (item.poll.options || []).map((option) => ({ ...option, text: option.text || option.label, voteCount: option.voteCount ?? option.votes ?? option.count })),
  } : null;
  return {
    ...item,
    type: item.type || item.kind,
    acceptedAnswerId: item.acceptedAnswerId ?? item.acceptedEntryId ?? null,
    duplicateTargetId: item.duplicateTargetId ?? item.duplicateOf ?? null,
    deleted: item.deleted ?? Boolean(item.deletedAt),
    mine: item.mine ?? Boolean(item.author?.isOwn),
    teacher: item.teacher ?? item.author?.role === 'teacher',
    staffOnly: item.staffOnly ?? item.kind === 'staff_note',
    helpfulByMe: item.helpfulByMe ?? (typeof item.helpful === 'boolean' ? item.helpful : false),
    meTooByMe: item.meTooByMe ?? (typeof item.meToo === 'boolean' ? item.meToo : false),
    upvoteByMe: item.upvoteByMe ?? (typeof item.upvote === 'boolean' ? item.upvote : false),
    downvoteByMe: item.downvoteByMe ?? (typeof item.downvote === 'boolean' ? item.downvote : false),
    poll,
  };
}

export function normalizeDiscussionFeed(data) {
  const threads = listFrom(data, 'threads', 'items', 'discussions').map(normalizeDiscussionItem);
  return {
    threads,
    nextCursor: data?.nextCursor || data?.page?.nextCursor || '',
    unreadCount: Number(data?.unreadCount ?? threads.filter((thread) => thread.unread).length),
    total: Number(data?.total ?? data?.count ?? threads.length),
  };
}

export function normalizeDiscussionDetail(data) {
  const thread = normalizeDiscussionItem(data?.thread || data || {});
  const entries = listFrom(data, 'entries').length > 0 ? listFrom(data, 'entries') : listFrom(thread, 'entries');
  const answers = listFrom(data, 'answers').length > 0 ? listFrom(data, 'answers') : listFrom(thread, 'answers');
  const comments = listFrom(data, 'comments').length > 0 ? listFrom(data, 'comments') : listFrom(thread, 'comments');
  return {
    thread,
    answers: (answers.length > 0 ? answers : entries.filter((entry) => entry.kind === 'answer')).map(normalizeDiscussionItem),
    comments: (comments.length > 0 ? comments : entries.filter((entry) => entry.kind !== 'answer')).map(normalizeDiscussionItem),
    permissions: data?.permissions || thread.permissions || {},
  };
}

export const normalizeDiscussionCategories = (data) => listFrom(data, 'categories', 'items');

export const getDiscussionCategories = (course, admin = false) =>
  discussionFetch(admin, `/discussions/categories${discussionQuery(course)}`).then(normalizeDiscussionCategories);

const dateBoundary = (value, end = false) => {
  if (!value) return '';
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    const date = new Date(`${value}T${end ? '23:59:59.999' : '00:00:00.000'}`);
    return date.toISOString();
  }
  return value;
};

const feedParams = (filters) => {
  const params = {
    q: filters.search,
    categoryId: filters.categoryId,
    from: dateBoundary(filters.from),
    to: dateBoundary(filters.to, true),
    order: filters.sort === 'newest' ? 'created' : 'activity',
    cursor: filters.cursor,
    limit: filters.limit,
    kind: filters.type,
  };
  if (filters.filter === 'deleted') params.deletedOnly = true;
  else if (filters.filter === 'aging') params.aging = true;
  else if (filters.filter && filters.filter !== 'all') params[filters.filter] = true;
  return params;
};

export const getDiscussions = (course, filters = {}, admin = false) =>
  discussionFetch(admin, `/discussions${discussionQuery(course, feedParams(filters))}`).then(normalizeDiscussionFeed);

export const getDiscussion = (course, threadId, admin = false) =>
  discussionFetch(admin, `/discussions/${encodeURIComponent(threadId)}${discussionQuery(course)}`).then(normalizeDiscussionDetail);

export const getRelatedDiscussions = (course, query, admin = false) =>
  discussionFetch(admin, `/discussions/related${discussionQuery(course, { q: query })}`).then(normalizeDiscussionFeed);

export const createDiscussion = (course, body, admin = false) =>
  discussionFetch(admin, `/discussions${discussionQuery(course)}`, jsonOptions('POST', body));

export const updateDiscussion = (threadId, body, admin = false) =>
  discussionFetch(admin, `/discussions/${encodeURIComponent(threadId)}`, jsonOptions('PATCH', body));

export const deleteDiscussion = (threadId, admin = false) =>
  discussionFetch(admin, `/discussions/${encodeURIComponent(threadId)}`, { method: 'DELETE' });

export const restoreDiscussion = (threadId) =>
  adminFetch(`/admin/discussions/${encodeURIComponent(threadId)}`, jsonOptions('PATCH', { restore: true }));

export const moderateDiscussion = (threadId, body) => {
  const update = { ...body };
  if (body.approval) {
    update.pending = body.approval === 'approved' ? false : true;
    update.moderationFeedback = body.feedback || '';
    delete update.approval;
    delete update.feedback;
  }
  if (body.duplicateTargetId) {
    update.duplicateOf = Number(body.duplicateTargetId);
    delete update.duplicateTargetId;
  }
  return adminFetch(`/admin/discussions/${encodeURIComponent(threadId)}`, jsonOptions('PATCH', update));
};

export const setDiscussionAcceptance = (threadId, answerId, admin = false) =>
  discussionFetch(admin, `/discussions/${encodeURIComponent(threadId)}/accept`, jsonOptions('POST', { entryId: answerId || null }));

export const setDiscussionFollow = (threadId, following) =>
  apiFetch(`/discussions/${encodeURIComponent(threadId)}/follow`, { method: following ? 'POST' : 'DELETE' });

export const setDiscussionBookmark = (threadId, bookmarked) =>
  apiFetch(`/discussions/${encodeURIComponent(threadId)}/bookmark`, { method: bookmarked ? 'POST' : 'DELETE' });

export const markDiscussionRead = (threadId) =>
  apiFetch(`/discussions/${encodeURIComponent(threadId)}/read`, { method: 'POST' });

export const setDiscussionReaction = (threadId, reaction, active, admin = false) =>
  discussionFetch(admin, `/discussions/${encodeURIComponent(threadId)}/reactions`, {
    method: active ? 'POST' : 'DELETE',
    ...(reaction === 'meToo' ? {} : { body: JSON.stringify(reaction === 'upvote' || reaction === 'downvote' ? { vote: reaction } : { emoji: reaction }) }),
  });

export const createDiscussionEntry = (course, body, admin = false) =>
  discussionFetch(admin, `/discussion-entries${discussionQuery(course)}`, jsonOptions('POST', body));

export const updateDiscussionEntry = (entryId, body, admin = false) =>
  discussionFetch(admin, `/discussion-entries/${encodeURIComponent(entryId)}`, jsonOptions('PATCH', body));

export const deleteDiscussionEntry = (entryId, admin = false) =>
  discussionFetch(admin, `/discussion-entries/${encodeURIComponent(entryId)}`, { method: 'DELETE' });

export const restoreDiscussionEntry = (entryId) =>
  adminFetch(`/admin/discussion-entries/${encodeURIComponent(entryId)}`, jsonOptions('PATCH', { restore: true }));

export const endorseDiscussionEntry = (entryId, endorsed) =>
  adminFetch(`/admin/discussion-entries/${encodeURIComponent(entryId)}/endorse`, jsonOptions('POST', { endorsed }));

export const setDiscussionEntryReaction = (entryId, reaction, active, admin = false) =>
  discussionFetch(admin, `/discussion-entries/${encodeURIComponent(entryId)}/reactions`, {
    method: active ? 'POST' : 'DELETE',
    body: JSON.stringify({ vote: reaction }),
  });

export const getDiscussionRevisions = ({ threadId, entryId }, admin = false) => {
  const query = entryId ? discussionQuery(null, { entryId }) : '';
  return discussionFetch(admin, `/discussions/${encodeURIComponent(threadId)}/revisions${query}`).then((data) => listFrom(data, 'revisions', 'items'));
};

export const voteDiscussionPoll = (threadId, optionIds, admin = false) =>
  discussionFetch(admin, `/discussions/${encodeURIComponent(threadId)}/vote`, jsonOptions('POST', { optionIds }));

export const getDiscussionNotifications = (filters = {}) =>
  apiFetch(`/discussion-notifications${discussionQuery(null, filters)}`).then((data) => ({
    notifications: listFrom(data, 'notifications', 'items').map((notification) => ({ ...notification, type: notification.type || notification.kind })),
    nextCursor: data?.nextCursor || data?.page?.nextCursor || '',
    unreadCount: Number(data?.unreadCount || 0),
  }));

export const getDiscussionNotificationCount = () =>
  getDiscussionNotifications().then((data) => data.unreadCount);

export const markDiscussionNotificationRead = (notificationId, read = true) =>
  apiFetch(`/discussion-notifications/${encodeURIComponent(notificationId)}`, { method: read ? 'POST' : 'DELETE' });

export const markAllDiscussionNotificationsRead = () =>
  apiFetch('/discussion-notifications', { method: 'POST' });

function normalizeDiscussionKarmaStudent(student) {
  return {
    ...student,
    counts: { ...(student.counts || {}) },
    earnedByRule: { ...(student.earnedByRule || {}) },
    lostByRule: { ...(student.lostByRule || {}) },
  };
}

export function normalizeDiscussionKarma(data) {
  return {
    courseYearId: data?.courseYearId,
    termId: data?.termId,
    rules: { ...(data?.rules || data?.settings || {}) },
    levels: [...(data?.levels || data?.settings?.levels || [])],
    leaderboard: listFrom(data, 'leaderboard', 'students', 'items').map(normalizeDiscussionKarmaStudent),
    self: data?.self ? normalizeDiscussionKarmaStudent(data.self) : null,
    publicSelf: data?.publicSelf ? normalizeDiscussionKarmaStudent(data.publicSelf) : null,
  };
}

export const getDiscussionKarma = (course, admin = false) =>
  discussionFetch(admin, `/discussion-karma${discussionQuery(course)}`).then(normalizeDiscussionKarma);

export function normalizeDiscussionKarmaSettings(data) {
  const settings = data?.settings || data || {};
  return {
    ...settings,
    levels: (settings.levels || []).map((level) => ({ ...level })),
  };
}

export const getDiscussionKarmaSettings = (course) =>
  adminFetch(`/admin/discussion-karma/settings${discussionQuery(course)}`).then(normalizeDiscussionKarmaSettings);

export const saveDiscussionKarmaSettings = (course, settings) =>
  adminFetch(`/admin/discussion-karma/settings${discussionQuery(course)}`, jsonOptions('PUT', { settings })).then(normalizeDiscussionKarmaSettings);

export const resetDiscussionKarmaSettings = (course) =>
  adminFetch(`/admin/discussion-karma/settings${discussionQuery(course)}`, { method: 'DELETE' }).then(normalizeDiscussionKarmaSettings);

export const getMyDiscussionStats = (course) =>
  apiFetch(`/discussion-stats${discussionQuery(course)}`).then((data) => {
    const stats = data?.stats || data || {};
    return { ...stats, threadsRead: stats.threadsRead ?? stats.reads };
  });

function normalizeAdminDiscussionStats(data) {
  const summary = { ...(data?.summary || data || {}) };
  summary.nonparticipants = data?.nonparticipants?.length ?? summary.nonparticipants ?? 0;
  summary.unresolvedQuestions = summary.unresolvedQuestions ?? 0;
  return {
    ...data,
    summary,
    students: (data?.students || []).map((student) => ({
      ...student,
      threadsRead: student.threadsRead ?? student.reads,
      lastActiveAt: student.lastActiveAt || student.lastActivityAt,
    })),
    activityByDate: (data?.activityByDate || []).map((row) => ({ ...row, count: row.count ?? Number(row.threads || 0) + Number(row.answers || 0) + Number(row.comments || 0) })),
    activityByCategory: (data?.activityByCategory || []).map((row) => ({ ...row, categoryName: row.categoryName || row.category, count: row.count ?? row.threads })),
  };
}

export const getAdminDiscussionStats = (course, filters = {}) =>
  adminFetch(`/admin/discussion-stats${discussionQuery(course, { ...filters, from: dateBoundary(filters.from), to: dateBoundary(filters.to, true) })}`).then(normalizeAdminDiscussionStats);

const attachmentUpload = async (admin, target, files) => {
  const attachments = [];
  for (const { file, altText } of files) {
    const form = new FormData();
    form.set('threadId', target.threadId);
    if (target.entryId) form.set('entryId', target.entryId);
    form.set('altText', altText);
    form.set('file', file);
    const token = admin ? sessionStorage.getItem('adminToken') || '' : '';
    const res = await fetch(`${API_BASE}${discussionPath(admin, '/discussion-attachments')}`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: admin ? { Authorization: `Bearer ${token}` } : undefined,
      body: form,
    });
    if (res.status === 401 && !admin) window.dispatchEvent(new CustomEvent('auth:unauthorized'));
    const data = await res.json().catch(() => null);
    if (!res.ok) {
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      error.data = data;
      throw error;
    }
    if (data?.attachment) attachments.push(data.attachment);
  }
  return { attachments };
};

export const uploadDiscussionAttachments = (target, files, admin = false) =>
  attachmentUpload(admin, target, files);

export const deleteDiscussionAttachment = (attachmentId, admin = false) =>
  discussionFetch(admin, `/discussion-attachments/${encodeURIComponent(attachmentId)}`, { method: 'DELETE' });

export const discussionAttachmentURL = (attachmentId) =>
  `${API_BASE}/discussion-attachments/${encodeURIComponent(attachmentId)}`;

export const getAdminDiscussionAttachment = (attachmentId) => {
  const token = sessionStorage.getItem('adminToken') || '';
  return fetch(`${API_BASE}/admin/discussion-attachments/${encodeURIComponent(attachmentId)}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  }).then(async (res) => {
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${res.status}`);
      error.status = res.status;
      throw error;
    }
    return res.blob();
  });
};

export const saveDiscussionCategory = (course, category) =>
  adminFetch(`/admin/discussions/categories${category.id ? `/${encodeURIComponent(category.id)}` : ''}${discussionQuery(course)}`, jsonOptions(category.id ? 'PATCH' : 'POST', {
    ...category,
    courseYearId: course.courseYearId,
    termId: course.termId,
    sortOrder: Number(category.sortOrder ?? category.order ?? 0),
  }));

export const deleteDiscussionCategory = (course, categoryId) =>
  adminFetch(`/admin/discussions/categories/${encodeURIComponent(categoryId)}${discussionQuery(course)}`, { method: 'DELETE' });

export const getDiscussionRestrictions = (course) =>
  adminFetch(`/admin/discussions/restrictions${discussionQuery(course)}`).then((data) => listFrom(data, 'restrictions', 'items'));

export const setDiscussionRestriction = (course, body) =>
  adminFetch(`/admin/discussions/restrictions${discussionQuery(course)}`, jsonOptions('POST', body));

export const removeDiscussionRestriction = (course, studentId) =>
  adminFetch(`/admin/discussions/restrictions${discussionQuery(course, { studentId })}`, { method: 'DELETE' });

export const downloadAdminDiscussionStats = async (course, filters = {}) => {
  const token = sessionStorage.getItem('adminToken') || '';
  const res = await fetch(`${API_BASE}/admin/discussion-stats/csv${discussionQuery(course, { ...filters, from: dateBoundary(filters.from), to: dateBoundary(filters.to, true) })}`, {
    credentials: 'same-origin',
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) {
    const data = await res.json().catch(() => null);
    const error = new Error(data?.error || `HTTP ${res.status}`);
    error.status = res.status;
    throw error;
  }
  const blob = await res.blob();
  const disposition = res.headers.get('Content-Disposition') || '';
  const match = disposition.match(/filename="?([^";]+)"?/);
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = match?.[1] || 'discussion-stats.csv';
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
};
