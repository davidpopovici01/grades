import { useEffect, useState } from 'react';
import { discussionAttachmentURL, getAdminDiscussionAttachment } from '../api';

function AdminAttachmentImage({ attachment, alt }) {
  const [url, setUrl] = useState('');
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let objectURL = '';
    let active = true;
    getAdminDiscussionAttachment(attachment.id)
      .then((blob) => {
        if (!active) return;
        objectURL = URL.createObjectURL(blob);
        setUrl(objectURL);
      })
      .catch(() => active && setFailed(true));
    return () => {
      active = false;
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [attachment.id]);

  if (failed) return <p className="text-xs text-red-600">This image could not be loaded.</p>;
  if (!url) return <div className="h-32 animate-pulse rounded-lg bg-gray-100" role="status"><span className="sr-only">Loading image</span></div>;
  return <img src={url} alt={alt} className="max-h-96 w-auto max-w-full rounded-lg border border-gray-200 object-contain" />;
}

export function DiscussionAttachments({ attachments = [], admin = false, onDelete }) {
  if (!attachments.length) return null;
  return (
    <div className="mt-4 grid gap-3 sm:grid-cols-2">
      {attachments.map((attachment) => {
        const alt = attachment.altText || attachment.alt || attachment.originalName || 'Discussion attachment';
        return (
          <figure key={attachment.id} className="min-w-0">
            {admin ? (
              <AdminAttachmentImage attachment={attachment} alt={alt} />
            ) : (
              <img
                src={discussionAttachmentURL(attachment.id)}
                alt={alt}
                className="max-h-96 w-auto max-w-full rounded-lg border border-gray-200 object-contain"
                loading="lazy"
              />
            )}
            <figcaption className="mt-1 flex items-start justify-between gap-2 text-xs text-gray-500">
              <span>{alt}</span>
              {onDelete && (
                <button type="button" onClick={() => onDelete(attachment)} className="shrink-0 text-red-600 hover:underline">
                  Remove
                </button>
              )}
            </figcaption>
          </figure>
        );
      })}
    </div>
  );
}
