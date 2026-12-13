"use client";

import { useMemo } from "react";
import MonthlyViewingHistory from "./monthly-viewing-history";
import type { ApiClient } from "../lib/api";
import { labels, statuses, type Entry } from "../lib/library";

export function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-2xl border border-white/10 bg-white/[.03] p-5">
      <p className="text-xs text-slate-500">{label}</p>
      <p className="mt-2 text-3xl font-semibold tabular-nums">{value}</p>
    </div>
  );
}


type RatingSummary = { counts: number[]; rated: number; total: number };

function isRating(score: number | undefined): score is number {
  return score != null && Number.isInteger(score) && score >= 1 && score <= 5;
}

function summarizeRatings(scores: (number | undefined)[]): RatingSummary {
  const summary = { counts: [0, 0, 0, 0, 0], rated: 0, total: 0 };
  for (const score of scores) {
    if (!isRating(score)) continue;
    summary.counts[score - 1]++;
    summary.rated++;
    summary.total += score;
  }
  return summary;
}

function RatingDistribution({ summary, label }: { summary: RatingSummary; label: string }) {
  if (!summary.rated) return null;
  return (
    <>
      <p className="text-slate-300">Average {(summary.total / summary.rated).toFixed(1)} out of 5</p>
      <ul aria-label={label} className="mt-2 space-y-1">
        {summary.counts.map((count, index) => (
          <li key={index} className="grid grid-cols-[auto_1fr_auto] items-center gap-2 text-slate-300">
            <span>{index + 1} / 5</span>
            <meter className="w-full" aria-hidden="true" min={0} max={summary.rated} value={count} />
            <span className="tabular-nums">{count} {count === 1 ? "title" : "titles"}</span>
          </li>
        ))}
      </ul>
    </>
  );
}

export default function LibrarySummary({ entries, historyClient, onError }: {
  entries: Entry[];
  historyClient?: ApiClient;
  onError: (error: unknown) => void;
}) {
  const summary = useMemo(() => {
    const byStatus = new Map<string, number>();
    const seasonEntries = entries.filter(entry => entry.seasonRatingAvailable);
    let active = 0;
    let withTotal = 0;
    let remaining = 0;
    let exact = 0;
    let archivedPasses = 0;
    let rewatchedTitles = 0;
    let activeRewatches = 0;
    for (const entry of entries) {
      byStatus.set(entry.watchStatus, (byStatus.get(entry.watchStatus) ?? 0) + 1);
      if (entry.exactProgress) exact++;
      const cycle = entry.watchCycle ?? 1;
      const isRewatch = Number.isInteger(cycle) && cycle > 1 && cycle <= 1000;
      if (isRewatch) {
        archivedPasses += cycle - 1;
        rewatchedTitles++;
      }
      if (entry.watchStatus !== "WATCHING" && entry.watchStatus !== "ON_HOLD") continue;
      if (isRewatch) activeRewatches++;
      active++;
      if (entry.totalEpisodes != null && entry.totalEpisodes > 0) {
        withTotal++;
        remaining += Math.max(entry.totalEpisodes - entry.episodesWatched, 0);
      }
    }
    const pairedRatings = { same: 0, seasonHigher: 0, seriesHigher: 0 };
    for (const entry of seasonEntries) {
      if (!isRating(entry.rating) || !isRating(entry.seasonRating)) continue;
      if (entry.rating === entry.seasonRating) pairedRatings.same++;
      else if (entry.seasonRating > entry.rating) pairedRatings.seasonHigher++;
      else pairedRatings.seriesHigher++;
    }
    return {
      byStatus, active, withTotal, remaining, exact, pairedRatings, archivedPasses, rewatchedTitles, activeRewatches,
      series: summarizeRatings(entries.map(entry => entry.rating)),
      season: summarizeRatings(seasonEntries.map(entry => entry.seasonRating)),
      seasonEntries: seasonEntries.length,
    };
  }, [entries]);

  const { same, seasonHigher, seriesHigher } = summary.pairedRatings;
  const paired = same + seasonHigher + seriesHigher;

  return (
    <details className="mt-4 rounded-xl border border-white/10 bg-white/[.03] p-4">
      <summary className="cursor-pointer text-sm font-medium">Library summary</summary>
      <section aria-label="Library summary" className="mt-3 grid gap-4 text-sm sm:grid-cols-2">
        <div>
          <h3 className="font-medium">Watch statuses</h3>
          <dl className="mt-2 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-slate-300">
            {statuses.slice(1).map(status => (
              <div key={status} className="contents">
                <dt>{labels[status]}</dt>
                <dd className="text-right tabular-nums">{summary.byStatus.get(status) ?? 0}</dd>
              </div>
            ))}
          </dl>
        </div>
        <section aria-labelledby="series-rating-summary">
          <h3 id="series-rating-summary" className="font-medium">Series ratings</h3>
          <p className="mt-2 text-slate-300">{summary.series.rated} of {entries.length} titles rated</p>
          <RatingDistribution summary={summary.series} label="Rating distribution" />
        </section>
        <div>
          <h3 className="font-medium">Episode progress</h3>
          <p className="mt-2 text-slate-300">{summary.exact} of {entries.length} titles track exact episodes</p>
          {summary.active > 0 && (
            <p className="mt-1 text-slate-300">
              {summary.withTotal > 0
                ? `${summary.remaining} episodes left across ${summary.withTotal} titles with recorded totals (${summary.active} watching or on hold)`
                : "No watching or on-hold titles have a recorded positive episode total"}
            </p>
          )}
        </div>
        {summary.rewatchedTitles > 0 && (
          <section aria-labelledby="viewing-pass-summary">
            <h3 id="viewing-pass-summary" className="font-medium">Viewing passes</h3>
            <p className="mt-2 text-slate-300">
              {summary.archivedPasses} previous completed {summary.archivedPasses === 1 ? "pass" : "passes"} across {summary.rewatchedTitles} {summary.rewatchedTitles === 1 ? "title" : "titles"}
            </p>
            <p className="mt-1 text-slate-300">
              {summary.activeRewatches} active or paused {summary.activeRewatches === 1 ? "rewatch" : "rewatches"}
            </p>
          </section>
        )}
        {summary.seasonEntries > 0 && (
          <section aria-labelledby="season-rating-summary">
            <h3 id="season-rating-summary" className="font-medium">Season and split-part ratings</h3>
            <p className="mt-2 text-slate-300">{summary.season.rated} of {summary.seasonEntries} eligible seasons or parts rated</p>
            <RatingDistribution summary={summary.season} label="Season rating distribution" />
            {paired > 0 && (
              <section aria-labelledby="paired-rating-summary" className="mt-3 text-slate-300">
                <h4 id="paired-rating-summary" className="font-medium">Rating comparison</h4>
                <p>{paired} {paired === 1 ? "title has" : "titles have"} both ratings</p>
                <dl className="mt-1 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1">
                  <dt>Series rating higher</dt><dd className="text-right tabular-nums">{seriesHigher}</dd>
                  <dt>Season or part rating higher</dt><dd className="text-right tabular-nums">{seasonHigher}</dd>
                  <dt>Same rating</dt><dd className="text-right tabular-nums">{same}</dd>
                </dl>
              </section>
            )}
          </section>
        )}
      </section>
      {historyClient && <MonthlyViewingHistory client={historyClient} onError={onError} />}
    </details>
  );
}
