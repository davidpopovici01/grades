import { useCallback, useEffect, useRef, useState } from 'react';
import { getDiscussionKarmaSettings, resetDiscussionKarmaSettings, saveDiscussionKarmaSettings } from '../api';
import { discussionError } from '../discussionFormat';
import { KARMA_CONFIGURABLE_LOSS_RULES, KARMA_EARN_RULES } from '../discussionKarma';
import { DiscussionError, DiscussionLoading, discussionButtonClass, discussionPrimaryButtonClass } from './DiscussionUI';
import { inputClass } from '../ui';

function KarmaNumberInput({ label, value, onChange, min = 0, max = 1000000 }) {
  return (
    <label className="block text-sm text-gray-700">
      {label}
      <input type="number" inputMode="numeric" step="1" min={min} max={max} required value={value} onChange={(event) => onChange(event.target.value)} className={`${inputClass} mt-1`} />
    </label>
  );
}

function validateSettings(settings) {
  const payload = {};
  for (const rule of [...KARMA_EARN_RULES, ...KARMA_CONFIGURABLE_LOSS_RULES]) {
    const raw = String(settings[rule.key] ?? '').trim();
    if (!/^\d+$/.test(raw) || Number(raw) > 1000000) return { error: `${rule.label} must be a whole number from 0 to 1,000,000.` };
    payload[rule.key] = Number(raw);
  }
  const otherFields = [
    ['downvoteThreshold', 'Downvote threshold', 1, 1000000],
    ['minimumDisplayedKarma', 'Minimum displayed karma', 0, 1000000000],
    ['laterLevelInterval', 'Later-level interval', 1, 1000000],
  ];
  for (const [key, label, min, max] of otherFields) {
    const raw = String(settings[key] ?? '').trim();
    if (!/^\d+$/.test(raw) || Number(raw) < min || Number(raw) > max) return { error: `${label} must be a whole number from ${min.toLocaleString()} to ${max.toLocaleString()}.` };
    payload[key] = Number(raw);
  }
  if (!Array.isArray(settings.levels) || settings.levels.length < 1 || settings.levels.length > 64) return { error: 'Levels must contain between 1 and 64 entries.' };
  let previousThreshold = -1;
  const levels = [];
  for (let index = 0; index < settings.levels.length; index += 1) {
    const level = settings.levels[index];
    const title = String(level.title || '').trim();
    const rawThreshold = String(level.threshold ?? '').trim();
    if (!title || title.length > 80) return { error: `Level ${index + 1} title must contain 1 to 80 characters.` };
    if (!/^\d+$/.test(rawThreshold) || Number(rawThreshold) > 1000000000) return { error: `Level ${index + 1} threshold must be a whole number from 0 to 1,000,000,000.` };
    const threshold = Number(rawThreshold);
    if (index === 0 && threshold !== 0) return { error: 'Level 1 threshold must be 0.' };
    if (threshold <= previousThreshold) return { error: 'Level thresholds must be strictly increasing.' };
    previousThreshold = threshold;
    levels.push({ level: index + 1, threshold, title });
  }
  return { settings: { ...payload, levels } };
}

export function DiscussionKarmaSettings({ course, onChanged }) {
  const [settings, setSettings] = useState(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [resetting, setResetting] = useState(false);
  const request = useRef(0);

  const load = useCallback(() => {
    const currentRequest = ++request.current;
    setLoading(true);
    setError('');
    return getDiscussionKarmaSettings(course)
      .then((result) => { if (currentRequest === request.current) setSettings(result); })
      .catch((err) => { if (currentRequest === request.current) setError(discussionError(err, 'Karma settings could not be loaded.')); })
      .finally(() => { if (currentRequest === request.current) setLoading(false); });
  }, [course]);

  useEffect(() => {
    Promise.resolve().then(load);
    return () => { request.current += 1; };
  }, [load]);

  const changed = () => {
    onChanged?.();
    window.dispatchEvent(new CustomEvent('discussion-karma:changed'));
  };

  const save = async (event) => {
    event.preventDefault();
    setNotice('');
    const validated = validateSettings(settings);
    if (validated.error) {
      setError(validated.error);
      return;
    }
    setSaving(true);
    setError('');
    try {
      const saved = await saveDiscussionKarmaSettings(course, validated.settings);
      setSettings(saved);
      setNotice('Karma settings saved.');
      changed();
    } catch (err) {
      setError(discussionError(err, 'Karma settings could not be saved.'));
    } finally {
      setSaving(false);
    }
  };

  const reset = async () => {
    if (!window.confirm('Reset all karma rules and levels to their defaults?')) return;
    setResetting(true);
    setError('');
    setNotice('');
    try {
      const defaults = await resetDiscussionKarmaSettings(course);
      setSettings(defaults);
      setNotice('Karma settings reset to defaults.');
      changed();
    } catch (err) {
      setError(discussionError(err, 'Karma settings could not be reset.'));
    } finally {
      setResetting(false);
    }
  };

  const setRule = (key, value) => {
    setSettings((current) => ({ ...current, [key]: value }));
    setNotice('');
  };
  const setLevel = (index, key, value) => {
    setSettings((current) => ({ ...current, levels: current.levels.map((level, levelIndex) => levelIndex === index ? { ...level, [key]: value } : level) }));
    setNotice('');
  };
  const moveLevel = (index, offset) => {
    setSettings((current) => {
      const levels = [...current.levels];
      const [moved] = levels.splice(index, 1);
      levels.splice(index + offset, 0, moved);
      return { ...current, levels: levels.map((level, levelIndex) => ({ ...level, level: levelIndex + 1 })) };
    });
    setNotice('');
  };
  const removeLevel = (index) => {
    setSettings((current) => ({ ...current, levels: current.levels.filter((_, levelIndex) => levelIndex !== index).map((level, levelIndex) => ({ ...level, level: levelIndex + 1 })) }));
    setNotice('');
  };
  const addLevel = () => {
    setSettings((current) => {
      const last = current.levels[current.levels.length - 1];
      const interval = Number(current.laterLevelInterval) || 1;
      const threshold = last ? Number(last.threshold || 0) + interval : 0;
      return { ...current, levels: [...current.levels, { level: current.levels.length + 1, threshold, title: '' }] };
    });
    setNotice('');
  };

  return (
    <section aria-labelledby="karma-settings-heading">
      <h3 id="karma-settings-heading" className="font-semibold text-gray-900">Karma</h3>
      {error && !settings && <div className="mt-3"><DiscussionError error={error} onRetry={load} /></div>}
      {notice && <p className="mt-3 rounded-lg bg-green-50 p-3 text-sm text-green-700" role="status">{notice}</p>}
      {loading && !settings ? <DiscussionLoading label="Loading karma settings…" /> : settings && (
        <form onSubmit={save} noValidate className="mt-3 space-y-5 rounded-xl bg-gray-50 p-4" aria-busy={saving || resetting}>
          <fieldset disabled={saving || resetting || loading} className="contents">
          <section>
            <h4 className="text-sm font-semibold text-gray-900">Earned points</h4>
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              {KARMA_EARN_RULES.map((rule) => <KarmaNumberInput key={rule.key} label={rule.label} value={settings[rule.key]} onChange={(value) => setRule(rule.key, value)} />)}
            </div>
          </section>
          <section>
            <h4 className="text-sm font-semibold text-gray-900">Lost points</h4>
            <p className="mt-1 text-xs text-gray-500">Enter positive amounts to subtract.</p>
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              {KARMA_CONFIGURABLE_LOSS_RULES.map((rule) => <KarmaNumberInput key={rule.key} label={rule.label} value={settings[rule.key]} onChange={(value) => setRule(rule.key, value)} />)}
              <KarmaNumberInput label="Student downvotes before threshold penalty" value={settings.downvoteThreshold} onChange={(value) => setRule('downvoteThreshold', value)} min={1} />
            </div>
          </section>
          <section>
            <h4 className="text-sm font-semibold text-gray-900">Score and levels</h4>
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              <KarmaNumberInput label="Minimum displayed karma" value={settings.minimumDisplayedKarma} onChange={(value) => setRule('minimumDisplayedKarma', value)} max={1000000000} />
              <KarmaNumberInput label="Karma between later levels" value={settings.laterLevelInterval} onChange={(value) => setRule('laterLevelInterval', value)} min={1} />
            </div>
          </section>
          <section>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h4 className="text-sm font-semibold text-gray-900">Titles and thresholds</h4>
              <button type="button" onClick={addLevel} disabled={settings.levels.length >= 64 || saving || resetting} className={discussionButtonClass}>Add level</button>
            </div>
            <div className="mt-3 space-y-3">
              {settings.levels.map((level, index) => (
                <fieldset key={level.level} className="rounded-lg border border-gray-200 bg-white p-3">
                  <legend className="px-1 text-xs font-semibold text-gray-600">Level {index + 1}</legend>
                  <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_150px]">
                    <label className="block text-sm text-gray-700">Title<input type="text" required maxLength={80} value={level.title} onChange={(event) => setLevel(index, 'title', event.target.value)} className={`${inputClass} mt-1`} /></label>
                    <KarmaNumberInput label="Minimum karma" value={level.threshold} onChange={(value) => setLevel(index, 'threshold', value)} max={1000000000} />
                  </div>
                  <div className="mt-3 flex flex-wrap gap-1" aria-label={`Reorder level ${index + 1}`}>
                    <button type="button" onClick={() => moveLevel(index, -1)} disabled={index === 0 || saving || resetting} className={discussionButtonClass}><span aria-hidden="true">↑</span><span className="sr-only">Move level {index + 1} up</span></button>
                    <button type="button" onClick={() => moveLevel(index, 1)} disabled={index === settings.levels.length - 1 || saving || resetting} className={discussionButtonClass}><span aria-hidden="true">↓</span><span className="sr-only">Move level {index + 1} down</span></button>
                    <button type="button" onClick={() => removeLevel(index)} disabled={settings.levels.length === 1 || saving || resetting} className={`${discussionButtonClass} text-red-700`}>Remove<span className="sr-only"> level {index + 1}</span></button>
                  </div>
                </fieldset>
              ))}
            </div>
          </section>
          {error && <p className="text-sm text-red-700" role="alert">{error}</p>}
          <div className="flex flex-wrap gap-2 border-t border-gray-200 pt-4">
            <button type="submit" disabled={saving || resetting || loading} className={discussionPrimaryButtonClass}>{saving ? 'Saving…' : 'Save karma settings'}</button>
            <button type="button" onClick={reset} disabled={saving || resetting || loading} className={`${discussionButtonClass} text-red-700`}>{resetting ? 'Resetting…' : 'Reset defaults'}</button>
          </div>
          </fieldset>
        </form>
      )}
    </section>
  );
}
