export const DOWNLOAD_EVENT = 'portal:download';

const controllers = new Map();
let nextId = 0;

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
  return disposition.match(/filename="?([^";]+)"?/i)?.[1] || null;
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
  controllers.get(id)?.abort();
}

export async function downloadFile(url, { filename = 'download', headers = {}, admin = false } = {}) {
  const id = ++nextId;
  const controller = new AbortController();
  controllers.set(id, controller);
  let current = { id, filename, state: 'pending', received: 0, total: null };
  update(current);

  try {
    const response = await fetch(url, {
      credentials: 'same-origin',
      headers,
      signal: controller.signal,
    });
    if (response.status === 401 && !admin) {
      window.dispatchEvent(new CustomEvent('auth:unauthorized'));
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
    update(current);
    const blob = await readResponse(response, (received, total) => {
      current = { ...current, received, total };
      update(current);
    });

    const objectURL = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = objectURL;
    anchor.download = current.filename;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
    setTimeout(() => URL.revokeObjectURL(objectURL), 1000);

    current = { ...current, state: 'completed', received: blob.size, total: blob.size };
    update(current);
    return { id, cancelled: false };
  } catch (error) {
    if (controller.signal.aborted) {
      update({ ...current, state: 'cancelled' });
      return { id, cancelled: true };
    }
    update({ ...current, state: 'failed', error: error.message });
    throw error;
  } finally {
    controllers.delete(id);
  }
}
