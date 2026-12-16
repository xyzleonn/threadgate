// Shared state of the panel: session, live snapshot, toasts, theme.
import { api, ApiError, messageOf, onSessionExpired, setCsrf } from './api';
import { pushSample } from './geometry';
import type { Device, Status, Theme } from './types';

export type Auth = 'checking' | 'login' | 'noAdmin' | 'offline' | 'ready';

// The server sends a snapshot every 2 seconds.
const STALE_AFTER_MS = 7000;

class App {
  auth = $state<Auth>('checking');
  status = $state<Status | null>(null);
  devices = $state<Device[]>([]);
  /** false while the live stream is interrupted. */
  live = $state(true);
  samples = $state<number[]>([]);
  toast = $state('');
  theme = $state<Theme>((localStorage.getItem('theme') as Theme | null) ?? 'system');
  /** Dialogs that any view can open. */
  adding = $state(false);
  selected = $state<Device | null>(null);
  palette = $state(false);

  #stream: EventSource | null = null;
  #toastTimer: ReturnType<typeof setTimeout> | undefined;
  #watchdog: ReturnType<typeof setInterval> | undefined;
  #lastSnapshot = 0;

  constructor() {
    onSessionExpired(() => this.signedOut());
    this.applyTheme(this.theme);
  }

  async check() {
    try {
      const s = await api<{ csrfToken: string }>('GET', '/auth/session');
      this.signedIn(s.csrfToken);
    } catch (e) {
      if (e instanceof ApiError && e.code === 'no_admin') this.auth = 'noAdmin';
      else if (e instanceof ApiError && e.status === 401) this.auth = 'login';
      else this.auth = 'offline';
    }
  }

  async login(password: string) {
    const s = await api<{ csrfToken: string }>('POST', '/auth/login', { password });
    this.signedIn(s.csrfToken);
  }

  signedIn(token: string) {
    setCsrf(token);
    this.auth = 'ready';
    this.connect();
    api<{ theme: Theme }>('GET', '/settings')
      .then((s) => this.applyTheme(s.theme))
      .catch((e: unknown) => this.notify(messageOf(e)));
  }

  signedOut() {
    clearInterval(this.#watchdog);
    this.#stream?.close();
    this.#stream = null;
    setCsrf('');
    this.status = null;
    this.devices = [];
    this.samples = [];
    this.adding = false;
    this.selected = null;
    this.palette = false;
    this.auth = 'login';
  }

  connect() {
    this.#stream?.close();
    clearInterval(this.#watchdog);
    this.#lastSnapshot = Date.now();
    // A dropped tunnel often raises no error at all: silence means stale.
    this.#watchdog = setInterval(() => {
      if (Date.now() - this.#lastSnapshot < STALE_AFTER_MS) return;
      this.live = false;
      this.connect();
    }, 2000);
    const stream = new EventSource('/api/events');
    this.#stream = stream;
    stream.addEventListener('snapshot', (e) => {
      const snap = JSON.parse((e as MessageEvent<string>).data) as {
        status: Status;
        devices: Device[];
      };
      this.#lastSnapshot = Date.now();
      this.live = true;
      this.status = snap.status;
      this.devices = snap.devices;
      this.samples = pushSample(this.samples, snap.status.rxRate + snap.status.txRate);
    });
    stream.addEventListener('logout', () => this.signedOut());
    stream.onerror = () => {
      this.live = false;
      // The browser retries by itself, unless the server refused the stream.
      api('GET', '/auth/session').then(
        () => stream.readyState === EventSource.CLOSED && setTimeout(() => this.connect(), 3000),
        (e: unknown) => e instanceof ApiError && e.status === 401 && this.signedOut(),
      );
    };
  }

  /** Re-reads the list right after a change, without waiting for the stream. */
  async refresh() {
    this.devices = await api<Device[]>('GET', '/devices');
  }

  applyTheme(theme: Theme) {
    this.theme = theme;
    localStorage.setItem('theme', theme);
    if (theme === 'system') delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = theme;
  }

  notify(message: string) {
    this.toast = message;
    clearTimeout(this.#toastTimer);
    this.#toastTimer = setTimeout(() => (this.toast = ''), 3500);
  }
}

export const app = new App();
