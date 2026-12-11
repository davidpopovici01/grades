import { useId, useRef, useState } from 'react';
import { MarkdownContent } from './MarkdownContent';
import { discussionPrimaryButtonClass } from './DiscussionUI';

export function DiscussionEntryForm({ kind = 'comment', admin = false, editing = null, onSubmit, onCancel, autoFocus = false }) {
  const [body, setBody] = useState(editing?.body || '');
  const [anonymous, setAnonymous] = useState(Boolean(editing?.anonymous));
  const [staffOnly, setStaffOnly] = useState(Boolean(editing?.staffOnly));
  const [preview, setPreview] = useState(false);
  const [images, setImages] = useState([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const fileRef = useRef(null);
  const fieldId = useId();
  const label = kind === 'answer' ? 'answer' : staffOnly ? 'staff-only note' : 'comment';

  const addImages = (event) => {
    const files = Array.from(event.target.files || []);
    event.target.value = '';
    if (files.length + images.length > 8) {
      setError('You can attach up to eight images.');
      return;
    }
    if (files.some((file) => !['image/jpeg', 'image/png', 'image/gif'].includes(file.type) || file.size > 10 * 1024 * 1024)) {
      setError('Images must be JPEG, PNG, or GIF and no larger than 10 MB.');
      return;
    }
    setImages((current) => [...current, ...files.map((file) => ({ file, altText: '', preview: URL.createObjectURL(file) }))]);
  };

  const submit = async (event) => {
    event.preventDefault();
    if (!body.trim()) return;
    if (images.some((image) => !image.altText.trim())) {
      setError('Add alt text for every image.');
      return;
    }
    setSaving(true);
    setError('');
    try {
      await onSubmit({ body, ...(!admin ? { anonymous } : {}), staffOnly: admin && !editing && staffOnly }, images);
      if (!editing) {
        setBody('');
        images.forEach((image) => URL.revokeObjectURL(image.preview));
        setImages([]);
      }
    } catch (err) {
      setError(err?.data?.error || err.message || `Could not save your ${label}.`);
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={submit} className="rounded-xl border border-gray-200 bg-gray-50 p-3">
      <div className="mb-2 flex items-center justify-between gap-3">
        <label htmlFor={`entry-${fieldId}`} className="text-sm font-medium text-gray-700">{editing ? `Edit ${label}` : `Write ${label === 'comment' ? 'a' : 'an'} ${label}`}</label>
        <button type="button" onClick={() => setPreview((value) => !value)} className="text-xs font-medium text-blue-700 hover:underline" aria-pressed={preview}>{preview ? 'Write' : 'Preview'}</button>
      </div>
      {preview ? <div className="min-h-24 rounded-lg border border-gray-200 bg-white p-3"><MarkdownContent>{body || '*Nothing to preview.*'}</MarkdownContent></div> : (
        <textarea id={`entry-${fieldId}`} value={body} onChange={(event) => setBody(event.target.value)} autoFocus={autoFocus} rows={kind === 'answer' ? 6 : 3} required maxLength={30000} placeholder={kind === 'answer' ? 'Explain your answer. Markdown and code blocks are supported.' : 'Ask for clarification or add to the conversation…'} className="w-full resize-y rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm" />
      )}
      <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-gray-600">
        {!admin && <label className="flex items-center gap-2"><input type="checkbox" checked={anonymous} onChange={(event) => setAnonymous(event.target.checked)} />Anonymous to classmates <span title="Your teacher can always see your name" aria-label="Your teacher can always see your name">ⓘ</span></label>}
        {admin && kind === 'comment' && !editing && <label className="flex items-center gap-2"><input type="checkbox" checked={staffOnly} onChange={(event) => setStaffOnly(event.target.checked)} />Staff-only note</label>}
        <button type="button" onClick={() => fileRef.current?.click()} className="font-medium text-gray-600 hover:text-gray-900">Add images</button>
        <input ref={fileRef} type="file" accept="image/jpeg,image/png,image/gif" multiple onChange={addImages} className="hidden" aria-label={`Add images to ${label}`} />
      </div>
      {images.length > 0 && <div className="mt-3 grid gap-2 sm:grid-cols-2">{images.map((image, index) => (
        <div key={image.preview} className="rounded-lg border border-gray-200 bg-white p-2">
          <img src={image.preview} alt="Upload preview" className="h-24 w-full rounded object-contain" />
          <label className="mt-1 block text-xs text-gray-700">Alt text<input value={image.altText} onChange={(event) => setImages((current) => current.map((item, itemIndex) => itemIndex === index ? { ...item, altText: event.target.value } : item))} required maxLength={500} className="mt-1 w-full rounded border border-gray-300 px-2 py-1" /></label>
          <button type="button" onClick={() => { URL.revokeObjectURL(image.preview); setImages((current) => current.filter((_, itemIndex) => itemIndex !== index)); }} className="mt-1 text-xs text-red-600">Remove</button>
        </div>
      ))}</div>}
      {error && <p className="mt-2 text-sm text-red-600" role="alert">{error}</p>}
      <div className="mt-3 flex justify-end gap-2">
        {onCancel && <button type="button" onClick={onCancel} disabled={saving} className="rounded-lg px-3 py-1.5 text-sm text-gray-600 hover:bg-gray-100">Cancel</button>}
        <button type="submit" disabled={saving || !body.trim()} className={discussionPrimaryButtonClass}>{saving ? 'Saving…' : editing ? 'Save changes' : `Post ${label}`}</button>
      </div>
    </form>
  );
}
