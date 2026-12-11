import { useEffect, useRef, useState } from 'react';

const EMOJIS = [
  ['👍', 'Thumbs up'],
  ['❤️', 'Heart'],
  ['😂', 'Laughing'],
  ['🎉', 'Celebration'],
  ['😮', 'Surprised'],
  ['😢', 'Crying'],
  ['🙏', 'Thank you'],
  ['🔥', 'Fire'],
];

export function DiscussionReactions({ thread, admin = false, readOnly = false, onReaction }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState('');
  const triggerRef = useRef(null);
  const restoreFocus = useRef(false);
  const reactions = thread.emojiReactions || {};
  const canReact = !admin && !readOnly;

  useEffect(() => {
    if (!restoreFocus.current || open || busy) return;
    restoreFocus.current = false;
    const active = document.activeElement;
    if (!active || !active.isConnected || active === document.body) triggerRef.current?.focus();
  }, [open, busy]);

  const react = async (emoji) => {
    const active = Boolean(reactions[emoji]?.active);
    restoreFocus.current = true;
    setBusy(emoji);
    try {
      await onReaction(emoji, !active);
      setOpen(false);
    } catch {
      // The thread displays the request error.
    } finally {
      setBusy('');
    }
  };

  const buttonClass = (active) => `inline-flex min-h-8 items-center gap-1 rounded-full border px-2.5 py-1 text-sm disabled:cursor-not-allowed disabled:opacity-50 ${active ? 'border-blue-300 bg-blue-50' : 'border-gray-200 bg-white hover:bg-gray-50'}`;

  return (
    <div className="relative flex flex-wrap items-center gap-1.5" aria-label="Emoji reactions">
      {EMOJIS.filter(([emoji]) => Number(reactions[emoji]?.count || 0) > 0).map(([emoji, label]) => (
        <button
          key={emoji}
          type="button"
          disabled={!canReact || Boolean(busy)}
          onClick={() => react(emoji)}
          aria-label={`${label}, ${reactions[emoji].count}`}
          aria-pressed={Boolean(reactions[emoji]?.active)}
          className={buttonClass(Boolean(reactions[emoji]?.active))}
        >
          <span aria-hidden="true">{emoji}</span><span>{reactions[emoji].count}</span>
        </button>
      ))}
      {canReact && (
        <>
          <button ref={triggerRef} type="button" onClick={() => setOpen((value) => !value)} disabled={Boolean(busy)} aria-label="Add emoji reaction" aria-expanded={open} className="min-h-8 rounded-full border border-gray-200 bg-white px-2.5 py-1 text-sm text-gray-600 hover:bg-gray-50 disabled:opacity-50">React</button>
          {open && (
            <div className="absolute left-0 top-9 z-20 flex max-w-64 flex-wrap gap-1 rounded-lg border border-gray-200 bg-white p-2 shadow-lg">
              {EMOJIS.map(([emoji, label]) => (
                <button key={emoji} type="button" onClick={() => react(emoji)} disabled={Boolean(busy)} aria-label={label} aria-pressed={Boolean(reactions[emoji]?.active)} className={`${buttonClass(Boolean(reactions[emoji]?.active))} justify-center px-2`}>
                  <span aria-hidden="true">{emoji}</span>
                </button>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}
