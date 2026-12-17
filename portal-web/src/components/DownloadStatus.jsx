import { useEffect, useRef, useState } from 'react';
import { DOWNLOAD_EVENT, DOWNLOAD_RESET_EVENT, cancelDownload } from '../downloads';
import { formatSize } from '../format';

function DownloadItem({ download, onDismiss }) {
  const active = download.state === 'pending' || download.state === 'downloading';
  const hasTotal = download.total !== null && download.total !== undefined;
  const percent = hasTotal && download.total > 0
    ? Math.min(100, Math.round((download.received / download.total) * 100))
    : download.state === 'completed' ? 100 : 0;

  let message = 'Preparing download…';
  if (download.state === 'downloading') {
    message = hasTotal
      ? `${percent}% · ${formatSize(download.received)} of ${formatSize(download.total)}`
      : `${formatSize(download.received)} downloaded`;
  } else if (download.state === 'completed' || download.state === 'handed-off') {
    message = 'Download started — check your browser’s downloads';
  } else if (download.state === 'cancelled') {
    message = 'Download cancelled';
  } else if (download.state === 'failed') {
    message = `Download failed: ${download.error}`;
  }

  return (
    <div className="border-b border-gray-100 px-4 py-3 last:border-b-0" role="status" aria-live="polite">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 break-all text-sm font-medium text-gray-800">{download.filename}</div>
        {active ? (
          <button type="button" onClick={() => cancelDownload(download.id)} className="shrink-0 text-xs font-medium text-gray-500 hover:text-gray-800">
            Cancel
          </button>
        ) : (
          <button type="button" onClick={() => onDismiss(download.id)} className="shrink-0 text-xs font-medium text-gray-500 hover:text-gray-800" aria-label={`Dismiss ${download.filename}`}>
            Dismiss
          </button>
        )}
      </div>
      {(active || download.state === 'completed') && (
        <div
          className="mt-2 h-2 overflow-hidden rounded-full bg-gray-200"
          role="progressbar"
          aria-label={`Download ${download.filename}`}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={hasTotal ? percent : undefined}
          aria-valuetext={hasTotal ? `${percent}%` : `${formatSize(download.received)} downloaded`}
        >
          {hasTotal ? (
            <div className="h-full rounded-full bg-blue-600 transition-[width] duration-200" style={{ width: `${percent}%` }} />
          ) : (
            <div className="download-progress-indeterminate h-full w-1/3 rounded-full bg-blue-600" />
          )}
        </div>
      )}
      <div className={`mt-1.5 text-xs ${download.state === 'failed' ? 'text-red-700' : 'text-gray-500'}`}>{message}</div>
    </div>
  );
}

export function DownloadStatus() {
  const [downloads, setDownloads] = useState([]);
  const dismissTimers = useRef(new Map());

  useEffect(() => {
    const timers = dismissTimers.current;
    const dismiss = (id) => setDownloads((current) => current.filter((item) => item.id !== id));
    const onUpdate = (event) => {
      const next = event.detail;
      const oldTimer = timers.get(next.id);
      if (oldTimer) clearTimeout(oldTimer);
      timers.delete(next.id);
      setDownloads((current) => {
        const exists = current.some((item) => item.id === next.id);
        return exists
          ? current.map((item) => item.id === next.id ? next : item)
          : [...current, next];
      });
      if (next.state === 'completed' || next.state === 'cancelled' || next.state === 'handed-off') {
        timers.set(next.id, setTimeout(() => {
          dismiss(next.id);
          timers.delete(next.id);
        }, next.state === 'cancelled' ? 2000 : 6000));
      }
    };
    const onReset = () => {
      for (const timer of timers.values()) clearTimeout(timer);
      timers.clear();
      setDownloads([]);
    };
    window.addEventListener(DOWNLOAD_EVENT, onUpdate);
    window.addEventListener(DOWNLOAD_RESET_EVENT, onReset);
    return () => {
      window.removeEventListener(DOWNLOAD_EVENT, onUpdate);
      window.removeEventListener(DOWNLOAD_RESET_EVENT, onReset);
      for (const timer of timers.values()) clearTimeout(timer);
      timers.clear();
    };
  }, []);

  const dismiss = (id) => {
    const timer = dismissTimers.current.get(id);
    if (timer) clearTimeout(timer);
    dismissTimers.current.delete(id);
    setDownloads((current) => current.filter((item) => item.id !== id));
  };

  if (downloads.length === 0) return null;
  return (
    <aside className="fixed inset-x-3 bottom-3 z-50 mx-auto max-h-[calc(100dvh-1.5rem)] max-w-md overflow-y-auto rounded-lg border border-gray-200 bg-white shadow-lg sm:left-auto sm:right-5 sm:bottom-5 sm:mx-0 sm:max-h-[calc(100dvh-2.5rem)] sm:w-96" aria-label="Downloads">
      {downloads.map((download) => <DownloadItem key={download.id} download={download} onDismiss={dismiss} />)}
    </aside>
  );
}
