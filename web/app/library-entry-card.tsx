"use client";

import type { Dispatch, SetStateAction } from "react";
import CatalogDetails from "./catalog-details";
import EpisodeEditor from "./episode-editor";
import NotesEditor from "./notes-editor";
import type { ReleaseAlertsHandle } from "./release-alerts";
import RewatchManager from "./rewatch-manager";
import ViewingRelink from "./viewing-relink";
import type { ApiClient } from "../lib/api";
import { isStatusOnlyFilm, labels, maxBulkStatusEntries, statuses, type BulkStatusTarget, type Entry } from "../lib/library";

type ReleaseSettingsTarget = NonNullable<Parameters<ReleaseAlertsHandle["openSettings"]>[0]>;

// One library entry. State and requests stay in the page so account
// fencing and refresh ordering are unchanged.
export default function LibraryEntryCard({
  entry: e, mode, canEdit, emailVerified, userId, busy, client, assistedAnalysis, trackedEntries,
  bulkEntries, setBulkEntries, reviewBulkRemoval, removing, onRemovalChange,
  onPatch, onRate, onMutate, onOpenReleaseSettings, onSaved, onError,
}: {
  entry: Entry;
  mode: "local" | "postgres" | null;
  canEdit: boolean;
  emailVerified: boolean;
  userId?: string;
  busy: boolean;
  client: ApiClient;
  assistedAnalysis: boolean;
  trackedEntries: ReadonlyMap<string, Entry>;
  bulkEntries: BulkStatusTarget[] | null;
  setBulkEntries: Dispatch<SetStateAction<BulkStatusTarget[] | null>>;
  reviewBulkRemoval: boolean;
  removing: boolean;
  onRemovalChange: (id: string | null) => void;
  onPatch: (body: object) => Promise<void>;
  onRate: (score: number) => Promise<void>;
  onMutate: (path: string, method: string, body?: object) => Promise<void>;
  onOpenReleaseSettings: (target: ReleaseSettingsTarget) => void;
  onSaved: () => Promise<void>;
  onError: (error: unknown) => void;
}) {
  return (
    <article
      className="rounded-2xl border border-white/10 bg-white/[.03] p-5"
    >
      <div className="flex items-start justify-between gap-3">
        <div>
          <h3 className="font-semibold">{e.title}</h3>
          {mode === "postgres" && canEdit && bulkEntries !== null && (
            <label className="mt-2 flex items-center gap-2 text-xs text-slate-300">
              <input type="checkbox" aria-label={"Select " + e.title + " for bulk edit"}
                checked={bulkEntries.some(target => target.id === e.id)}
                disabled={busy || reviewBulkRemoval || (bulkEntries.length >= maxBulkStatusEntries && !bulkEntries.some(target => target.id === e.id))}
                onChange={event => {
                  const checked = event.target.checked;
                  setBulkEntries(current => {
                    if (!current) return current;
                    if (!checked) return current.filter(target => target.id !== e.id);
                    if (current.length >= maxBulkStatusEntries || current.some(target => target.id === e.id)) return current;
                    return [...current, {
                      id: e.id,
                      title: e.title,
                      expectedUpdatedAt: e.updatedAt,
                      expectedCycle: e.watchCycle ?? 1,
                      expectedEpisodesWatched: e.episodesWatched,
                      expectedTotalEpisodes: e.totalEpisodes && e.totalEpisodes > e.episodesWatched ? e.totalEpisodes : undefined,
                      canAdvance: !isStatusOnlyFilm(e) && !e.exactProgress && e.episodesWatched < (e.totalEpisodes || 100000),
                    }];
                  });
                }} />
              Select for bulk edit
            </label>
          )}
          {mode === "postgres" && <p className="mt-1 text-xs text-slate-500">Viewing pass {e.watchCycle ?? 1}</p>}
          <p className="mt-1 text-xs text-slate-500">
            {isStatusOnlyFilm(e) ? "Film · tracked by watch status" :
              <>{e.episodesWatched}{e.totalEpisodes ? "/" + e.totalEpisodes : ""} episodes watched</>}
          </p>
        </div>
        <select
          value={e.watchStatus}
          disabled={busy}
          onChange={(x) =>
            void onPatch({ watchStatus: x.target.value })
          }
          className="rounded-lg border border-white/10 bg-slate-900 p-2 text-xs"
        >
          {statuses.slice(1).map((s) => (
            <option key={s} value={s}>
              {labels[s]}
            </option>
          ))}
        </select>
      </div>
      <div className="mt-4 flex items-center justify-between gap-2">
        <label className="text-xs text-slate-400">{e.seasonRatingAvailable ? "Series rating" : "Rating"}</label>
        <select
          disabled={busy}
          aria-label={"Rating " + e.title}
          value={e.rating ?? ""}
          onChange={(x) =>
            x.target.value && void onRate(Number(x.target.value))
          }
          className="rounded-lg border border-white/10 bg-slate-900 p-2 text-xs"
        >
          <option value="">Not rated</option>
          {[1, 2, 3, 4, 5].map((n) => (
            <option key={n} value={n}>
              {n} / 5
            </option>
          ))}
        </select>
        {!isStatusOnlyFilm(e) && <button
          disabled={busy || !!e.exactProgress}
          title={e.exactProgress ? "Use Edit watched episodes to preserve exact selections." : undefined}
          onClick={() =>
            void onPatch({ episodesWatched: e.episodesWatched + 1 })
          }
          className="rounded-lg border border-white/10 px-3 py-2 text-xs"
        >
          +1 episode
        </button>}
      </div>
      {mode === "postgres" && e.seasonRatingAvailable && (
        <label className="mt-2 flex items-center justify-between gap-2 text-xs text-slate-400">
          Season rating
          <select
            aria-label={"Season rating " + e.title}
            disabled={busy || !canEdit}
            value={e.seasonRating ?? ""}
            onChange={event => void onMutate("/tracker/" + e.id + "/season-rating", "PUT", {
              score: event.target.value ? Number(event.target.value) : null,
              expectedCycle: e.watchCycle ?? 1,
            })}
            className="rounded-lg border border-white/10 bg-slate-900 p-2"
          >
            <option value="">Not rated</option>
            {[1, 2, 3, 4, 5].map(score => <option key={score} value={score}>{score} / 5</option>)}
          </select>
        </label>
      )}
      {mode === "postgres" && emailVerified && (
        <button type="button" aria-label={"Open release settings for " + e.title}
          onClick={() => onOpenReleaseSettings({ animeId: e.animeId, title: e.title })}
          className="mt-2 text-xs text-violet-200 underline">Release settings</button>
      )}
      <CatalogDetails key={`catalog:${userId ?? "public"}:${e.animeId}`} client={client} id={e.animeId} title={e.title} onError={onError} assistedAnalysis={assistedAnalysis} />
      {mode === "postgres" && emailVerified && !isStatusOnlyFilm(e) && (
        <EpisodeEditor key={`episodes:${userId}:${e.id}`} client={client} id={e.id} title={e.title} disabled={busy || !canEdit} onSaved={onSaved} onError={onError} />
      )}
      {mode === "postgres" && emailVerified && (
        <RewatchManager client={client} id={e.id} title={e.title} completed={e.watchStatus === "COMPLETED"} disabled={busy || !canEdit} onSaved={onSaved} onError={onError} />
      )}
      {mode === "postgres" && emailVerified && (
        <NotesEditor client={client} id={e.id} title={e.title} disabled={busy || !canEdit} onSaved={onSaved} onError={onError} />
      )}
      {mode === "postgres" && emailVerified && (e.watchStatus === "PLANNING" || e.watchStatus === "WATCHING" || e.watchStatus === "COMPLETED" || e.watchStatus === "ON_HOLD" || e.watchStatus === "DROPPED") &&
        (e.watchStatus !== "PLANNING" || (e.watchCycle ?? 1) === 1) && e.updatedAt && (
          <ViewingRelink key={e.watchStatus + ":" + (e.watchCycle ?? 1)} status={e.watchStatus === "WATCHING" && (e.watchCycle ?? 1) > 1 ? "REWATCH" : e.watchStatus} hasArchive={(e.watchCycle ?? 1) > 1} client={client} entryId={e.id} animeId={e.animeId} trackedEntries={trackedEntries} title={e.title} updatedAt={e.updatedAt}
            hasProgress={e.episodesWatched > 0 || e.exactProgress === true}
            storedEpisodeTotal={e.storedEpisodeTotal}
            seriesRating={e.rating} seasonRating={e.seasonRating}
            disabled={busy || !canEdit} onSaved={onSaved} onError={onError} />
        )}
      {e.exactProgress && <p className="mt-2 text-xs text-slate-400">Exact episodes tracked; use the episode editor to change your selection.</p>}
      <div className="mt-4 border-t border-white/10 pt-3">
        {removing ? (
          <div role="group" aria-label={"Remove " + e.title}>
            <p className="text-sm text-slate-300">
              Remove {e.title} from your library? This also deletes its
              ratings, progress, notes and archived viewing passes. Adding it again starts fresh.
            </p>
            <div className="mt-3 flex gap-3">
              <button disabled={busy || !canEdit}
                onClick={() => void onMutate("/tracker/" + e.id, "DELETE")}
                className="rounded-lg border border-rose-400/30 px-3 py-2 text-xs text-rose-200 disabled:opacity-50">
                {busy ? "Please wait…" : "Confirm removal"}
              </button>
              <button disabled={busy} onClick={() => onRemovalChange(null)}
                className="text-xs text-slate-300 underline">Cancel</button>
            </div>
          </div>
        ) : (
          <button disabled={busy || !canEdit} onClick={() => onRemovalChange(e.id)}
            aria-label={"Remove " + e.title}
            className="text-xs text-rose-300 underline disabled:opacity-50">
            Remove from library
          </button>
        )}
      </div>
    </article>
  );
}
