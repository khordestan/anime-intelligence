export type User = {
  id: string;
  email: string;
  displayName: string;
  emailVerified: boolean;
};
export type Session = { token: string; expiresAt: string; user: User };
export class StaleSessionError extends Error {}
export class ApiError extends Error {
  readonly status: number;
  readonly code?: string;
  constructor(status: number, message: string, code?: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

function watchListIssueMessage(entry: unknown, reason: unknown): string | undefined {
  if (typeof entry !== "number" || !Number.isInteger(entry) || entry < 1 || entry > 10000) return;
  let problem: string;
  switch (reason) {
    case "missing_catalog_title": problem = "references a title missing from this catalog"; break;
    case "duplicate_destination": problem = "resolves to the same title as an earlier entry"; break;
    case "invalid_episode_selection": problem = "contains an exact episode selection that does not fit this catalog"; break;
    case "invalid_season_rating_scope": problem = "contains a season rating whose season, part, or format does not match this catalog"; break;
    default: return;
  }
  return `Entry ${entry} in your watch-list file ${problem}. No titles were added.`;
}

// One client per mounted dashboard. Credentials live only in memory. Switching
// accounts aborts in-flight work and rejects late results, even if a transport
// ignores AbortSignal. Private responses must never cross an account boundary.
export class ApiClient {
  private session: Session | null = null;
  private revision = 0;
  private controller = new AbortController();
  private readonly base: string;
  private readonly transport: typeof fetch;
  constructor(base: string, transport: typeof fetch = fetch) {
    this.base = base;
    this.transport = transport;
  }
  setSession(session: Session | null) {
    this.controller.abort();
    this.controller = new AbortController();
    this.revision++;
    this.session = session;
  }
  sessionGuard() {
    const revision = this.revision;
    return () => revision === this.revision;
  }
  async request<T>(path: string, init: RequestInit = {}): Promise<T> {
    const sessionSignal = this.controller.signal;
    if (!init.signal || init.signal === sessionSignal)
      return this.requestWithSignal<T>(path, init, sessionSignal);

    // Keep the account and operation lifetimes independent. Forward both
    // signals without depending on AbortSignal.any on older browsers.
    const controller = new AbortController();
    const sources = [sessionSignal, init.signal].map(signal => ({
      signal, forward: () => controller.abort(signal.reason),
    }));
    for (const { signal, forward } of sources) {
      if (signal.aborted) forward();
      else signal.addEventListener("abort", forward, { once: true });
    }
    try {
      return await this.requestWithSignal<T>(path, init, controller.signal);
    } finally {
      for (const { signal, forward } of sources) signal.removeEventListener("abort", forward);
    }
  }

  private async requestWithSignal<T>(path: string, init: RequestInit, signal: AbortSignal): Promise<T> {
    const revision = this.revision;
    const assertCurrent = () => {
      if (revision !== this.revision) throw new StaleSessionError();
      if (signal.aborted) throw signal.reason ?? new DOMException("Request cancelled", "AbortError");
    };
    assertCurrent();
    const headers = new Headers(init.headers);
    headers.delete("Authorization");
    if (this.session)
      headers.set("Authorization", "Bearer " + this.session.token);
    const response = await this.transport.call(globalThis, this.base + path, {
      ...init,
      headers,
      cache: "no-store",
      credentials: "omit",
      signal,
    });
    assertCurrent();
    if (!response.ok) {
      let code: string | undefined;
      let watchListMessage: string | undefined;
      try {
        const body = await response.json();
        if (response.status === 422 && body?.error === "watch_list_catalog_mismatch" &&
          (path === "/tracker/import" || path === "/tracker/import/preview")) {
          watchListMessage = watchListIssueMessage(body.entryNumber, body.reason);
          if (watchListMessage) code = "watch_list_catalog_mismatch";
        }
        if (
          (response.status === 409 &&
            ((body?.error === "rewatch_state_changed" && init.method === "PUT" &&
                /^\/tracker\/[^/]+\/episodes$/.test(path)) ||
              body?.error === "follow_limit_reached" ||
              body?.error === "planning_destination_progress_incompatible" ||
              body?.error === "watching_destination_progress_incompatible" ||
              body?.error === "rewatch_destination_progress_incompatible" ||
              body?.error === "completed_destination_progress_incompatible" ||
              body?.error === "on_hold_destination_progress_incompatible" ||
              body?.error === "dropped_destination_progress_incompatible" ||
              body?.error === "relink_season_rating_incompatible")) ||
          (response.status === 403 &&
            body?.error === "email_verification_required") ||
          (response.status === 401 &&
            body?.error === "invalid_current_password") ||
          (response.status === 400 &&
            (body?.error === "invalid_catalog_filter" ||
              body?.error === "invalid_password" ||
              body?.error === "invalid_or_expired_token"))
        )
          code = body.error;
      } catch {
        /* Non-JSON errors must not expose response internals. */
      }
      assertCurrent();
      let message = "Request failed. Please try again.";
      if (response.status === 401)
        message = "Your session ended. Sign in again.";
      if (response.status === 409)
        message = "This account is unavailable. Try signing in.";
      if (response.status === 429)
        message = "Too many attempts. Please wait before trying again.";
      if (response.status === 400)
        message =
          "Check your input. Passwords must contain 12–1024 bytes when registering.";
      if (code === "follow_limit_reached")
        message = "You can follow up to 1,000 titles. Stop alerts for a title first.";
      if (code === "email_verification_required")
        message = "Verify your email before using your library.";
      if (code === "invalid_current_password")
        message = "The current password is incorrect.";
      if (code === "invalid_catalog_filter")
        message = "Check the catalog filters and try again.";
      if (code === "invalid_password")
        message = "The new password must contain 12–1024 UTF-8 bytes.";
      if (code === "invalid_or_expired_token")
        message = "This link is invalid or expired. Request a new email.";
      throw new ApiError(response.status, watchListMessage ?? message, code);
    }
    const body = response.status === 204 ? undefined : await response.json();
    assertCurrent();
    return body as T;
  }
}
