import { useCallback, useEffect, useState } from 'react';
import { adminListStudents, deleteDiscussionCategory, getDiscussionRestrictions, removeDiscussionRestriction, saveDiscussionCategory, setDiscussionRestriction } from '../api';
import { discussionError, localDateTimeValue } from '../discussionFormat';
import { discussionPrimaryButtonClass } from './DiscussionUI';
import { DiscussionKarmaSettings } from './DiscussionKarmaSettings';

const blankCategory = { name: '', template: '', approvalRequired: false, active: true, sortOrder: 0 };

export function DiscussionCourseSettings({ course, categories, onClose, onChanged }) {
  const [category, setCategory] = useState(blankCategory);
  const [students, setStudents] = useState([]);
  const [restrictions, setRestrictions] = useState([]);
  const [restriction, setRestriction] = useState({ studentId: '', reason: '', expiresAt: '', karmaPenalty: 0 });
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [saving, setSaving] = useState(false);

  const loadSettings = useCallback(() => {
    setError('');
    return Promise.all([
      adminListStudents(course.courseYearId, course.termId),
      getDiscussionRestrictions(course),
    ]).then(([studentData, restrictionData]) => {
      setStudents(studentData?.students || studentData || []);
      setRestrictions(restrictionData);
    }).catch((err) => setError(discussionError(err, 'Course settings could not be loaded.')));
  }, [course]);

  useEffect(() => { Promise.resolve().then(loadSettings); }, [loadSettings]);

  useEffect(() => {
    const onKey = (event) => event.key === 'Escape' && onClose();
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [onClose]);

  const saveCategory = async (event) => {
    event.preventDefault();
    if (!category.name.trim()) return;
    setSaving(true);
    setError('');
    try {
      await saveDiscussionCategory(course, { ...category, order: Number(category.sortOrder || 0) });
      setCategory(blankCategory);
      setNotice('Category saved.');
      onChanged();
    } catch (err) { setError(discussionError(err)); } finally { setSaving(false); }
  };

  const saveRestriction = async (event) => {
    event.preventDefault();
    if (!restriction.studentId || !restriction.reason.trim()) return;
    const karmaPenalty = Number(restriction.karmaPenalty);
    if (!Number.isInteger(karmaPenalty) || karmaPenalty < 0 || karmaPenalty > 1000000) {
      setError('Karma penalty must be a whole number from 0 to 1,000,000.');
      return;
    }
    setSaving(true);
    setError('');
    try {
      await setDiscussionRestriction(course, { ...restriction, karmaPenalty, studentId: Number(restriction.studentId), expiresAt: restriction.expiresAt ? new Date(restriction.expiresAt).toISOString() : null });
      const updated = await getDiscussionRestrictions(course);
      setRestrictions(updated);
      setRestriction({ studentId: '', reason: '', expiresAt: '', karmaPenalty: 0 });
      setNotice('Posting restriction saved.');
    } catch (err) { setError(discussionError(err)); } finally { setSaving(false); }
  };

  const removeRestriction = async (studentId) => {
    setError('');
    try {
      await removeDiscussionRestriction(course, studentId);
      setRestrictions((current) => current.filter((item) => String(item.studentId) !== String(studentId)));
    } catch (err) {
      setError(discussionError(err, 'The restriction could not be removed.'));
      return;
    }
    try {
      setRestrictions(await getDiscussionRestrictions(course));
    } catch (err) {
      setError(discussionError(err, 'The restriction was removed, but the list could not be refreshed.'));
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-gray-950/50 p-4" role="presentation">
      <section role="dialog" aria-modal="true" aria-labelledby="course-discussion-settings" className="max-h-[90vh] w-full max-w-3xl overflow-y-auto rounded-2xl bg-white shadow-2xl">
        <header className="sticky top-0 flex items-center justify-between border-b border-gray-200 bg-white px-5 py-4"><h2 id="course-discussion-settings" className="text-lg font-semibold">Discussion course settings</h2><button type="button" onClick={onClose} autoFocus className="rounded p-2 text-xl text-gray-500 hover:bg-gray-100" aria-label="Close settings">×</button></header>
        <div className="space-y-6 p-5">
          {error && <div className="rounded-lg bg-red-50 p-3 text-sm text-red-700" role="alert"><span>{error}</span><button type="button" onClick={loadSettings} className="ml-3 font-medium underline">Retry</button></div>}
          {notice && <p className="rounded-lg bg-green-50 p-3 text-sm text-green-700" role="status">{notice}</p>}
          <section>
            <h3 className="font-semibold text-gray-900">Categories &amp; posting templates</h3>
            <ul className="mt-3 divide-y divide-gray-100 rounded-lg border border-gray-200">
              {categories.map((item) => <li key={item.id} className="flex flex-wrap items-center gap-3 p-3 text-sm"><button type="button" onClick={() => setCategory({ ...blankCategory, ...item })} className="flex-1 text-left font-medium text-blue-700 hover:underline">{item.name}</button>{item.approvalRequired && <span className="text-xs text-amber-700">Approval required</span>}{item.active === false && <span className="text-xs text-gray-500">Inactive</span>}<button type="button" onClick={async () => { if (window.confirm(`Delete category “${item.name}”?`)) { try { await deleteDiscussionCategory(course, item.id); onChanged(); } catch (err) { setError(discussionError(err)); } } }} className="text-xs text-red-600">Delete</button></li>)}
              {categories.length === 0 && <li className="p-3 text-sm text-gray-500">No categories yet.</li>}
            </ul>
            <form onSubmit={saveCategory} className="mt-3 space-y-3 rounded-xl bg-gray-50 p-4">
              <h4 className="text-sm font-semibold">{category.id ? 'Edit category' : 'New category'}</h4>
              <div className="grid gap-3 sm:grid-cols-[1fr_100px]"><label className="text-sm text-gray-700">Name<input value={category.name} onChange={(event) => setCategory({ ...category, name: event.target.value })} required maxLength={100} className="mt-1 block w-full rounded-lg border border-gray-300 px-3 py-2" /></label><label className="text-sm text-gray-700">Order<input type="number" value={category.sortOrder || 0} onChange={(event) => setCategory({ ...category, sortOrder: event.target.value })} className="mt-1 block w-full rounded-lg border border-gray-300 px-3 py-2" /></label></div>
              <label className="block text-sm text-gray-700">Posting template (Markdown)<textarea value={category.template || ''} onChange={(event) => setCategory({ ...category, template: event.target.value })} rows={5} placeholder={'## What I tried\n\n## Where I am stuck'} className="mt-1 block w-full rounded-lg border border-gray-300 px-3 py-2 font-mono text-sm" /></label>
              <div className="flex flex-wrap gap-5 text-sm"><label className="flex items-center gap-2"><input type="checkbox" checked={Boolean(category.approvalRequired)} onChange={(event) => setCategory({ ...category, approvalRequired: event.target.checked })} />Require teacher approval</label><label className="flex items-center gap-2"><input type="checkbox" checked={category.active !== false} onChange={(event) => setCategory({ ...category, active: event.target.checked })} />Active</label></div>
              <div className="flex gap-2"><button type="submit" disabled={saving} className={discussionPrimaryButtonClass}>Save category</button>{category.id && <button type="button" onClick={() => setCategory(blankCategory)} className="rounded-lg px-3 py-2 text-sm text-gray-600">Cancel edit</button>}</div>
            </form>
          </section>
          <DiscussionKarmaSettings key={`${course.courseYearId}-${course.termId}`} course={course} onChanged={onChanged} />
          <section>
            <h3 className="font-semibold text-gray-900">Temporary posting restrictions</h3>
            <p className="mt-1 text-sm text-gray-500">Restricted students can still read.</p>
            <form onSubmit={saveRestriction} className="mt-3 grid gap-3 rounded-xl bg-gray-50 p-4 sm:grid-cols-2">
              <label className="text-sm text-gray-700">Student<select value={restriction.studentId} onChange={(event) => setRestriction({ ...restriction, studentId: event.target.value })} required className="mt-1 block w-full rounded-lg border border-gray-300 px-3 py-2"><option value="">Select student…</option>{students.map((student) => <option key={student.id || student.studentId} value={student.id || student.studentId}>{student.name || student.displayName || `${student.firstName || ''} ${student.lastName || ''}`.trim() || student.username}</option>)}</select></label>
              <label className="text-sm text-gray-700">Expires at<input type="datetime-local" value={localDateTimeValue(restriction.expiresAt)} onChange={(event) => setRestriction({ ...restriction, expiresAt: event.target.value })} required className="mt-1 block w-full rounded-lg border border-gray-300 px-3 py-2" /></label>
              <label className="text-sm text-gray-700">Karma penalty<input type="number" inputMode="numeric" step="1" min="0" max="1000000" value={restriction.karmaPenalty} onChange={(event) => setRestriction({ ...restriction, karmaPenalty: event.target.value })} required className="mt-1 block w-full rounded-lg border border-gray-300 px-3 py-2" /><span className="mt-1 block text-xs text-gray-500">The deduction remains after expiry. Remove the restriction to reverse it.</span></label>
              <label className="text-sm text-gray-700 sm:col-span-2">Reason<textarea value={restriction.reason} onChange={(event) => setRestriction({ ...restriction, reason: event.target.value })} required rows={2} className="mt-1 block w-full rounded-lg border border-gray-300 px-3 py-2" /></label>
              <button type="submit" disabled={saving} className={`${discussionPrimaryButtonClass} sm:col-span-2 sm:justify-self-start`}>Save restriction</button>
            </form>
            {restrictions.length > 0 && <ul className="mt-3 divide-y divide-gray-100 rounded-lg border border-gray-200">{restrictions.map((item) => { const student = students.find((itemStudent) => String(itemStudent.studentId || itemStudent.id) === String(item.studentId)); return <li key={item.id || item.studentId} className="flex items-center gap-3 p-3 text-sm"><div className="flex-1"><p className="font-medium">{item.studentName || item.name || (student && `${student.firstName || ''} ${student.lastName || ''}`.trim()) || student?.username || item.studentId}</p><p className="text-xs text-gray-500">{item.reason} · until {item.expiresAt ? new Date(item.expiresAt).toLocaleString() : 'no expiry'}{Number(item.karmaPenalty || 0) > 0 ? ` · −${Number(item.karmaPenalty).toLocaleString()} karma` : ''}</p></div><button type="button" onClick={() => removeRestriction(item.studentId)} className="text-xs text-red-600">Remove</button></li>; })}</ul>}
          </section>
        </div>
      </section>
    </div>
  );
}
