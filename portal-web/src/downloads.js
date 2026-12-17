export const DOWNLOAD_EVENT = 'portal:download';
export const DOWNLOAD_RESET_EVENT = 'portal:download-reset';

const controllers = new Map();
const MAX_BUFFERED_DOWNLOADS_PER_GROUP = 4;
let nextId = 0;
let session = 0;

function update(detail) {
  window.dispatchEvent(new CustomEvent(DOWNLOAD_EVENT, { detail }));
}

function responseFilename(disposition) {
  const encoded = disposition.match(/filename\*=UTF-8''([^;]+)/i);
  if (encoded) {
    try {
      return decodeURIComponent(encoded[1]);
    } catch {
      // Fall through to the regular filename parameter.
    }
  }
  const quoted = disposition.match(/(?:^|;)\s*filename\s*=\s*"((?:\\.|[^"\\])*)"/i);
  if (quoted) return quoted[1].replace(/\\(.)/g, '$1');
  return disposition.match(/(?:^|;)\s*filename\s*=\s*([^;]+)/i)?.[1].trim() || null;
}

function contentLength(response) {
  const value = response.headers.get('Content-Length');
  if (value === null) return null;
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : null;
}

async function readResponse(response, onProgress) {
  const total = contentLength(response);
  if (!response.body) {
    const blob = await response.blob();
    onProgress(blob.size, total ?? blob.size);
    return blob;
  }

  const reader = response.body.getReader();
  const chunks = [];
  let received = 0;
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
    received += value.byteLength;
    onProgress(received, total);
  }
  return new Blob(chunks, { type: response.headers.get('Content-Type') || '' });
}

export function cancelDownload(id) {
  controllers.get(id)?.controller.abort();
}

export function resetDownloads() {
  session += 1;
  for (const { controller } of controllers.values()) controller.abort();
  controllers.clear();
  window.dispatchEvent(new CustomEvent(DOWNLOAD_RESET_EVENT));
}

function downloadNative(url, filename) {
  const id = ++nextId;
  update({ id, filename, state: 'handed-off', received: 0, total: null });
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  return { id, cancelled: false };
}

export async function downloadFile(url, { filename = 'download', headers = {}, admin = false, native = false } = {}) {
  if (native) return downloadNative(url, filename);

  const id = ++nextId;
  let current = { id, filename, state: 'pending', received: 0, total: null };
  const activeInGroup = [...controllers.values()].filter((download) => download.admin === admin).length;
  if (activeInGroup >= MAX_BUFFERED_DOWNLOADS_PER_GROUP) {
    const error = new Error('Too many active downloads. Wait for one to finish and try again.');
    update({ ...current, state: 'failed', error: error.message });
    throw error;
  }

  const downloadSession = session;
  const controller = new AbortController();
  let authenticationFailed = false;
  controllers.set(id, { controller, admin });
  const publish = () => {
    if (downloadSession === session) update(current);
  };
  publish();

  try {
    const response = await fetch(url, {
      credentials: 'same-origin',
      headers,
      signal: controller.signal,
    });
    if (response.status === 401 && downloadSession === session) {
      authenticationFailed = true;
      if (admin) {
        const requestToken = headers.Authorization || '';
        const currentToken = `Bearer ${sessionStorage.getItem('adminToken') || ''}`;
        if (requestToken === currentToken) resetDownloads();
      } else {
        window.dispatchEvent(new CustomEvent('auth:unauthorized'));
      }
    }
    if (!response.ok) {
      const data = await response.json().catch(() => null);
      const error = new Error(data?.error || `HTTP ${response.status}`);
      error.status = response.status;
      error.data = data;
      throw error;
    }

    current = {
      ...current,
      filename: responseFilename(response.headers.get('Content-Disposition') || '') || filename,
      state: 'downloading',
      total: contentLength(response),
    };
    publish();
    const blob = await readResponse(response, (received, total) => {
      current = { ...current, received, total };
      publish();
    });
    if (downloadSession !== session || controller.signal.aborted) {
      return { id, cancelled: true };
    }

    const objectURL = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = objectURL;
    anchor.download = current.filename;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
    setTimeout(() => URL.revokeObjectURL(objectURL), 1000);

    current = { ...current, state: 'completed', received: blob.size, total: blob.size };
    publish();
    return { id, cancelled: false };
  } catch (error) {
    current = controller.signal.aborted && !authenticationFailed
      ? { ...current, state: 'cancelled' }
      : { ...current, state: 'failed', error: error.message };
    publish();
    if (controller.signal.aborted && !authenticationFailed) return { id, cancelled: true };
    throw error;
  } finally {
    controllers.delete(id);
  }
}
