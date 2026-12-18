import { buildApiUrl, getAuthToken } from './api';

/**
 * Connects to the Go SSE endpoint using fetch() so Authorization headers
 * work seamlessly even across cross-origin deployments, with automatic backoff reconnect.
 */
export function subscribeToPollStream(code, { onEvent, onStatus }) {
  let cancelled = false;
  let controller = null;
  let retryDelay = 800;

  async function connect() {
    if (cancelled) return;
    onStatus?.('connecting');
    controller = new AbortController();

    const headers = { Accept: 'text/event-stream' };
    const token = getAuthToken();
    if (token) {
      headers.Authorization = `Bearer ${token}`;
    }

    try {
      const response = await fetch(buildApiUrl(`/api/polls/${encodeURIComponent(code)}/events`), {
        method: 'GET',
        headers,
        credentials: 'include',
        signal: controller.signal,
      });

      if (!response.ok || !response.body) {
        throw new Error(`Stream unavailable (${response.status})`);
      }

      onStatus?.('live');
      retryDelay = 800;

      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let buffer = '';

      while (!cancelled) {
        const { done, value } = await reader.read();
        if (done) break;

        buffer += decoder.decode(value, { stream: true });
        // Normalize CRLF to LF if any proxy introduces it.
        buffer = buffer.replace(/\r\n/g, '\n');

        let boundary = buffer.indexOf('\n\n');
        while (boundary !== -1) {
          const frame = buffer.slice(0, boundary);
          buffer = buffer.slice(boundary + 2);
          parseSseFrame(frame, onEvent);
          boundary = buffer.indexOf('\n\n');
        }
      }
    } catch (err) {
      if (cancelled || err?.name === 'AbortError') return;
    }

    if (!cancelled) {
      onStatus?.('reconnecting');
      const wait = retryDelay;
      retryDelay = Math.min(retryDelay * 1.8, 5000);
      setTimeout(connect, wait);
    }
  }

  connect();

  return () => {
    cancelled = true;
    controller?.abort();
  };
}

function parseSseFrame(frame, onEvent) {
  if (!frame || frame.startsWith(':')) return;

  let eventName = 'message';
  const dataLines = [];
  for (const line of frame.split('\n')) {
    if (line.startsWith(':')) continue;
    if (line.startsWith('event:')) {
      eventName = line.slice(6).trim();
    } else if (line.startsWith('data:')) {
      dataLines.push(line.slice(5).trim());
    }
  }

  if (dataLines.length === 0) return;
  try {
    const parsed = JSON.parse(dataLines.join('\n'));
    onEvent?.({ eventName, data: parsed });
  } catch {
    // Ignore malformed partial frames.
  }
}
