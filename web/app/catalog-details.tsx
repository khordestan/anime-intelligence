"use client";

import { useEffect, useRef, useState } from "react";
import { ApiClient } from "../lib/api";
import { reviewedEpisodeTotalCitation } from "../lib/reviewed-episode-total";
import CatalogAnalysis from "./catalog-analysis";
import CatalogContinuity from "./catalog-continuity";
import CharacterCredits, { CreditList, type Credit } from "./catalog-credits";
import ProviderCredit from "./provider-credit";
import PremierePlanEvidence, { type PremierePlan } from "./premiere-plan-evidence";
import ScheduleHistory from "./schedule-history";
import StyleEvidenceLink, { type ReviewedFeature } from "./style-evidence-link";

type Details = {
  seasonNumber?: number;
  partNumber?: number;
  staffCredits?: Credit[];
  hasCharacterCredits?: boolean;
  fieldSources?: { field: string; mode: string; revision: number; provider: string; observedAt?: string }[];
  externalIds?: { provider: string; externalId: string }[];
  curatedFeatures?: ReviewedFeature[];
  curatedFeaturesTruncated?: boolean;
  anime: { id: string; title: string; status?: string; mediaType?: string; nativeTitle?: string; synopsis?: string; season?: string; releaseYear?: number; episodeCount?: number; episodeCountKnown: boolean };
  provider?: string; observedAt?: string; genres: string[]; tags: string[]; themes?: string[]; demographics?: string[]; studios: string[]; synonyms: string[];
  relations: { animeId: string; type: string; title?: string; mediaType?: string; status?: string }[];
  premierePlan?: PremierePlan;
  confirmedEpisodeDates?: { number: number; date: string; reference: string; provider?: string }[];
  episodes: { provider?: string; number: number; track: string; scheduledAt?: string; releasedAt?: string; revision: number }[];
};
export default function CatalogDetails({ client, id, title, onError, assistedAnalysis, onOpenReleaseSettings }: {
  client: ApiClient; id: string; title: string; assistedAnalysis?: boolean; onError?: (error: unknown) => void;
  onOpenReleaseSettings?: (target: { animeId: string; title: string }) => void;
}) {
  const [open, setOpen] = useState(false);
  const [requestedId, setRequestedId] = useState(id);
  const [details, setDetails] = useState<Details | null>(null);
  const [spoilers, setSpoilers] = useState(false);
  const [limit, setLimit] = useState(20);
  const [dateLimit, setDateLimit] = useState(20);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const alive = useRef(true);
  const revision = useRef(0);
  useEffect(() => { alive.current = true; return () => { alive.current = false; revision.current++; }; }, []);
  async function load(nextId = id) {
    const current = ++revision.current;
    setRequestedId(nextId);
    setOpen(true); setBusy(true); setError(""); setDetails(null); setSpoilers(false); setLimit(20); setDateLimit(20);
    try {
      const next = await client.request<Details>("/anime/" + nextId + "/details");
      if (alive.current && current === revision.current) setDetails(next);
    } catch (err) {
      if (alive.current && current === revision.current) { setError("Could not load catalog details. Try again."); onError?.(err); }
    } finally { if (alive.current && current === revision.current) setBusy(false); }
  }
  const categorized = new Set([...(details?.themes ?? []), ...(details?.demographics ?? [])].map(value => value.toLowerCase()));
  const otherTags = details?.tags.filter(value => !categorized.has(value.toLowerCase())) ?? [];
  const countCitation = details && reviewedEpisodeTotalCitation(details, requestedId);
  const regionLabel = details
    ? "Catalog details " + details.anime.title
    : requestedId === id ? "Catalog details " + title : "Linked catalog details for " + title;
  return <section aria-label={open ? regionLabel : undefined}
    className={open ? "mt-3 rounded-xl border border-white/10 p-3 text-sm" : "mt-3 text-sm"}>
    <button type="button" aria-expanded={open} aria-label={open ? undefined : "View catalog details " + title}
      onClick={() => {
        if (open) { revision.current++; setOpen(false); setBusy(false); }
        else void load();
      }} className="text-xs text-violet-200 underline">
      {open ? "Close catalog details" : "View catalog details"}
    </button>
    {open && <>
        {requestedId !== id && <button type="button" disabled={busy} onClick={() => void load(id)}
          className="ml-3 text-xs underline disabled:opacity-50">Back to {title}</button>}
        {busy && <p role="status" className="mt-2 text-xs text-slate-400">Loading catalog details…</p>}
        {error && <div role="alert" className="mt-2 text-xs text-rose-200">{error} <button onClick={() => void load(requestedId)} className="underline">Retry catalog details</button></div>}
        {details && <div className="mt-3 space-y-2">
          <h4 className="font-semibold">{details.anime.title}</h4>
          {onOpenReleaseSettings && <button type="button" disabled={busy}
            aria-label={"Open catalog release settings for " + details.anime.title}
            onClick={() => onOpenReleaseSettings({ animeId: details.anime.id, title: details.anime.title })}
            className="text-xs text-violet-200 underline disabled:opacity-50">Release settings</button>}
          {details.anime.id.toLowerCase() !== requestedId.toLowerCase() && (
            <p className="text-xs text-slate-400">This link points to a merged title. Showing the current catalog record.</p>
          )}
          {details.anime.nativeTitle && <p className="text-slate-400">{details.anime.nativeTitle}</p>}
          <p className="text-xs text-slate-400">{details.anime.mediaType ? details.anime.mediaType + " · " : ""}{details.anime.season} {details.anime.releaseYear}
            {details.anime.episodeCountKnown
              ? ` · ${details.anime.episodeCount ?? 0} episodes`
              : details.anime.mediaType === "MOVIE" ? " · No episode total is recorded for this film." : " · Episode total unknown"}
          </p>
          {countCitation && <p className="text-xs text-slate-400">
            <a href={countCitation.href} target="_blank" rel="noopener noreferrer" className="underline">
              Episode total source: {countCitation.label}
            </a>
          </p>}
          {countCitation?.numberingNote && <p className="text-xs text-slate-400">{countCitation.numberingNote}</p>}
          {details.seasonNumber !== undefined && (
            <p className="text-xs text-slate-300">
              Season {details.seasonNumber}{details.partNumber !== undefined && " · Part " + details.partNumber}
            </p>
          )}
          {details.premierePlan && <PremierePlanEvidence plan={details.premierePlan} />}
          {details.anime.status === "ANNOUNCED" && !details.premierePlan && (
            <p className="text-xs text-slate-400">Announced · Premiere date unknown</p>
          )}
          <p className="text-xs">Genres: {details.genres.join(", ") || "Not available"}</p>
          <p className="text-xs">Demographics: {details.demographics?.join(", ") || "Not available"}</p>
          <p className="text-xs">Studios: {details.studios.join(", ") || "Not available"}</p>
          {!!details.curatedFeatures?.length && <section aria-label="Reviewed styles and traits" className="space-y-1">
            <h5 className="text-xs font-semibold">Reviewed styles and traits</h5>
            <ul className="flex flex-wrap gap-2">
              {details.curatedFeatures.map(feature => <li key={feature.key} className="inline-flex items-center gap-2 rounded-full bg-white/10 px-2 py-1 text-xs">{feature.name}<StyleEvidenceLink feature={feature} /></li>)}
            </ul>
            {details.curatedFeaturesTruncated && <p className="text-xs text-slate-400">Showing the 20 strongest reviewed traits.</p>}
            <p className="text-xs text-slate-400">Review coverage varies. An unlisted trait may not have been reviewed.</p>
          </section>}
          {!!details.synonyms.length && <p className="text-xs text-slate-400">Also known as: {details.synonyms.join(", ")}</p>}
          <p className="text-xs text-slate-500">{details.provider ? `Source: ${details.provider}` : "No primary provider metadata"}{details.observedAt ? ` · Observed ${new Date(details.observedAt).toLocaleString()}` : ""}</p>
          {(details.provider === "tvmaze" || details.episodes.some(episode => episode.provider === "tvmaze") || details.fieldSources?.some(source => source.provider === "tvmaze")) && <p className="text-xs text-slate-400"><ProviderCredit provider="tvmaze" /></p>}
          {!!details.fieldSources?.length && <ul aria-label="Field sources" className="text-xs text-slate-400">
            {details.fieldSources.map(source => <li key={source.field}>
              {({releaseYear:"Release year",season:"Airing quarter",mediaType:"Format",episodeCount:"Episode total"} as Record<string,string>)[source.field] ?? source.field}: {source.provider || "Primary source"}{source.observedAt ? ` · Observed ${new Date(source.observedAt).toLocaleString()}` : ""}
            </li>)}
          </ul>}
          {!!details.externalIds?.length && <p className="text-xs text-slate-400">Provider IDs: {details.externalIds.map(identity => identity.provider + ": " + identity.externalId).join(" · ")}</p>}
          <button onClick={() => setSpoilers(!spoilers)} className="text-xs text-amber-200 underline">{spoilers ? "Hide synopsis, themes and tags" : "Show synopsis, themes and tags (may contain spoilers)"}</button>
          {spoilers && <div><p className="text-xs text-slate-300">{details.anime.synopsis || "No synopsis available."}</p><p className="mt-2 text-xs text-slate-400">Themes: {details.themes?.join(", ") || "Not available"}</p><p className="mt-2 text-xs text-slate-400">Tags: {otherTags.join(", ") || "Not available"}</p></div>}
          {!!details.staffCredits?.length && <section aria-label="Staff credits" className="pt-2">
            <h5 className="text-xs font-semibold">Staff credits</h5>
            <CreditList items={details.staffCredits} />
          </section>}
          {details.hasCharacterCredits && <CharacterCredits key={"characters:" + details.anime.id} client={client} animeId={details.anime.id} />}
          {!!details.relations.length && <div className="flex flex-wrap gap-3">
            {details.relations.map(relation => <button key={relation.type + relation.animeId} disabled={busy} onClick={() => void load(relation.animeId)} className="text-xs text-violet-200 underline">View {relation.type.toLowerCase().replaceAll("_", " ")}{relation.title ? `: ${relation.title}` : " details"}{relation.mediaType ? ` · ${relation.mediaType}` : ""}{relation.status ? ` · ${relation.status}` : ""}</button>)}
          </div>}
          <CatalogAnalysis key={"analysis:" + details.anime.id} client={client} animeID={details.anime.id} assistedAvailable={assistedAnalysis} />
          <CatalogContinuity key={details.anime.id} client={client} id={details.anime.id} title={details.anime.title} onSelect={nextId => void load(nextId)} onError={onError} />
          {!!details.confirmedEpisodeDates?.length && <section aria-label="Confirmed episode dates" className="space-y-2">
            <h5 className="pt-2 text-xs font-semibold">Confirmed episode dates</h5>
            <ul className="space-y-2">
              {details.confirmedEpisodeDates.slice(0, dateLimit).map(item => <li key={item.number} className="text-xs text-slate-400">
                Episode {item.number} · <time dateTime={item.date}>{item.date}</time> · Time and track unknown
                {item.provider && <> · Secondary source: {item.provider === "tvmaze" ? <ProviderCredit provider="tvmaze" /> : item.provider}</>}
                {item.reference.startsWith("https://") && <> · <a className="underline" href={item.reference} target="_blank" rel="noreferrer">Release source</a></>}
              </li>)}
            </ul>
            {details.confirmedEpisodeDates.length > dateLimit && <button onClick={() => setDateLimit(dateLimit + 20)} className="text-xs underline">Show more episode dates</button>}
          </section>}
          <h5 className="pt-2 text-xs font-semibold">Episode schedule</h5>
          {!details.episodes.length && <p className="text-xs text-slate-400">No episode schedule is available.</p>}
          <ul className="space-y-2">
            {details.episodes.slice(0, limit).map(episode => <li key={episode.number + episode.track} className="text-xs text-slate-400">
              Episode {episode.number} · {episode.track} · {episode.releasedAt ? `Confirmed ${new Date(episode.releasedAt).toLocaleString()}` : episode.scheduledAt ? `Scheduled ${new Date(episode.scheduledAt).toLocaleString()}` : "Time unknown"} · Revision {episode.revision}{episode.provider ? ` · Source: ${episode.provider}` : ""}
              {episode.revision > 1 && <ScheduleHistory key={episode.revision} client={client} animeID={details.anime.id}
                number={episode.number} track={episode.track} revision={episode.revision} />}
            </li>)}
          </ul>
          {details.episodes.length > limit && <button onClick={() => setLimit(limit + 20)} className="text-xs underline">Show more episode schedules</button>}
          <p className="text-xs text-slate-500">Scheduled dates can change. A scheduled date alone does not confirm availability.</p>
        </div>}
    </>}
  </section>;
}
