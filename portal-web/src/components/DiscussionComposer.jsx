import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { getRelatedDiscussions } from '../api';
import { discussionError, isoDateTimeValue, localDateTimeValue } from '../discussionFormat';
import { MarkdownContent } from './MarkdownContent';
import { discussionPrimaryButtonClass } from './DiscussionUI';

const draftKey = (course, admin, accountId) => `discussion-draft-${admin ? 'teacher' : 'student'}-${encodeURIComponent(accountId || 'unknown')}-${course.courseYearId}-${course.termId}`;

function initialForm(course, admin, editing, accountId) {
  if (editing) {
    return {
      type: editing.type || 'question',
      title: editing.title || '',
      body: editing.body || '',
      categoryId: editing.categoryId || editing.category?.id || '',
      anonymous: Boolean(editing.anonymous),
      private: Boolean(editing.private),
      scheduledAt: localDateTimeValue(editing.scheduledAt),
      poll: editing.poll ? {
        multipleChoice: Boolean(editing.poll.multipleChoice),
        opensAt: localDateTimeValue(editing.poll.opensAt),
        closesAt: localDateTimeValue(editing.poll.closesAt),
        resultVisibility: editing.poll.resultVisibility || 'after_vote',
        allowRevote: Boolean(editing.poll.allowRevote),
        options: (editing.poll.options || []).map((option) => option.text || option.label || ''),
      } : null,
    };
  }
  const blank = {
    type: admin ? 'announcement' : 'question', title: '', body: '', categoryId: '', anonymous: false,
    private: false, scheduledAt: '', poll: null,
  };
  try {
    const draft = JSON.parse(localStorage.getItem(draftKey(course, admin, accountId)) || 'null');
    return draft ? { ...blank, ...draft } : blank;
  } catch {
    return blank;
  }
}

function emptyPoll() {
  return { multipleChoice: false, opensAt: '', closesAt: '', resultVisibility: 'after_vote', allowRevote: false, options: ['', ''] };
}

export function DiscussionComposer({ course, admin, accountId, categories, editing, onClose, onSubmit }) {
  const [form, setForm] = useState(() => initialForm(course, admin, editing, accountId));
  const [mode, setMode] = useState('write');
  const [images, setImages] = useState([]);
  const [related, setRelated] = useState([]);
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const titleRef = useRef(null);
  const fileRef = useRef(null);
  const imagesRef = useRef(images);

  useEffect(() => {
    imagesRef.current = images;
  }, [images]);

  const set = (key, value) => setForm((current) => ({ ...current, [key]: value }));
  const setPoll = (key, value) => setForm((current) => ({ ...current, poll: { ...current.poll, [key]: value } }));

  useEffect(() => {
    const previousFocus = document.activeElement;
    titleRef.current?.focus();
    const onKeyDown = (event) => {
      if (event.key === 'Escape' && !submitting) onClose();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('keydown', onKeyDown);
      previousFocus?.focus();
    };
  }, [onClose, submitting]);

  useEffect(() => () => {
    imagesRef.current.forEach((image) => URL.revokeObjectURL(image.preview));
  }, []);

  useEffect(() => {
    if (editing) return;
    const { ...draft } = form;
    localStorage.setItem(draftKey(course, admin, accountId), JSON.stringify(draft));
  }, [form, course, admin, accountId, editing]);

  useEffect(() => {
    let active = true;
    if (form.type !== 'question' || form.title.trim().length < 5 || editing) {
      Promise.resolve().then(() => { if (active) setRelated([]); });
      return () => { active = false; };
    }
    const timer = window.setTimeout(() => {
      getRelatedDiscussions(course, form.title.trim(), admin)
        .then((data) => { if (active) setRelated(data.threads.slice(0, 4)); })
        .catch(() => { if (active) setRelated([]); });
    }, 450);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [course, form.title, form.type, admin, editing]);

  const chooseCategory = (categoryId) => {
    const previous = categories.find((category) => String(category.id) === String(form.categoryId));
    const next = categories.find((category) => String(category.id) === String(categoryId));
    setForm((current) => ({
      ...current,
      categoryId,
      body: next?.template && (!current.body.trim() || current.body === previous?.template) ? next.template : current.body,
    }));
  };

  const chooseType = (type) => {
    setForm((current) => ({ ...current, type, poll: type === 'poll' ? current.poll || emptyPoll() : current.poll }));
  };

  const addImages = (event) => {
    const picked = Array.from(event.target.files || []);
    event.target.value = '';
    setError('');
    const remaining = 8 - images.length;
    if (picked.length > remaining) {
      setError('You can attach up to eight images to one post.');
      return;
    }
    const invalid = picked.find((file) => !['image/jpeg', 'image/png', 'image/gif'].includes(file.type) || file.size > 10 * 1024 * 1024);
    if (invalid) {
      setError(`${invalid.name} is not a JPEG, PNG, or GIF under 10 MB.`);
      return;
    }
    setImages((current) => [...current, ...picked.map((file) => ({ file, altText: '', preview: URL.createObjectURL(file) }))]);
  };

  const removeImage = (index) => {
    setImages((current) => {
      URL.revokeObjectURL(current[index].preview);
      return current.filter((_, itemIndex) => itemIndex !== index);
    });
  };

  const submit = async (event) => {
    event.preventDefault();
    setError('');
    if (!form.title.trim() || !form.body.trim()) {
      setError('Add both a title and a message before posting.');
      return;
    }
    if (images.some((image) => !image.altText.trim())) {
      setError('Describe every image with alt text so classmates using screen readers can understand it.');
      return;
    }
    if (form.type === 'poll') {
      const options = form.poll?.options?.map((option) => option.trim()).filter(Boolean) || [];
      if (options.length < 2) {
        setError('A poll needs at least two non-empty choices.');
        return;
      }
      if (form.poll.opensAt && form.poll.closesAt && new Date(form.poll.opensAt) >= new Date(form.poll.closesAt)) {
        setError('The poll closing time must be after its opening time.');
        return;
      }
      if (form.poll.resultVisibility === 'after_close' && !form.poll.closesAt) {
        setError('Choose a closing time so students know when poll results become visible.');
        return;
      }
    }
    const body = {
      courseYearId: course.courseYearId,
      termId: course.termId,
      kind: form.type,
      title: form.title.trim(),
      body: form.body,
      categoryId: form.categoryId ? Number(form.categoryId) : null,
      ...(!admin ? { anonymous: form.anonymous, private: form.private } : {}),
      scheduledAt: admin && form.type === 'announcement' ? isoDateTimeValue(form.scheduledAt) : null,
      poll: form.type === 'poll' ? {
        multipleChoice: form.poll.multipleChoice,
        opensAt: isoDateTimeValue(form.poll.opensAt),
        closesAt: isoDateTimeValue(form.poll.closesAt),
        resultsVisibility: form.poll.resultVisibility,
        allowRevote: form.poll.allowRevote,
        options: form.poll.options.map((text) => text.trim()).filter(Boolean),
      } : null,
    };
    setSubmitting(true);
    try {
      await onSubmit(body, images, editing);
      if (!editing) localStorage.removeItem(draftKey(course, admin, accountId));
    } catch (err) {
      setError(discussionError(err, 'Your post could not be saved. Your draft is still here.'));
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-gray-950/50 p-0 backdrop-blur-sm sm:items-center sm:p-6" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && !submitting && onClose()}>
      <section role="dialog" aria-modal="true" aria-labelledby="discussion-composer-title" className="flex max-h-[95vh] w-full max-w-4xl flex-col overflow-hidden rounded-t-2xl bg-white shadow-2xl sm:rounded-2xl">
        <header className="flex items-center justify-between border-b border-gray-200 px-5 py-4 sm:px-6">
          <div>
            <h2 id="discussion-composer-title" className="text-lg font-semibold text-gray-900">{editing ? 'Edit post' : 'Create a post'}</h2>
            {!editing && <p className="text-xs text-gray-500">Your text draft is saved in this browser. Selected images are not.</p>}
          </div>
          <button type="button" onClick={onClose} disabled={submitting} className="rounded-lg p-2 text-xl leading-none text-gray-500 hover:bg-gray-100" aria-label="Close composer">×</button>
        </header>

        <form onSubmit={submit} className="min-h-0 flex-1 overflow-y-auto px-5 py-5 sm:px-6">
          <fieldset className="mb-5" disabled={Boolean(editing)}>
            <legend className="mb-2 text-sm font-medium text-gray-700">What would you like to post?</legend>
            <div className="flex flex-wrap gap-2">
              {(admin ? ['announcement', 'question', 'statement', 'poll'] : ['question', 'statement', 'poll']).map((type) => (
                <button key={type} type="button" onClick={() => chooseType(type)} aria-pressed={form.type === type} className={`rounded-lg border px-3 py-2 text-sm font-medium capitalize disabled:opacity-60 ${form.type === type ? 'border-blue-600 bg-blue-50 text-blue-700' : 'border-gray-300 text-gray-600 hover:bg-gray-50'}`}>
                  {type === 'statement' ? 'Discussion' : type}
                </button>
              ))}
            </div>
          </fieldset>

          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_220px]">
            <label className="block text-sm font-medium text-gray-700">Title
              <input ref={titleRef} value={form.title} onChange={(event) => set('title', event.target.value)} maxLength={200} required placeholder={form.type === 'question' ? 'What would you like help with?' : 'Give your post a clear title'} className="mt-1.5 w-full rounded-lg border border-gray-300 px-3 py-2 font-normal" />
            </label>
            <label className="block text-sm font-medium text-gray-700">Category
              <select value={form.categoryId} onChange={(event) => chooseCategory(event.target.value)} className="mt-1.5 w-full rounded-lg border border-gray-300 px-3 py-2 font-normal">
                <option value="">General</option>
                {categories.filter((category) => category.active !== false).map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}
              </select>
            </label>
          </div>

          {related.length > 0 && form.type === 'question' && (
            <aside className="mt-4 rounded-lg border border-blue-100 bg-blue-50 p-3" aria-label="Similar questions">
              <h3 className="text-sm font-semibold text-blue-900">Similar questions</h3>
              <p className="text-xs text-blue-800">Check whether one of these already answers your question.</p>
              <ul className="mt-2 space-y-1">
                {related.map((thread) => <li key={thread.id}><Link to={`${admin ? '/admin' : ''}/discussion/${thread.id}`} onClick={onClose} className="text-sm text-blue-800 underline underline-offset-2">{thread.title}</Link></li>)}
              </ul>
            </aside>
          )}

          <div className="mt-5 overflow-hidden rounded-lg border border-gray-300">
            <div className="flex items-center justify-between border-b border-gray-200 bg-gray-50 px-3 py-2">
              <div className="flex gap-1" role="tablist" aria-label="Message editor">
                <button type="button" role="tab" aria-selected={mode === 'write'} onClick={() => setMode('write')} className={`rounded px-3 py-1 text-sm ${mode === 'write' ? 'bg-white font-medium text-gray-900 shadow-sm' : 'text-gray-600'}`}>Write</button>
                <button type="button" role="tab" aria-selected={mode === 'preview'} onClick={() => setMode('preview')} className={`rounded px-3 py-1 text-sm ${mode === 'preview' ? 'bg-white font-medium text-gray-900 shadow-sm' : 'text-gray-600'}`}>Preview</button>
              </div>
              <span className="text-xs text-gray-500">Markdown supported</span>
            </div>
            <label className="sr-only" htmlFor="discussion-body">Message</label>
            {mode === 'write' ? (
              <textarea id="discussion-body" value={form.body} onChange={(event) => set('body', event.target.value)} required rows={10} maxLength={30000} placeholder="Include context, what you tried, and where you got stuck. Use ``` for code blocks." className="block min-h-56 w-full resize-y border-0 px-4 py-3 font-mono text-sm leading-6 focus:ring-0" />
            ) : (
              <div className="min-h-56 px-4 py-3" role="tabpanel"><MarkdownContent>{form.body || '*Nothing to preview yet.*'}</MarkdownContent></div>
            )}
          </div>

          {form.type === 'poll' && form.poll && (
            <fieldset className="mt-5 space-y-4 rounded-xl border border-violet-200 bg-violet-50/50 p-4 disabled:opacity-70" disabled={Boolean(editing)}>
              <legend className="px-1 text-sm font-semibold text-violet-900">Poll settings{editing && ' (fixed after posting)'}</legend>
              <div>
                <span className="mb-2 block text-sm font-medium text-gray-700">Choices</span>
                {form.poll.options.map((option, index) => (
                  <div key={index} className="mb-2 flex gap-2">
                    <label className="sr-only" htmlFor={`poll-option-${index}`}>Choice {index + 1}</label>
                    <input id={`poll-option-${index}`} value={option} onChange={(event) => setPoll('options', form.poll.options.map((item, itemIndex) => itemIndex === index ? event.target.value : item))} maxLength={300} placeholder={`Choice ${index + 1}`} className="min-w-0 flex-1 rounded-lg border border-gray-300 bg-white px-3 py-2 text-sm" />
                    {form.poll.options.length > 2 && <button type="button" onClick={() => setPoll('options', form.poll.options.filter((_, itemIndex) => itemIndex !== index))} className="px-2 text-sm text-red-600" aria-label={`Remove choice ${index + 1}`}>Remove</button>}
                  </div>
                ))}
                <button type="button" onClick={() => setPoll('options', [...form.poll.options, ''])} disabled={form.poll.options.length >= 12} className="text-sm font-medium text-blue-700 hover:underline disabled:opacity-40">Add choice</button>
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                <label className="text-sm text-gray-700">Opens at (optional)<input type="datetime-local" value={form.poll.opensAt} onChange={(event) => setPoll('opensAt', event.target.value)} className="mt-1 block w-full rounded-lg border border-gray-300 bg-white px-3 py-2" /></label>
                <label className="text-sm text-gray-700">Closes at (optional)<input type="datetime-local" value={form.poll.closesAt} onChange={(event) => setPoll('closesAt', event.target.value)} className="mt-1 block w-full rounded-lg border border-gray-300 bg-white px-3 py-2" /></label>
                <label className="text-sm text-gray-700">Results visible
                  <select value={form.poll.resultVisibility} onChange={(event) => setPoll('resultVisibility', event.target.value)} className="mt-1 block w-full rounded-lg border border-gray-300 bg-white px-3 py-2">
                    <option value="after_vote">After voting</option><option value="after_close">After poll closes</option><option value="always">Always</option><option value="teachers">Teacher only</option>
                  </select>
                </label>
              </div>
              <div className="flex flex-wrap gap-5 text-sm text-gray-700">
                <label className="flex items-center gap-2"><input type="checkbox" checked={form.poll.multipleChoice} onChange={(event) => setPoll('multipleChoice', event.target.checked)} />Allow multiple choices</label>
                <label className="flex items-center gap-2"><input type="checkbox" checked={form.poll.allowRevote} onChange={(event) => setPoll('allowRevote', event.target.checked)} />Allow changing votes</label>
              </div>
            </fieldset>
          )}

          <div className="mt-5 rounded-xl border border-gray-200 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div><h3 className="text-sm font-semibold text-gray-800">Images</h3><p className="text-xs text-gray-500">JPEG, PNG, or GIF · 10 MB each · up to 8</p></div>
              <button type="button" onClick={() => fileRef.current?.click()} disabled={images.length >= 8} className="rounded-lg border border-gray-300 px-3 py-1.5 text-sm font-medium text-gray-700 hover:bg-gray-50 disabled:opacity-40">Choose images</button>
              <input ref={fileRef} type="file" accept="image/jpeg,image/png,image/gif" multiple onChange={addImages} className="hidden" aria-label="Choose discussion images" />
            </div>
            {images.length > 0 && <div className="mt-4 grid gap-4 sm:grid-cols-2">{images.map((image, index) => (
              <div key={image.preview} className="rounded-lg border border-gray-200 p-3">
                <img src={image.preview} alt="Selected upload preview" className="h-32 w-full rounded object-contain bg-gray-50" />
                <p className="mt-2 truncate text-xs text-gray-500">{image.file.name}</p>
                <label className="mt-2 block text-xs font-medium text-gray-700">Image description (alt text)
                  <textarea value={image.altText} onChange={(event) => setImages((current) => current.map((item, itemIndex) => itemIndex === index ? { ...item, altText: event.target.value } : item))} rows={2} maxLength={500} required placeholder="Describe the meaningful content" className="mt-1 w-full rounded-lg border border-gray-300 px-2 py-1.5 text-sm font-normal" />
                </label>
                <button type="button" onClick={() => removeImage(index)} className="mt-1 text-xs font-medium text-red-600 hover:underline">Remove image</button>
              </div>
            ))}</div>}
          </div>

          {!admin && (
            <fieldset className="mt-5 rounded-xl border border-gray-200 p-4">
              <legend className="px-1 text-sm font-semibold text-gray-800">Who can see your name?</legend>
              <label className="flex items-start gap-3 py-2 text-sm"><input type="radio" name="anonymous" checked={!form.anonymous} onChange={() => set('anonymous', false)} className="mt-1" /><span><span className="font-medium text-gray-800">Show my name</span><span className="block text-xs text-gray-500">Classmates and your teacher can see your name.</span></span></label>
              <label className="flex items-start gap-3 py-2 text-sm"><input type="radio" name="anonymous" checked={form.anonymous} onChange={() => set('anonymous', true)} className="mt-1" /><span><span className="font-medium text-gray-800">Anonymous to classmates</span><span className="block text-xs text-gray-500">Classmates see a pseudonym unique to this thread. Your teacher can always see your real name.</span></span></label>
              <label className="mt-2 flex items-start gap-3 border-t border-gray-100 pt-3 text-sm"><input type="checkbox" checked={form.private} onChange={(event) => set('private', event.target.checked)} className="mt-1" /><span><span className="font-medium text-gray-800">Private to teacher</span><span className="block text-xs text-gray-500">Only you and your teacher can read this thread. This is separate from classmate anonymity.</span></span></label>
            </fieldset>
          )}

          {admin && form.type === 'announcement' && (
            <label className="mt-5 block rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm font-medium text-amber-900">Schedule announcement (optional)
              <input type="datetime-local" value={form.scheduledAt} onChange={(event) => set('scheduledAt', event.target.value)} className="mt-2 block w-full rounded-lg border border-amber-300 bg-white px-3 py-2 font-normal sm:max-w-xs" />
              <span className="mt-1 block text-xs font-normal">Leave blank to publish immediately. Times use your browser’s local timezone.</span>
            </label>
          )}

          {error && <div className="mt-4 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700" role="alert">{error}</div>}
        </form>

        <footer className="flex items-center justify-end gap-3 border-t border-gray-200 bg-gray-50 px-5 py-4 sm:px-6">
          <button type="button" onClick={onClose} disabled={submitting} className="rounded-lg px-3 py-2 text-sm font-medium text-gray-600 hover:bg-gray-100">Cancel</button>
          <button type="button" onClick={submit} disabled={submitting} className={discussionPrimaryButtonClass}>{submitting ? 'Saving…' : editing ? 'Save changes' : form.scheduledAt && form.type === 'announcement' ? 'Schedule announcement' : 'Post to class'}</button>
        </footer>
      </section>
    </div>
  );
}
