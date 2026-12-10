export function formatDiscussionDate(value, includeTime = true) {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleString([], includeTime
    ? { dateStyle: 'medium', timeStyle: 'short' }
    : { dateStyle: 'medium' });
}

export function formatRelativeDate(value) {
  if (!value) return '';
  const time = new Date(value).getTime();
  if (Number.isNaN(time)) return '';
  const seconds = Math.round((time - Date.now()) / 1000);
  const absolute = Math.abs(seconds);
  const formatter = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  if (absolute < 60) return formatter.format(seconds, 'second');
  if (absolute < 3600) return formatter.format(Math.round(seconds / 60), 'minute');
  if (absolute < 86400) return formatter.format(Math.round(seconds / 3600), 'hour');
  if (absolute < 604800) return formatter.format(Math.round(seconds / 86400), 'day');
  return formatDiscussionDate(value, false);
}

export function discussionAuthor(item, admin = false) {
  const author = item?.author || {};
  return item?.authorLabel
    || author.displayName
    || author.name
    || (admin ? item?.authorName || item?.actorName : null)
    || item?.anonymousAlias
    || (item?.anonymous ? 'Anonymous classmate' : item?.teacher ? 'Teacher' : 'Classmate');
}

export function discussionType(thread) {
  const type = thread?.type || thread?.threadType || 'question';
  return type.charAt(0).toUpperCase() + type.slice(1);
}

export function reactionState(item, kind) {
  const reactions = item?.reactions || {};
  const reaction = reactions?.[kind];
  return {
    count: Number(item?.[`${kind}Count`] ?? reaction?.count ?? (kind === 'helpful' ? item?.helpfulCount : item?.meTooCount) ?? 0),
    active: Boolean(item?.[`${kind}ByMe`] ?? reaction?.active ?? reaction?.reacted ?? false),
  };
}

export function localDateTimeValue(value) {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 16);
}

export function isoDateTimeValue(value) {
  return value ? new Date(value).toISOString() : null;
}

export function discussionError(error, fallback = 'Something went wrong. Please try again.') {
  return error?.data?.error || error?.message || fallback;
}
