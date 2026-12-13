"use client";

import type { Dispatch, SetStateAction } from "react";
import { labels, maxBulkStatusEntries, statuses, type BulkStatusTarget } from "../lib/library";

export type BulkEditAction = "status" | "rating" | "progress" | "remove";

// Bulk edit controls. Selection lives on each library card; the page owns
// the requests and their account fencing.
export default function LibraryBulkEdit({
  busy, bulkEntries, setBulkEntries, reviewBulkRemoval, setReviewBulkRemoval,
  bulkStatus, setBulkStatus, bulkRating, setBulkRating, onApply,
}: {
  busy: boolean;
  bulkEntries: BulkStatusTarget[] | null;
  setBulkEntries: Dispatch<SetStateAction<BulkStatusTarget[] | null>>;
  reviewBulkRemoval: boolean;
  setReviewBulkRemoval: (value: boolean) => void;
  bulkStatus: string;
  setBulkStatus: (value: string) => void;
  bulkRating: string;
  setBulkRating: (value: string) => void;
  onApply: (action: BulkEditAction, toKnownTotal?: boolean) => Promise<void>;
}) {
  return (
  <div className="mt-4 flex flex-wrap items-center gap-3 text-sm">
    <button type="button" disabled={busy} className="underline" onClick={() => {
      setBulkEntries(bulkEntries === null ? [] : null);
      setReviewBulkRemoval(false);
      setBulkStatus("");
      setBulkRating("");
    }}>
      {bulkEntries === null ? "Edit multiple entries" : "Cancel bulk edit"}
    </button>
    {bulkEntries !== null && (
      <>
        <span role="status">{bulkEntries.length} selected (maximum {maxBulkStatusEntries})</span>
        {reviewBulkRemoval ? (
          <div role="group" aria-label="Review library removals" className="basis-full rounded-lg border border-rose-400/30 p-3">
            <p>Remove these titles and their ratings, progress, notes and archived viewing passes?</p>
            <ul className="my-2 list-disc space-y-1 pl-5">
              {bulkEntries.map(target => <li key={target.id}>{target.title}</li>)}
            </ul>
            <div className="flex gap-3">
              <button type="button" disabled={busy} className="text-rose-300 underline" onClick={() => void onApply("remove")}>
                Confirm removal of selected entries
              </button>
              <button type="button" disabled={busy} className="underline" onClick={() => setReviewBulkRemoval(false)}>
                Keep selected entries
              </button>
            </div>
          </div>
        ) : (
          <>
            <select aria-label="Bulk watch status" disabled={busy} value={bulkStatus} onChange={event => setBulkStatus(event.target.value)}
              className="rounded-lg border border-white/10 bg-slate-900 p-2">
              <option value="">Choose status</option>
              {statuses.slice(1).map(status => <option key={status} value={status}>{labels[status]}</option>)}
            </select>
            <button type="button" disabled={busy || bulkEntries.length === 0 || !bulkStatus}
              onClick={() => void onApply("status")} className="rounded-lg bg-violet-300 px-3 py-2 text-slate-950 disabled:opacity-50">
              Apply status to selected
            </button>
            <select aria-label="Bulk series rating" disabled={busy} value={bulkRating}
              onChange={event => setBulkRating(event.target.value)}
              className="rounded-lg border border-white/10 bg-slate-900 p-2">
              <option value="">Choose series rating</option>
              <option value="clear">Clear series rating</option>
              {[1, 2, 3, 4, 5].map(score => <option key={score} value={score}>{score} / 5</option>)}
            </select>
            <button type="button" disabled={busy || bulkEntries.length === 0 || !bulkRating}
              onClick={() => void onApply("rating")} className="rounded-lg bg-violet-300 px-3 py-2 text-slate-950 disabled:opacity-50">
              {bulkRating === "clear" ? "Clear rating for selected" : "Apply rating to selected"}
            </button>
            <button type="button" disabled={busy || bulkEntries.length === 0 || !bulkEntries.every(target => target.canAdvance)}
              onClick={() => void onApply("progress")} className="rounded-lg bg-violet-300 px-3 py-2 text-slate-950 disabled:opacity-50">
              Add one watched episode to selected
            </button>
            <button type="button" disabled={busy || bulkEntries.length === 0 || !bulkEntries.every(target => target.canAdvance && target.expectedTotalEpisodes !== undefined)}
              onClick={() => void onApply("progress", true)} className="rounded-lg border border-white/20 px-3 py-2 disabled:opacity-50">
              Set selected watched counts to known totals
            </button>
            {bulkEntries.some(target => !target.canAdvance) && <span className="text-xs text-slate-300">
              Bulk progress requires count-mode entries with episodes remaining.
            </span>}
            <button type="button" disabled={busy || !bulkEntries.length || bulkEntries.some(target => !target.expectedUpdatedAt)}
              onClick={() => setReviewBulkRemoval(true)} className="rounded-lg border border-rose-400/30 px-3 py-2 text-rose-300 disabled:opacity-50">
              Review selected entries for removal
            </button>
          </>
        )}
      </>
    )}
  </div>
  );
}
