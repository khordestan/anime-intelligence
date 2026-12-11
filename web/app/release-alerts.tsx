"use client";

import { useCallback, useEffect, useImperativeHandle, useRef, useState, type Ref } from "react";
import { ApiClient, ApiError } from "../lib/api";
import FollowRelink from "./follow-relink";
import CatalogDetails from "./catalog-details";
import ProviderCredit from "./provider-credit";
import ReleaseEmailSettings from "./release-email-settings";
import ReleasePushSettings from "./release-push-settings";

type Follow = { animeId: string; title: string; track: string; scope?: "ANIME" | "FRANCHISE"; scheduleNotices?: boolean; createdAt: string };
type FollowPage = { items: Follow[]; nextCursor?: string };
type Notice = { id: string; title: string; body: string; createdAt: string; readAt?: string; retracted?: boolean; revisedReleaseAt?: string; provider?: string; animeId?: string; animeTitle?: string };
type NoticeKind = "" | "release" | "announcement" | "schedule";
const tracks = ["SUB", "DUB", "RAW", "UNKNOWN", "ALL"];

function followPath(cursor: string) {
  return "/follows?limit=50" + (cursor ? "&cursor=" + encodeURIComponent(cursor) : "");
}

async function followForTitle(client: ApiClient, id: string, signal?: AbortSignal) {
  if (!id) return null;
  try {
    return await client.request<Follow>("/follows/" + encodeURIComponent(id), { signal });
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
}

const alertRefreshInterval = 60_000;

type ReleaseSettingsTitle = { animeId: string; title: string };

export type ReleaseAlertsHandle = { openSettings: (title?: ReleaseSettingsTitle) => void };

export default function ReleaseAlerts({ client, library, onError, ref }: {
  client: ApiClient;
  library: ReleaseSettingsTitle[];
  onError: (error: unknown) => void;
  ref?: Ref<ReleaseAlertsHandle>;
}) {
  const [open, setOpen] = useState(false);
  const wasOpen = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const selectedRow = useRef<HTMLLIElement>(null);
  const visit = useRef(0);
  const pendingTitle = useRef<{ target: ReleaseSettingsTitle; visit: number } | null>(null);
  const pendingFocus = useRef<number | null>(null);
  const [settingsVisit, setSettingsVisit] = useState(0);
  useImperativeHandle(ref, () => ({
    openSettings(target) {
      const currentVisit = ++visit.current;
      pendingTitle.current = target ? { target, visit: currentVisit } : null;
      pendingFocus.current = null;
      setOpen(true);
      setSettingsVisit(currentVisit);
    },
  }), []);
  useEffect(() => {
    if (settingsVisit > 0) heading.current?.focus();
  }, [settingsVisit]);
  const [follows, setFollows] = useState<Follow[]>([]);
  const [followRead, setFollowRead] = useState<"pending" | "ready" | "failed">("pending");
  const [followCursor, setFollowCursor] = useState("");
  const followPageCursor = useRef("");
  const [nextFollowCursor, setNextFollowCursor] = useState("");
  const [selectedTitle, setSelectedTitle] = useState<ReleaseSettingsTitle | null>(null);
  const selectedID = selectedTitle?.animeId ?? "";
  const selectedTitleID = useRef("");
  const [selectedFollow, setSelectedFollow] = useState<Follow | null>(null);
  const [unreadOnly, setUnreadOnly] = useState(false);
  const unreadFilter = useRef(false);
  const [noticeKind, setNoticeKind] = useState<NoticeKind>("");
  const kindFilter = useRef<NoticeKind>("");
  const [unreadCount, setUnreadCount] = useState<number | null>(null);
  const [notices, setNotices] = useState<Notice[]>([]);
  const [noticeRead, setNoticeRead] = useState<"pending" | "ready" | "failed">("pending");
  const [cursor, setCursor] = useState("");
  const noticePageCursor = useRef("");
  const [nextCursor, setNextCursor] = useState("");
  const [catchingUp, setCatchingUp] = useState(false);
  const [oldestPendingAt, setOldestPendingAt] = useState<string | undefined>();
  const [followDrafts, setFollowDrafts] = useState<Record<string, { track?: string; scope?: string; scheduleNotices?: boolean }>>({});
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const alive = useRef(true);
  const revision = useRef(0);
  const inFlight = useRef(false);
  const summaryInFlight = useRef(false);
  const lastSummaryRequest = useRef<number | null>(null);
  const lastLatestRequest = useRef<number | null>(null);
  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; revision.current++; };
  }, []);
  const readFollows = useCallback(async (current: number) => {
    try {
      const [page, selected] = await Promise.all([
        client.request<FollowPage>(followPath(followPageCursor.current)),
        followForTitle(client, selectedTitleID.current),
      ]);
      if (!alive.current || current !== revision.current) return;
      setFollows(page.items);
      setNextFollowCursor(page.nextCursor ?? "");
      setSelectedFollow(selected);
      setFollowRead("ready");
    } catch (error) {
      if (alive.current && current === revision.current) setFollowRead("failed");
      throw error;
    }
  }, [client]);
  const readNotices = useCallback(async (current: number, pageCursor: string, onlyUnread: boolean, kind: NoticeKind) => {
    const params = new URLSearchParams();
    if (pageCursor) params.set("cursor", pageCursor);
    if (onlyUnread) params.set("unreadOnly", "true");
    if (kind) params.set("kind", kind);
    const query = params.toString();
    if (!pageCursor) lastLatestRequest.current = Date.now();
    try {
      const page = await client.request<{ items: Notice[]; unreadCount?: number; nextCursor?: string; materialization?: { created: number; hasMore: boolean; oldestPendingAt?: string } }>("/notifications" + (query ? "?" + query : ""));
      if (!alive.current || current !== revision.current) return;
      unreadFilter.current = onlyUnread;
      kindFilter.current = kind;
      setNoticeKind(kind);
      setUnreadOnly(onlyUnread);
      setNotices(page.items);
      setUnreadCount(page.unreadCount ?? null);
      noticePageCursor.current = pageCursor;
      setCursor(pageCursor);
      setNextCursor(page.nextCursor ?? "");
      setCatchingUp(!pageCursor && page.materialization?.hasMore === true);
      setOldestPendingAt(page.materialization?.oldestPendingAt);
      setNoticeRead("ready");
    } catch (error) {
      if (alive.current && current === revision.current) setNoticeRead("failed");
      throw error;
    }
  }, [client]);
  const refresh = useCallback(async (pageCursor = "", onlyUnread = unreadFilter.current, kind = kindFilter.current) => {
    if (inFlight.current) return;
    inFlight.current = true;
    const current = ++revision.current;
    setBusy(true);
    setMessage("");
    try {
      const results = await Promise.allSettled([
        readFollows(current),
        readNotices(current, pageCursor, onlyUnread, kind),
      ]);
      if (alive.current && current === revision.current) {
        const failures = results.flatMap(result => result.status === "rejected" ? [result.reason] : []);
        // A successful half still renders. If both fail, handle account
        // invalidation before a generic transport failure from the other half.
        const accountFailure = failures.find(error => error instanceof ApiError &&
          (error.status === 401 || error.code === "email_verification_required"));
        if (failures.length) onError(accountFailure ?? failures[0]);
      }
    } finally {
      if (alive.current && current === revision.current) {
        inFlight.current = false;
        setBusy(false);
      }
    }
  }, [readFollows, readNotices, onError]);
  useEffect(() => {
    const opening = open && !wasOpen.current;
    wasOpen.current = open;
    if (!open || cursor) return;
    // Returning from history already checked the latest page. Install only
    // automatic checks so the same click cannot materialize another batch.
    if (opening && document.visibilityState === "visible") void refresh();
    const checkLatestIfDue = () => {
      if (document.visibilityState !== "visible" || noticePageCursor.current || inFlight.current) return;
      const last = lastLatestRequest.current;
      const now = Date.now();
      // A visibility change and the regular timer can arrive together.
      // A recent manual refresh also counts toward the automatic cadence.
      if (last !== null && now >= last && now - last < alertRefreshInterval) return;
      void refresh();
    };
    const timer = setInterval(checkLatestIfDue, alertRefreshInterval);
    document.addEventListener("visibilitychange", checkLatestIfDue);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", checkLatestIfDue);
    };
  }, [open, refresh, cursor]);
  useEffect(() => {
    if (open) return;
    let active = true;
    const fetchSummary = async () => {
      const now = Date.now();
      if (!active || document.visibilityState !== "visible" || summaryInFlight.current || inFlight.current ||
          (lastSummaryRequest.current !== null && now - lastSummaryRequest.current < alertRefreshInterval)) return;
      lastSummaryRequest.current = now;
      summaryInFlight.current = true;
      const current = revision.current;
      try {
        const summary = await client.request<{ unreadCount?: number }>("/notifications/summary");
        if (active && alive.current && current === revision.current) setUnreadCount(summary.unreadCount ?? null);
      } catch {
        // A background badge check must not interrupt a newer account or dismiss the panel.
      } finally {
        summaryInFlight.current = false;
      }
    };
    // Defer the initial check so a setup/cleanup cycle cannot consume it.
    queueMicrotask(() => { void fetchSummary(); });
    const timer = setInterval(fetchSummary, alertRefreshInterval);
    document.addEventListener("visibilitychange", fetchSummary);
    return () => {
      active = false;
      clearInterval(timer);
      document.removeEventListener("visibilitychange", fetchSummary);
    };
  }, [client, open]);
  const changeFollowView = useCallback(async (next: { cursor: string } | { title: ReleaseSettingsTitle | null } | { retry: true }, focusVisit?: number) => {
    if (inFlight.current) return;
    inFlight.current = true;
    const current = ++revision.current;
    setBusy(true);
    setMessage("");
    try {
      if ("retry" in next) {
        await readFollows(current);
      } else if ("cursor" in next) {
        const page = await client.request<FollowPage>(followPath(next.cursor));
        if (!alive.current || current !== revision.current) return;
        followPageCursor.current = next.cursor;
        setFollowCursor(next.cursor);
        setFollows(page.items);
        setNextFollowCursor(page.nextCursor ?? "");
      } else {
        const follow = await followForTitle(client, next.title?.animeId ?? "");
        if (!alive.current || current !== revision.current || (focusVisit !== undefined && focusVisit !== visit.current)) return;
        selectedTitleID.current = next.title?.animeId ?? "";
        setSelectedTitle(next.title);
        setSelectedFollow(follow);
        if (focusVisit !== undefined) pendingFocus.current = focusVisit;
      }
    } catch (error) {
      if (alive.current && current === revision.current && (focusVisit === undefined || focusVisit === visit.current)) {
        if (!("retry" in next)) setMessage("Could not load release subscriptions. Try again.");
        onError(error);
      }
    } finally {
      if (alive.current && current === revision.current) {
        inFlight.current = false;
        setBusy(false);
      }
    }
  }, [client, readFollows, onError]);
  useEffect(() => {
    // Look up an exact follow even when it is on another page. Queue
    // behind refresh/save so a shortcut cannot interrupt an in-flight write.
    if (!open || busy || followRead !== "ready" || inFlight.current || !pendingTitle.current) return;
    const target = pendingTitle.current;
    pendingTitle.current = null;
    void changeFollowView({ title: target.target }, target.visit);
  }, [open, busy, followRead, settingsVisit, changeFollowView]);
  useEffect(() => {
    if (!open || busy || pendingFocus.current !== visit.current) return;
    pendingFocus.current = null;
    // Do not steal focus if the viewer moved elsewhere while loading.
    if (document.activeElement === heading.current) selectedRow.current?.focus();
  }, [open, busy, selectedID]);
  async function mutate(path: string, method: string, body?: object, followDraftID?: string, correctedFollow?: "ANIME" | "FRANCHISE") {
    if (inFlight.current) return;
    inFlight.current = true;
    const current = ++revision.current;
    setBusy(true);
    setMessage("");
    let saved = false;
    try {
      await client.request<void>(path, {
        method,
        headers: { "Content-Type": "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      if (!alive.current || current !== revision.current) return;
      saved = true;
      if (correctedFollow) {
        followPageCursor.current = "";
        setFollowCursor("");
        setFollows(items => items.filter(item => item.animeId !== followDraftID || (item.scope ?? "ANIME") !== correctedFollow));
        if (selectedTitleID.current === followDraftID) {
          selectedTitleID.current = "";
          setSelectedTitle(null);
          setSelectedFollow(null);
        }
      }
      if (followDraftID === undefined) {
        await readNotices(current, cursor, unreadFilter.current, kindFilter.current);
      } else {
        await readFollows(current);
      }
      if (alive.current && current === revision.current && followDraftID) {
        setFollowDrafts(drafts => {
          const next = { ...drafts };
          delete next[followDraftID];
          return next;
        });
      }
      if (alive.current && current === revision.current) setMessage(correctedFollow ? "Release follow moved." : "Release alerts updated.");
    } catch (error) {
      if (alive.current && current === revision.current) {
        if (saved) {
          setMessage(correctedFollow ? "Release follow moved. Refresh alerts to see the change." : "Release alerts saved. Refresh alerts to see the change.");
        } else if (correctedFollow && error instanceof ApiError && (error.status === 404 || error.status === 409)) {
          setMessage("The follow or destination changed. Refresh alerts and review the move again.");
        } else {
          setMessage("Could not update release alerts. Try again.");
        }
        onError(error);
      }
    } finally {
      if (alive.current && current === revision.current) {
        inFlight.current = false;
        setBusy(false);
      }
    }
  }
  const showFollowRows = followRead === "ready";
  const pagedFollows = Boolean(followCursor || nextFollowCursor);
  const displayedFollows = new Map(follows.map(item => [item.animeId, item]));
  if (selectedFollow) displayedFollows.set(selectedFollow.animeId, selectedFollow);
  const titles = new Map<string, string>();
  for (const item of library) {
    if (!pagedFollows || item.animeId === selectedID) titles.set(item.animeId, item.title);
  }
  if (selectedTitle) titles.set(selectedTitle.animeId, selectedTitle.title);
  for (const follow of displayedFollows.values()) titles.set(follow.animeId, follow.title);
  const titleChoices = new Map(library.map(item => [item.animeId, item]));
  if (selectedTitle && !titleChoices.has(selectedID)) titleChoices.set(selectedID, selectedTitle);
  return (
    <section aria-label="Release alerts" className="mt-8 rounded-2xl border border-white/10 bg-white/[.03] p-5">
      <button aria-expanded={open} aria-controls="release-alert-panel" onClick={() => {
        if (open) {
          visit.current++;
          pendingTitle.current = null;
          pendingFocus.current = null;
        }
        setOpen(!open);
      }}
        className="text-sm text-violet-200 underline">
        {open ? "Hide release alerts" : "Manage release alerts"}
      </button>
      {!open && unreadCount !== null && unreadCount > 0 && (
        <span role="status" className="ml-3 text-xs text-violet-200">Unread alerts: {unreadCount}</span>
      )}
      {open && <div id="release-alert-panel" className="mt-4">
        <h2 ref={heading} tabIndex={-1} className="font-semibold">Release alerts</h2>
        <p className="mt-2 text-sm text-slate-400">Checks for new alerts when this tab is visible. An open history page stays in place without automatic refresh. Release notices require confirmation. Franchise follows can include linked season and movie announcements. Scheduled times can change.</p>
        <button disabled={busy} onClick={() => void refresh()} className="mt-3 text-sm underline disabled:opacity-50">{cursor ? "Back to latest alerts" : "Refresh alerts"}</button>
        <p role="status" className="mt-2 text-sm text-slate-400">{busy ? "Loading release alerts…" : message}</p>
        {!cursor && catchingUp && <p className="mt-2 text-sm text-amber-200">More release alerts are waiting. {oldestPendingAt && <>The oldest pending release is from {new Date(oldestPendingAt).toLocaleString()}. </>}Refresh alerts to check the next batch.</p>}
        <ReleaseEmailSettings client={client} />
        <ReleasePushSettings client={client} />
        <h3 className="mt-5 font-medium">Followed releases</h3>
        {followRead === "failed" && <>
          <p role="status" className="mt-2 text-sm text-slate-400">Could not load release subscriptions. Try again.</p>
          <button type="button" disabled={busy} onClick={() => void changeFollowView({ retry: true })}
            className="mt-2 text-sm underline disabled:opacity-50">Retry release subscriptions</button>
        </>}
        {showFollowRows && pagedFollows && titleChoices.size > 0 && (
          <label className="mt-2 block text-sm">
            Release settings for a title
            <select value={selectedID} disabled={busy} onChange={event => void changeFollowView({ title: titleChoices.get(event.target.value) ?? null })}
              className="ml-2 rounded-lg border border-white/10 bg-slate-900 p-2 text-xs">
              <option value="">Choose a title</option>
              {Array.from(titleChoices.values(), item => <option key={item.animeId} value={item.animeId}>{item.title}</option>)}
            </select>
          </label>
        )}
        {showFollowRows && titles.size === 0 && <p className="mt-2 text-sm text-slate-400">{pagedFollows ? "No followed releases on this page." : "Open a title in the catalog to choose its release settings."}</p>}
        {showFollowRows && <ul className="mt-3 space-y-3">
          {Array.from(titles, ([id, title]) => {
            const follow = displayedFollows.get(id);
            const draft = followDrafts[id];
            return <li key={id} ref={selectedID === id ? selectedRow : undefined} tabIndex={selectedID === id ? -1 : undefined}
              className="flex flex-wrap items-center gap-3 rounded-xl bg-white/5 p-3">
              <span className="grow text-sm">{title}</span>
              <select aria-label={"Release scope " + title} value={draft?.scope ?? follow?.scope ?? "ANIME"} disabled={busy}
                onChange={e => setFollowDrafts(current => ({ ...current, [id]: { ...current[id], scope: e.target.value } }))}
                className="rounded-lg border border-white/10 bg-slate-900 p-2 text-xs">
                <option value="ANIME">Only this title</option><option value="FRANCHISE">All linked seasons and films</option>
              </select>
              <select aria-label={"Release track " + title} value={draft?.track ?? follow?.track ?? "SUB"}
                disabled={busy} onChange={e => setFollowDrafts(current => ({ ...current, [id]: { ...current[id], track: e.target.value } }))}
                className="rounded-lg border border-white/10 bg-slate-900 p-2 text-xs">
                {tracks.map(track => <option key={track} value={track}>{track === "ALL" ? "All tracks" : track}</option>)}
              </select>
              <label className="flex items-center gap-1 text-xs">
                <input type="checkbox" aria-label={"Schedule changes and cancellations " + title} disabled={busy}
                  checked={draft?.scheduleNotices ?? follow?.scheduleNotices ?? false}
                  onChange={event => setFollowDrafts(current => ({ ...current, [id]: { ...current[id], scheduleNotices: event.target.checked } }))} />
                Schedule changes and cancellations
              </label>
              <button disabled={busy} aria-label={(follow ? "Save release settings " : "Follow releases ") + title}
                onClick={() => void mutate("/follows/" + id, "PUT", { track: draft?.track ?? follow?.track ?? "SUB", scope: draft?.scope ?? follow?.scope ?? "ANIME", scheduleNotices: draft?.scheduleNotices ?? follow?.scheduleNotices ?? false }, id)}
                className="text-xs text-violet-200 underline disabled:opacity-50">{follow ? "Save settings" : "Follow releases"}</button>
              {follow && <button disabled={busy} aria-label={"Stop alerts " + title}
                onClick={() => void mutate("/follows/" + id + "?scope=" + (follow.scope ?? "ANIME"), "DELETE", undefined, id)} className="text-xs text-rose-200 underline disabled:opacity-50">Stop alerts</button>}
              {follow?.createdAt && <FollowRelink
                key={JSON.stringify([follow.createdAt, follow.track, follow.scope, follow.scheduleNotices])}
                client={client} animeId={id} title={title} track={follow.track} scope={follow.scope ?? "ANIME"}
                scheduleNotices={follow.scheduleNotices ?? false} disabled={busy} onError={onError}
                lookupDestination={(targetAnimeId, signal) => followForTitle(client, targetAnimeId, signal)}
                onSave={(targetAnimeId, keepDestination) => mutate("/follows/" + id + "/relink", "POST", {
                  targetAnimeId, expectedCreatedAt: follow.createdAt, track: follow.track, reviewSelectedScopes: true,
                  ...(keepDestination ? { keepDestination } : {}),
                  scope: follow.scope ?? "ANIME", scheduleNotices: follow.scheduleNotices ?? false,
                }, id, follow.scope ?? "ANIME")} />}
            </li>;
          })}
        </ul>}
        {showFollowRows && (followCursor || nextFollowCursor) && (
          <div className="mt-3 flex flex-wrap gap-3 text-sm">
            {followCursor && <button type="button" disabled={busy} onClick={() => void changeFollowView({ cursor: "" })}
              className="underline disabled:opacity-50">Newest follows</button>}
            {nextFollowCursor && <button type="button" disabled={busy} onClick={() => void changeFollowView({ cursor: nextFollowCursor })}
              className="underline disabled:opacity-50">Older follows</button>}
          </div>
        )}
        <h3 className="mt-5 font-medium">{cursor ? "Notification history" : "Recent notifications"}</h3>
        {noticeRead === "failed" && <p role="status" className="mt-2 text-sm text-slate-400">Could not refresh release alerts. Try again.</p>}
        {unreadCount !== null && <p className="mt-2 text-sm text-slate-400">Unread alerts: {unreadCount}</p>}
        {(unreadCount === null ? notices.length > 0 : unreadCount > 0) && (
          <button type="button" disabled={busy} onClick={() => void mutate("/notifications/read-all", "PATCH")}
            className="mt-2 text-xs underline disabled:opacity-50">Mark all alerts as read</button>
        )}
        {cursor && <p className="mt-2 text-sm text-slate-400">Automatic refresh is paused while viewing history. Return to the latest page to check for new releases.</p>}
        <label className="mt-2 flex items-center gap-2 text-sm">
          <input type="checkbox" checked={unreadOnly} disabled={busy}
            onChange={event => void refresh("", event.target.checked)} />
          Show unread alerts only
        </label>
        <label className="mt-2 block text-sm">Notification type
          <select value={noticeKind} disabled={busy}
            onChange={event => void refresh("", unreadFilter.current, event.target.value as NoticeKind)}
            className="ml-2 rounded-lg border border-white/10 bg-slate-950 p-2">
            <option value="">All notifications</option>
            <option value="release">Confirmed releases</option>
            <option value="announcement">Linked season and film announcements</option>
            <option value="schedule">Schedule notices</option>
          </select>
        </label>
        {!busy && noticeRead === "ready" && notices.length === 0 && (
          <p className="mt-2 text-sm text-slate-400">{noticeKind ? "No matching release notifications." : unreadOnly ? "No unread release alerts." : "No release notifications yet."}</p>
        )}
        <ul className="mt-3 space-y-3" aria-label="Release notifications">
          {notices.map(notice => <li key={notice.id} className="rounded-xl bg-white/5 p-3">
            <p className="text-sm font-medium">{notice.title} {notice.retracted && <span className="ml-2 text-xs text-amber-200">Retracted</span>} {!notice.readAt && <span className="ml-2 text-xs text-violet-200">Unread</span>}</p>
            <p className="mt-1 text-sm text-slate-300">{notice.body}</p>
            {notice.retracted && <p className="mt-1 text-xs text-amber-200">This release notice was withdrawn after a catalog review.</p>}
            {notice.retracted && notice.revisedReleaseAt && <p className="mt-1 text-xs text-slate-400">
              Revised confirmed release time <time dateTime={notice.revisedReleaseAt}>{new Date(notice.revisedReleaseAt).toLocaleString()}</time>
            </p>}
            {notice.provider && <p className="mt-1 text-xs text-slate-400">
              {notice.provider === "tvmaze" ? <ProviderCredit provider="tvmaze" /> : "Source: " + notice.provider}
            </p>}
            <p className="mt-1 text-xs text-slate-500">{new Date(notice.createdAt).toLocaleString()}</p>
            {notice.animeId && notice.animeTitle && <div className="mt-2">
              <CatalogDetails key={notice.animeId} client={client} id={notice.animeId} title={notice.animeTitle} onError={onError} />
            </div>}
            {!notice.readAt && <button disabled={busy} onClick={() => void mutate("/notifications/" + notice.id + "/read", "PATCH")}
              className="mt-2 text-xs underline disabled:opacity-50">Mark as read</button>}
          </li>)}
        </ul>
        {nextCursor && <button disabled={busy} onClick={() => void refresh(nextCursor)} className="mt-3 text-sm underline disabled:opacity-50">Older notifications</button>}
        <p className="mt-4 text-xs text-slate-500">Showing up to 50 follows and 100 notifications per page.</p>
      </div>}
    </section>
  );
}
