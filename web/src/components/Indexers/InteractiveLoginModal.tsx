// Human-solved CAPTCHA login (#481/#439): a remote-controlled browser
// session the Edit/Add Indexer modal opens instead of the user pasting a
// cookie copied out of their own browser's DevTools. The server streams
// JPEG screenshots of a headless Firefox session over a WebSocket and
// replays mouse/keyboard events sent back the same way (see
// internal/httpapi/interactive_login_handlers.go and cfsolver-py/app/
// interactive.py) -- no video codec or VNC/CDP needed, since Playwright's
// own screenshot/mouse/keyboard APIs work the same whether the browser is
// headless or not.
import Button from '@app/components/Common/Button';
import { PModal } from '@app/components/Indexers/ui';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import type { MouseEvent as ReactMouseEvent } from 'react';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Indexers.InteractiveLoginModal', {
  title: 'Solve Login',
  help: 'Sign in and solve any CAPTCHA on this site below, then click Capture Session.',
  connecting: 'Connecting...',
  capture: 'Capture Session',
  cancel: 'Cancel',
  startFailure: 'Unable to start an interactive session: {error}',
  finishFailure: 'Unable to capture the session: {error}',
});

// Must match cfsolver-py's app/interactive.py VIEWPORT -- the canvas draws
// at this size and is scaled down (preserving aspect ratio) to fit the
// modal; sendEvent() below maps the canvas's own rendered size back to
// these session coordinates.
const SESSION_WIDTH = 1280;
const SESSION_HEIGHT = 800;

const mouseButtonName = (button: number) =>
  button === 2 ? 'right' : button === 1 ? 'middle' : 'left';

const errorText = (e: unknown) =>
  axios.isAxiosError(e)
    ? ((e.response?.data as { error?: string } | undefined)?.error ?? e.message)
    : String(e);

export const InteractiveLoginModal = ({
  catalogId,
  onCaptured,
  onClose,
}: {
  catalogId: string;
  onCaptured: (cookie: string) => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const sessionIdRef = useRef<string | null>(null);
  const [status, setStatus] = useState<'connecting' | 'ready' | 'busy'>(
    'connecting'
  );
  const [error, setError] = useState('');

  useEffect(() => {
    let cancelled = false;
    let ws: WebSocket | null = null;

    (async () => {
      try {
        const { data } = await axios.post<{ sessionId: string }>(
          '/api/v1/indexer/interactive-login/start',
          { catalogId }
        );
        if (cancelled) return;
        sessionIdRef.current = data.sessionId;
        const protocol = window.location.protocol === 'https:' ? 'wss' : 'ws';
        ws = new WebSocket(
          `${protocol}://${window.location.host}/api/v1/indexer/interactive-login/${data.sessionId}/ws`
        );
        ws.binaryType = 'arraybuffer';
        wsRef.current = ws;
        ws.onopen = () => {
          if (!cancelled) setStatus('ready');
        };
        ws.onmessage = (event) => {
          if (!(event.data instanceof ArrayBuffer)) return;
          const canvas = canvasRef.current;
          if (!canvas) return;
          const ctx = canvas.getContext('2d');
          if (!ctx) return;
          createImageBitmap(new Blob([event.data], { type: 'image/jpeg' }))
            .then((bitmap) => {
              ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
              bitmap.close();
            })
            .catch(() => {
              // A partial/corrupt JPEG from a frame caught mid-navigation;
              // just wait for the next one.
            });
        };
        ws.onerror = () => {
          if (!cancelled) {
            setError(
              intl.formatMessage(messages.startFailure, {
                error: 'connection lost',
              })
            );
          }
        };
      } catch (e) {
        if (!cancelled) {
          setError(
            intl.formatMessage(messages.startFailure, { error: errorText(e) })
          );
        }
      }
    })();

    return () => {
      cancelled = true;
      ws?.close();
      const sessionId = sessionIdRef.current;
      if (sessionId) {
        axios
          .delete(`/api/v1/indexer/interactive-login/${sessionId}`)
          .catch(() => {});
      }
    };
    // catalogId is fixed for the lifetime of this modal; intl is stable.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [catalogId]);

  const sendEvent = (event: Record<string, unknown>) => {
    if (wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify(event));
    }
  };

  const canvasPoint = (e: ReactMouseEvent<HTMLCanvasElement>) => {
    const canvas = canvasRef.current;
    const rect = canvas?.getBoundingClientRect();
    if (!rect || rect.width === 0 || rect.height === 0) {
      return { x: 0, y: 0 };
    }
    return {
      x: ((e.clientX - rect.left) / rect.width) * SESSION_WIDTH,
      y: ((e.clientY - rect.top) / rect.height) * SESSION_HEIGHT,
    };
  };

  const capture = async () => {
    const sessionId = sessionIdRef.current;
    if (!sessionId) return;
    setStatus('busy');
    try {
      const { data } = await axios.post<{ cookie: string }>(
        `/api/v1/indexer/interactive-login/${sessionId}/finish`
      );
      sessionIdRef.current = null; // the sidecar already tore the session down.
      onCaptured(data.cookie);
    } catch (e) {
      setError(
        intl.formatMessage(messages.finishFailure, { error: errorText(e) })
      );
      setStatus('ready');
    }
  };

  return (
    <PModal
      title={intl.formatMessage(messages.title)}
      onClose={onClose}
      wide
      footer={
        <>
          <Button onClick={onClose}>
            {intl.formatMessage(messages.cancel)}
          </Button>
          <Button
            buttonType="primary"
            disabled={status !== 'ready'}
            onClick={capture}
          >
            {status === 'busy' ? (
              <span className="mr-1 h-4 w-4 animate-spin rounded-full border-2 border-current border-t-transparent" />
            ) : null}
            <span>{intl.formatMessage(messages.capture)}</span>
          </Button>
        </>
      }
    >
      <p className="mb-2 text-xs text-gray-500 dark:text-gray-400">
        {intl.formatMessage(messages.help)}
      </p>
      {error && (
        <p role="alert" className="mb-2 break-words text-red-500">
          {error}
        </p>
      )}
      <div className="mx-auto aspect-[8/5] max-h-[70vh] w-full">
        <canvas
          ref={canvasRef}
          width={SESSION_WIDTH}
          height={SESSION_HEIGHT}
          tabIndex={0}
          className="h-full w-full cursor-default border border-gray-300 dark:border-gray-700"
          onMouseMove={(e) => sendEvent({ type: 'mouse_move', ...canvasPoint(e) })}
          onMouseDown={(e) =>
            sendEvent({
              type: 'mouse_down',
              ...canvasPoint(e),
              button: mouseButtonName(e.button),
            })
          }
          onMouseUp={(e) =>
            sendEvent({
              type: 'mouse_up',
              ...canvasPoint(e),
              button: mouseButtonName(e.button),
            })
          }
          onWheel={(e) =>
            sendEvent({ type: 'wheel', deltaX: e.deltaX, deltaY: e.deltaY })
          }
          onKeyDown={(e) => {
            e.preventDefault();
            sendEvent({ type: 'key_down', key: e.key });
          }}
          onKeyUp={(e) => {
            e.preventDefault();
            sendEvent({ type: 'key_up', key: e.key });
          }}
          onContextMenu={(e) => e.preventDefault()}
        />
      </div>
      {status === 'connecting' && (
        <p className="mt-2 text-center text-xs text-gray-500 dark:text-gray-400">
          {intl.formatMessage(messages.connecting)}
        </p>
      )}
    </PModal>
  );
};

export default InteractiveLoginModal;
