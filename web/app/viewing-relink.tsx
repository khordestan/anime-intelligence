"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiClient, ApiError } from "../lib/api";

type LibraryCandidate = { watchStatus: string; watchCycle?: number; episodesWatched: number; exactProgress?: boolean; storedEpisodeTotal?: number; rating?: number; seasonRating?: number; updatedAt?: string };

type Candidate = { id: string; title: string; releaseYear?: number; mediaType?: string };

export default function ViewingRelink({ status, hasArchive, client, entryId, animeId, trackedEntries, title, updatedAt, hasProgress, storedEpisodeTotal, seriesRating, seasonRating, disabled, onSaved, onError }: {
  status: "PLANNING" | "WATCHING" | "REWATCH" | "COMPLETED" | "ON_HOLD" | "DROPPED";
  hasArchive: boolean;
  client: ApiClient;
  entryId: string;
  animeId: string;
  trackedEntries: ReadonlyMap<string, LibraryCandidate>;
  title: string;
  updatedAt: string;
  hasProgress: boolean;
  storedEpisodeTotal?: number;
  seriesRating?: number;
  seasonRating?: number;
  disabled: boolean;
  onSaved: () => Promise<void>;
  onError: (error: unknown) => void;
}) {
  const mode = status.toLowerCase().replace("_", "-");
  const entryLabel = { PLANNING: "Planning", WATCHING: "Watching", REWATCH: "rewatch", COMPLETED: "completed", ON_HOLD: "on-hold", DROPPED: "dropped" }[status];
  const needsProgressApproval = hasProgress || storedEpisodeTotal !== undefined;
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [candidates, setCandidates] = useState<Candidate[] | null>(null);
  const [review, setReview] = useState<{ title: Candidate; expectedUpdatedAt: string; replacePlanningUpdatedAt?: string; combination?: LibraryCandidate } | null>(null);
  const [ratingPreference, setRatingPreference] = useState("");
  const [replacePlanning, setReplacePlanning] = useState(false);
  const [keepHistory, setKeepHistory] = useState(false);
  const [keepNote, setKeepNote] = useState(false);
  const [keepProgress, setKeepProgress] = useState(false);
  const [keepSeasonRating, setKeepSeasonRating] = useState(false);
  const [keepSeriesRating, setKeepSeriesRating] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const revision = useRef(0);
  useEffect(() => () => { revision.current++; }, []);

  async function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!query.trim() || busy || disabled) return;
    const current = ++revision.current;
    setBusy(true);
    setError("");
    setReview(null);
    setCandidates(null);
    try {
      const params = new URLSearchParams({ q: query.trim(), limit: "8" });
      const result = await client.request<{ items: Candidate[] }>("/anime?" + params);
      if (current === revision.current) setCandidates(result.items.filter(item => item.id !== animeId));
    } catch (failure) {
      if (current === revision.current) {
        setError("Could not search the catalog. Try again.");
        onError(failure);
      }
    } finally {
      if (current === revision.current) setBusy(false);
    }
  }

  const combination = review?.combination;
  const ratingsConflict = !!combination && (
    (!!seriesRating && !!combination.rating && seriesRating !== combination.rating) ||
    (!!seasonRating && !!combination.seasonRating && seasonRating !== combination.seasonRating)
  );
  const needsApproval = combination ? ratingsConflict && !ratingPreference : (!!review?.replacePlanningUpdatedAt && !replacePlanning) || (hasArchive && !keepHistory) || (needsProgressApproval && !keepProgress) || (!!seriesRating && !keepSeriesRating) || (!!seasonRating && !keepSeasonRating);

  async function save() {
    if (!review || busy || disabled || needsApproval) return;
    const current = ++revision.current;
    setBusy(true);
    setError("");
    try {
      if (combination) {
        await client.request("/tracker/" + entryId + "/combine", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            targetAnimeId: review.title.id,
            expectedUpdatedAt: review.expectedUpdatedAt,
            destinationUpdatedAt: combination.updatedAt,
            ...(ratingPreference ? { ratingPreference } : {}),
          }),
        });
      } else {
        await client.request("/tracker/" + entryId + "/relink-" + mode, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ targetAnimeId: review.title.id, expectedUpdatedAt: review.expectedUpdatedAt, ...(review.replacePlanningUpdatedAt ? { replacePlanningUpdatedAt: review.replacePlanningUpdatedAt } : {}), ...(hasArchive && keepHistory ? { keepHistory: true } : {}), ...(keepNote ? { keepNote: true } : {}), ...(needsProgressApproval && keepProgress ? { keepProgress: true } : {}), ...(seriesRating && keepSeriesRating ? { keepSeriesRating: true } : {}), ...(seasonRating && keepSeasonRating ? { keepSeasonRating: true } : {}) }),
        });
      }
      if (current === revision.current) {
        await onSaved();
        if (current === revision.current) setOpen(false);
      }
    } catch (failure) {
      if (current === revision.current) {
        if (failure instanceof ApiError && failure.code === "combine_notes_too_long") {
          setError("The combined note would exceed 2,000 characters. Shorten your notes and review again.");
        } else if (failure instanceof ApiError && failure.code === "combine_progress_incompatible") {
          setError("The saved episode lists, counts, or totals cannot be combined for this title.");
        } else if (failure instanceof ApiError && failure.code === "combine_ratings_incompatible") {
          setError("These ratings need review before the histories can be combined.");
        } else if (failure instanceof ApiError && failure.code === status.toLowerCase() + "_destination_progress_incompatible") {
          setError(storedEpisodeTotal === undefined
            ? "Choose a title with a known episode total that covers your saved progress."
            : `Choose a title with a known episode total of ${storedEpisodeTotal}.`);
        } else if (failure instanceof ApiError && failure.code === "relink_season_rating_incompatible") {
          setError("Choose a title with matching sourced season and part details to keep your season rating.");
        } else if (failure instanceof ApiError && (failure.status === 409 || failure.status === 404)) {
          setError("The entry or destination changed. Refresh the library and review again.");
        } else {
          setError(`Could not correct the ${mode} title. Try again.`);
        }
        onError(failure);
      }
    } finally {
      if (current === revision.current) setBusy(false);
    }
  }

  return (
    <div className="mt-4 border-t border-white/10 pt-3 text-xs">
      {open ? (
        <section aria-label={`Correct ${mode} title for ${title}`}>
          {!review && (
            <form onSubmit={search} className="flex items-end gap-2">
              <label className="grow">
                Find the intended title
                <input value={query} maxLength={100} disabled={busy || disabled}
                  onChange={event => { setQuery(event.target.value); setCandidates(null); setError(""); }}
                  className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" />
              </label>
              <button type="submit" disabled={busy || disabled || !query.trim()} className="p-2 underline">Search titles</button>
            </form>
          )}
          {!review && candidates && (candidates.length ? (
            <ul className="mt-2 space-y-1">
              {candidates.map(candidate => {
                const tracked = trackedEntries.get(candidate.id);
                const planningVersion = tracked?.watchStatus === "PLANNING" && (tracked.watchCycle ?? 1) === 1 &&
                  tracked.episodesWatched === 0 && !tracked.exactProgress && tracked.storedEpisodeTotal === undefined &&
                  !tracked.rating && !tracked.seasonRating ? tracked.updatedAt : undefined;
                return <li key={candidate.id}>
                  <button type="button" disabled={busy || disabled || (!!tracked && !tracked.updatedAt)}
                    onClick={() => setReview({ title: candidate, expectedUpdatedAt: updatedAt, replacePlanningUpdatedAt: planningVersion, combination: planningVersion ? undefined : tracked })} className="underline">
                    {candidate.title}{candidate.releaseYear ? " · " + candidate.releaseYear : ""}{candidate.mediaType ? " · " + candidate.mediaType : ""}
                    {planningVersion ? " · Planning entry" : tracked ? " · Combine watch histories" : ""}
                  </button>
                  {planningVersion && tracked && <button type="button" disabled={busy || disabled}
                    onClick={() => setReview({ title: candidate, expectedUpdatedAt: updatedAt, combination: tracked })}
                    className="ml-2 underline">
                    Combine histories with {candidate.title}
                  </button>}
                </li>;
              })}
            </ul>
          ) : <p className="mt-2 text-slate-300">No other title matches.</p>)}
          {review && (
            <div className="mt-2 text-slate-300">
              {combination ? <>
                <p>Combine the watch histories for <strong>{title}</strong> and <strong>{review.title.title}</strong> under {review.title.title}?</p>
                <p className="mt-2">Both notes and archived passes are kept. Episode selections are combined and count-only progress uses the higher count. The destination keeps its status and dates unless it is a Planning entry.</p>
                {ratingsConflict && <label className="mt-2 block">
                  Choose which ratings to keep where they differ
                  <select value={ratingPreference} disabled={busy || disabled} onChange={event => setRatingPreference(event.target.value)} className="ml-2 bg-slate-950">
                    <option value="">Choose ratings for conflicts</option>
                    <option value="source">Source entry ({title}) · {[seriesRating && `Series ${seriesRating}/5`, seasonRating && `Season ${seasonRating}/5`].filter(Boolean).join(" · ")}</option>
                    <option value="destination">Destination entry ({review.title.title}) · {[combination.rating && `Series ${combination.rating}/5`, combination.seasonRating && `Season ${combination.seasonRating}/5`].filter(Boolean).join(" · ")}</option>
                  </select>
                </label>}
              </> : <>
              <p>Replace the {entryLabel} entry for <strong>{title}</strong> with a new {entryLabel} entry for <strong>{review.title.title}</strong>?</p>
              {review.replacePlanningUpdatedAt && <label className="mt-2 flex items-center gap-2">
                <input type="checkbox" checked={replacePlanning} disabled={busy || disabled} onChange={event => setReplacePlanning(event.target.checked)} />
                Replace my existing Planning entry if it has no saved activity
              </label>}
              {hasArchive && <label className="mt-2 flex items-center gap-2">
                <input type="checkbox" checked={keepHistory} disabled={busy || disabled} onChange={event => setKeepHistory(event.target.checked)} />
                Keep my archived viewing passes
              </label>}
              <label className="mt-2 flex items-center gap-2">
                <input type="checkbox" checked={keepNote} disabled={busy || disabled} onChange={event => setKeepNote(event.target.checked)} />
                Keep my existing note, if any
              </label>
              {needsProgressApproval && <label className="mt-2 flex items-center gap-2">
                <input type="checkbox" checked={keepProgress} disabled={busy || disabled} onChange={event => setKeepProgress(event.target.checked)} />
                Keep my episode progress. {storedEpisodeTotal === undefined
                  ? "The destination must support the saved episodes."
                  : `The destination must match my stored episode total of ${storedEpisodeTotal}.`}
              </label>}
              {!!seriesRating && <label className="mt-2 flex items-center gap-2">
                <input type="checkbox" checked={keepSeriesRating} disabled={busy || disabled} onChange={event => setKeepSeriesRating(event.target.checked)} />
                Keep my series rating of {seriesRating} out of 5.
              </label>}
              {!!seasonRating && <label className="mt-2 flex items-center gap-2">
                <input type="checkbox" checked={keepSeasonRating} disabled={busy || disabled} onChange={event => setKeepSeasonRating(event.target.checked)} />
                Keep my season rating of {seasonRating} out of 5.
              </label>}
              </>}
              <button type="button" disabled={busy || disabled || needsApproval} onClick={() => void save()} className="mt-2 text-violet-200 underline disabled:opacity-50">{combination ? "Confirm combination" : `Confirm ${mode} title correction`}</button>
              <button type="button" disabled={busy || disabled} onClick={() => { setReview(null); setRatingPreference(""); setReplacePlanning(false); setKeepHistory(false); setKeepNote(false); setKeepProgress(false); setKeepSeriesRating(false); setKeepSeasonRating(false); setError(""); }} className="ml-3 underline">Back to search results</button>
            </div>
          )}
          {error && <p role="alert" className="mt-2 text-rose-200">{error}</p>}
          <button type="button" disabled={busy} onClick={() => {
            setOpen(false);
            setQuery("");
            setRatingPreference("");
            setReplacePlanning(false);
            setKeepHistory(false);
            setKeepNote(false);
            setKeepProgress(false);
            setKeepSeriesRating(false);
            setKeepSeasonRating(false);
            setReview(null);
            setCandidates(null);
            setError("");
          }} className="mt-2 underline">Cancel correction</button>
        </section>
      ) : <button type="button" disabled={busy || disabled} aria-label={`Correct ${mode} title for ${title}`}
        onClick={() => setOpen(true)} className="text-violet-200 underline disabled:opacity-50">Correct {mode} title</button>}
    </div>
  );
}
