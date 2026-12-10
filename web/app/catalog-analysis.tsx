"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiClient } from "../lib/api";
import { suggestReleaseEpisode, suggestReleaseTrack } from "../lib/release-scope";
import ProviderCredit from "./provider-credit";
import PremierePlanEvidence, { type PremierePlan } from "./premiere-plan-evidence";
import StyleEvidenceLink, { type ReviewedFeature } from "./style-evidence-link";

type ComparisonTitle = { id: string; title: string; releaseYear?: number };
type ContinuityFact = { animeId: string; title: string; relation: "PREQUEL" | "SEQUEL"; providers: string[] | null };
type RequestedFeature = { key: string; name: string };
type Fact = { field: string; values: string[]; episodeCountContext?: "film"; editionScopeMismatch?: boolean; provider?: string; observedAt?: string; truncated?: boolean; premierePlan?: PremierePlan; confirmedEpisodeDates?: { number: number; date: string; reference: string; provider?: string }[]; episodeFacts?: { number: number; track: string; time: string; provider?: string }[]; continuityFacts?: ContinuityFact[]; staffCredits?: { name: string; role: string }[]; installment?: { seasonNumber: number; partNumber?: number }; curatedFeatures?: ReviewedFeature[]; requestedCuratedFeatures?: RequestedFeature[] };
type Comparison = { field: "episodeCount" | "releaseYear"; difference: number; animeIds: [string, string] };
type ReleaseScope = { episodeNumber?: number; track?: string };
type AnalysisRequest = { body: string; releaseScope?: ReleaseScope };
type AnalysisMode = "catalog" | "assisted" | "retry";
type Analysis = { model?: string; comparisons?: Comparison[]; sharedEvidence?: { field: "genres" | "studios"; values: string[] }[]; topicMatched: boolean; items: { animeId: string; title: string; evidence: Fact[] }[] };

const labels: Record<string, string> = {
  mediaType: "Format",
  releaseYear: "Release year",
  episodeCount: "Episode count",
  status: "Status",
  genres: "Genres",
  studios: "Studios",
  nativeTitle: "Native title",
  season: "Release quarter",
  demographics: "Demographics",
  staffCredits: "Reviewed staff credits",
  curatedFeatures: "Curated features",
  installment: "Sourced installment",
  confirmedReleases: "Confirmed releases",
  finalEpisodeDate: "Recorded final episode date",
  upcomingSchedule: "Upcoming schedule (unconfirmed)",
  continuity: "Direct continuity",
};

function explainComparison({ field, difference, animeIds }: Comparison, items: Analysis["items"]) {
  const title = (id: string) => items.find(item => item.animeId === id)?.title;
  const first = title(animeIds[0]), second = title(animeIds[1]);
  if (!first || !second) return null;
  if (difference === 0) return first + " and " + second + (field === "episodeCount" ? " have the same episode count." : " have the same catalog release year.");
  const amount = Math.abs(difference);
  if (field === "episodeCount") {
    return first + " has " + amount + (difference > 0 ? " more" : " fewer") + (amount === 1 ? " episode" : " episodes") + " than " + second + ".";
  }
  return first + " has a catalog release year " + amount + (amount === 1 ? " year" : " years") + (difference < 0 ? " earlier" : " later") + " than " + second + ".";
}

export default function CatalogAnalysis({ client, animeID, assistedAvailable }: { client: ApiClient; animeID: string; assistedAvailable?: boolean }) {
  const [question, setQuestion] = useState("");
  const [topic, setTopic] = useState("");
  const [episodeNumber, setEpisodeNumber] = useState("");
  const [track, setTrack] = useState("");
  const [comparisonQuery, setComparisonQuery] = useState("");
  const [candidates, setCandidates] = useState<ComparisonTitle[] | null>(null);
  const [comparison, setComparison] = useState<ComparisonTitle | null>(null);
  const [searchBusy, setSearchBusy] = useState(false);
  const [searchFailed, setSearchFailed] = useState(false);
  const [assisted, setAssisted] = useState(false);
  const [result, setResult] = useState<(Analysis & { requestedReleaseScope?: ReleaseScope; retriedWithoutAI?: boolean }) | null>(null);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [failedAssisted, setFailedAssisted] = useState<AnalysisRequest | null>(null);
  const releaseDetails = useRef<HTMLDetailsElement>(null);
  const episodeInput = useRef<HTMLInputElement>(null);
  const trackInput = useRef<HTMLSelectElement>(null);
  const revision = useRef(0);
  useEffect(() => () => { revision.current++; }, []);

  async function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const query = comparisonQuery.trim();
    if (!query || busy || searchBusy) return;
    const current = ++revision.current;
    setSearchBusy(true);
    setSearchFailed(false);
    try {
      const params = new URLSearchParams({ q: query, limit: "8" });
      const page = await client.request<{ items: ComparisonTitle[] }>("/anime?" + params);
      if (current === revision.current) setCandidates(page.items.filter(item => item.id !== animeID));
    } catch {
      if (current === revision.current) setSearchFailed(true);
    } finally {
      if (current === revision.current) setSearchBusy(false);
    }
  }

  const releaseTopic = !topic || topic === "confirmedReleases" || topic === "upcomingSchedule";
  const suggestScopes = !topic && !comparison;
  const suggestedEpisode = suggestScopes && !episodeNumber ? suggestReleaseEpisode(question) : undefined;
  const suggestedTrack = suggestScopes && !track ? suggestReleaseTrack(question) : undefined;

  async function loadEvidence(request: AnalysisRequest, mode: AnalysisMode) {
    if (busy || searchBusy) return;
    const current = ++revision.current;
    setBusy(true);
    setResult(null);
    setFailed(false);
    setFailedAssisted(null);
    try {
      const response = await client.request<Analysis>(mode === "assisted" ? "/analysis/catalog/assisted" : "/analysis/catalog", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: request.body,
      });
      if (current === revision.current) {
        setResult({ ...response, requestedReleaseScope: request.releaseScope, retriedWithoutAI: mode === "retry" });
      }
    } catch {
      if (current === revision.current) {
        if (mode === "assisted") setFailedAssisted(request);
        else setFailed(true);
      }
    } finally {
      if (current === revision.current) setBusy(false);
    }
  }

  async function ask(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || searchBusy || (!topic && !question.trim())) return;
    const releaseScope: ReleaseScope | undefined = episodeNumber || track ? {
      episodeNumber: episodeNumber ? Number(episodeNumber) : undefined,
      track: track || undefined,
    } : undefined;
    const body = JSON.stringify({
      ...(topic ? { topics: [topic] } : { question: question.trim() }),
      animeIds: comparison ? [animeID, comparison.id] : [animeID],
      releaseScope,
    });
    await loadEvidence({ body, releaseScope }, !topic && assistedAvailable && assisted ? "assisted" : "catalog");
  }

  return (
    <details className="rounded-lg border border-white/10 p-3 text-xs">
      <summary className="cursor-pointer font-medium">Ask about catalog facts</summary>
      <details className="mt-3">
        <summary className="cursor-pointer underline">Compare with another title</summary>
        {comparison ? (
          <p className="mt-2">
            Comparing with {comparison.title}{" "}
            <button type="button" disabled={busy} className="underline"
              onClick={() => { setComparison(null); setResult(null); setFailedAssisted(null); }}>Remove comparison</button>
          </p>
        ) : (
          <>
            <form onSubmit={search} className="mt-2 flex items-end gap-2">
              <label className="grow">
                Find a comparison title
                <input value={comparisonQuery} maxLength={100} disabled={busy || searchBusy}
                  onChange={event => setComparisonQuery(event.target.value)}
                  className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" />
              </label>
              <button type="submit" disabled={busy || searchBusy || !comparisonQuery.trim()} className="px-2 py-2 underline">
                {searchBusy ? "Searching…" : "Search titles"}
              </button>
            </form>
            {searchFailed && <p role="status" className="mt-2">Could not search the catalog. Try again.</p>}
            {candidates !== null && candidates.length === 0 && <p className="mt-2">No other titles found.</p>}
            {candidates !== null && candidates.length > 0 && <ul className="mt-2 space-y-1">
              {candidates.map(item => <li key={item.id}>
                <button type="button" disabled={busy || searchBusy} className="underline"
                  onClick={() => { setComparison(item); setCandidates(null); setResult(null); setFailedAssisted(null); }}>
                  {item.title}{item.releaseYear ? " · " + item.releaseYear : ""}
                </button>
              </li>)}
            </ul>}
          </>
        )}
      </details>
      <form onSubmit={ask} className="mt-3 space-y-2">
        <label className="block">
          Evidence topic
          <select value={topic} disabled={busy} onChange={event => {
            const selected = event.target.value;
            setTopic(selected);
            setResult(null);
            setFailed(false);
            setFailedAssisted(null);
            if (selected) setAssisted(false);
            if (selected && selected !== "confirmedReleases" && selected !== "upcomingSchedule") {
              setEpisodeNumber("");
              setTrack("");
            }
          }} className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2">
            <option value="">Select topics from a question</option>
            {Object.entries(labels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </label>
        {!topic && <label className="block">
          {comparison ? "Question about these titles" : "Question about this title"}
          <input value={question} maxLength={400} onChange={event => { setQuestion(event.target.value); setFailedAssisted(null); }}
            placeholder="How many episodes?" disabled={busy}
            className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" />
        </label>}
        {suggestedEpisode !== undefined && <div className="space-y-1">
          <button type="button" disabled={busy || searchBusy} className="underline disabled:opacity-50" onClick={() => {
            setEpisodeNumber(String(suggestedEpisode));
            setFailedAssisted(null);
            if (releaseDetails.current) releaseDetails.current.open = true;
            episodeInput.current?.focus();
          }}>Use episode {suggestedEpisode} for release evidence</button>
          <p>Select this episode to see its release evidence.</p>
        </div>}
        {suggestedTrack !== undefined && <div className="space-y-1">
          <button type="button" disabled={busy || searchBusy} className="underline disabled:opacity-50" onClick={() => {
            setTrack(suggestedTrack);
            setResult(null);
            setFailedAssisted(null);
            if (releaseDetails.current) releaseDetails.current.open = true;
            trackInput.current?.focus();
          }}>Use {suggestedTrack} for release evidence</button>
          <p>Question text doesn’t set the track filter.</p>
        </div>}
        {releaseTopic && <details ref={releaseDetails}>
          <summary className="cursor-pointer underline">
            Narrow to release evidence{episodeNumber || track ? ` (${[episodeNumber && "episode " + episodeNumber, track].filter(Boolean).join(" · ")})` : ""}
          </summary>
          <div className="mt-2 flex flex-wrap gap-2">
            <label>
              Episode number
              <input ref={episodeInput} disabled={busy} type="number" min={1} max={100000} step={1} value={episodeNumber}
                onChange={event => { setEpisodeNumber(event.target.value); setFailedAssisted(null); }}
                className="mt-1 block rounded-lg border border-white/10 bg-slate-950 p-2" />
            </label>
            <label>
              Release track
              <select ref={trackInput} disabled={busy} value={track} onChange={event => { setTrack(event.target.value); setFailedAssisted(null); }}
                className="mt-1 block rounded-lg border border-white/10 bg-slate-950 p-2">
                <option value="">Any track</option>
                {["SUB", "DUB", "RAW", "UNKNOWN"].map(value => <option key={value} value={value}>{value}</option>)}
              </select>
            </label>
          </div>
        </details>}
        {!topic && assistedAvailable && <label className="block">
          <input type="checkbox" checked={assisted} disabled={busy}
            onChange={event => { setAssisted(event.target.checked); setFailedAssisted(null); }} className="mr-2" />
          Let OpenAI select topics using your question
        </label>}
        <button type="submit" disabled={busy || searchBusy || (!topic && !question.trim())} className="underline disabled:opacity-50">
          {busy ? "Looking up facts…" : "Show evidence"}
        </button>
      </form>
      {failedAssisted && <div className="mt-2 text-rose-200">
        <p role="status">AI topic selection didn’t return an answer.</p>
        <button type="button" className="underline" disabled={busy || searchBusy}
          onClick={() => { void loadEvidence(failedAssisted, "retry"); }}>Retry without AI</button>
      </div>}
      {failed && <p role="status" className="mt-2 text-rose-200">Could not load catalog evidence. Try again.</p>}
      {result && (
        <section aria-label="Catalog evidence" className="mt-3">
          {result.requestedReleaseScope && <p className="mb-2">
            Release evidence for {result.requestedReleaseScope.episodeNumber ? "episode " + result.requestedReleaseScope.episodeNumber : "all episodes"}
            {" · "}{result.requestedReleaseScope.track ?? "Any track"}
          </p>}
          {result.retriedWithoutAI
            ? <p className="mb-2">Retried without AI</p>
            : result.model && <p className="mb-2">Topics selected by {result.model}</p>}
          {!result.topicMatched && <p className="mb-2">That topic is unavailable. Here are the supported catalog facts.</p>}
          {!!result.comparisons?.length && <ul className="mb-3 space-y-1">
            {result.comparisons.map(comparison => <li key={comparison.field}>{explainComparison(comparison, result.items)}</li>)}
          </ul>}
          {!!result.sharedEvidence?.length && <dl className="mb-3 space-y-1">
            {result.sharedEvidence.map(({ field, values }) => (
              <div key={field}>
                <dt className="font-medium">{field === "genres" ? "Shared genres" : "Shared studios"}</dt>
                <dd>{values.join(", ")}</dd>
              </div>
            ))}
          </dl>}
          <div className={result.items.length > 1 ? "grid gap-3 sm:grid-cols-2" : undefined}>
            {result.items.map(item => (
              <div key={item.animeId}>
                {result.items.length > 1 && <h5 className="mb-2 font-semibold">{item.title}</h5>}
                <dl className="space-y-2">
                  {item.evidence.map(fact => (
                    <div key={fact.field}>
                      <dt className="font-medium">{labels[fact.field]}</dt>
                      <dd>
                        {fact.premierePlan && <PremierePlanEvidence plan={fact.premierePlan} />}
                        {fact.episodeFacts?.length || fact.confirmedEpisodeDates?.length ? (
                          <ul className="space-y-1">
                            {fact.episodeFacts?.map(episode => (
                              <li key={episode.number + ":" + episode.track}>
                                Episode {episode.number} · {episode.track} · <time dateTime={episode.time}>{new Date(episode.time).toLocaleString()}</time>
                                {episode.provider && <> · {episode.provider === "tvmaze" ? <ProviderCredit provider="tvmaze" /> : "Source: " + episode.provider}</>}
                              </li>
                            ))}
                            {fact.confirmedEpisodeDates?.map(item => (
                              <li key={item.number + ":date"}>
                                Episode {item.number} · <time dateTime={item.date}>{item.date}</time> · Time and track unknown
                                {item.provider && <> · Secondary source: {item.provider === "tvmaze" ? <ProviderCredit provider="tvmaze" /> : item.provider}</>}
                                {item.reference.startsWith("https://") && <> · <a className="underline" href={item.reference} target="_blank" rel="noreferrer">Release source</a></>}
                              </li>
                            ))}
                          </ul>
                        ) : fact.continuityFacts?.length ? (
                          <ul className="space-y-1">
                            {fact.continuityFacts.map(link => (
                              <li key={link.relation + link.animeId}>
                                {link.relation === "PREQUEL" ? "Prequel" : "Sequel"} · {link.title}
                                {link.providers?.map(provider => <span key={provider}> · {provider === "tvmaze" ? <ProviderCredit provider="tvmaze" /> : "Source: " + provider}</span>)}
                              </li>
                            ))}
                          </ul>
                        ) : fact.requestedCuratedFeatures?.length ? (
                          <ul className="space-y-1">
                            {fact.requestedCuratedFeatures.map(requested => {
                              const review = fact.curatedFeatures?.find(feature => feature.key === requested.key);
                              return (
                                <li key={requested.key}>
                                  {requested.name} · {review ? <>Reviewed · <CuratorObservation feature={review} /></> : "No positive review shown (unknown)"}
                                </li>
                              );
                            })}
                          </ul>
                        ) : fact.curatedFeatures?.length ? (
                          <ul className="space-y-1">
                            {fact.curatedFeatures.map(feature => (
                              <li key={feature.key}>
                                {feature.name} · <CuratorObservation feature={feature} />
                              </li>
                            ))}
                          </ul>
                        ) : fact.installment ? (
                          <>Season {fact.installment.seasonNumber}{fact.installment.partNumber != null && <> · Part {fact.installment.partNumber}</>}</>
                        ) : fact.staffCredits?.length ? (
                          <ul className="space-y-1">
                            {fact.staffCredits.map(credit => (
                              <li key={JSON.stringify([credit.name, credit.role])}>{credit.name} · {credit.role}</li>
                            ))}
                          </ul>
                        ) : fact.editionScopeMismatch ? "Unknown for this selection. Choose the exact season or part."
                          : fact.values.join(", ") || (fact.field === "episodeCount" && fact.episodeCountContext === "film"
                          ? "No episode total is recorded for this film."
                          : fact.premierePlan ? null : "Unknown")}
                        {fact.truncated && <span> · {fact.field === "continuity" ? "Continuity evidence is limited" : fact.field === "curatedFeatures" ? "Curated evidence is limited" : "More values in catalog details"}</span>}
                      </dd>
                      {fact.provider && <dd className="text-slate-400">
                        Source: {fact.provider}{fact.observedAt && " · Observed " + new Date(fact.observedAt).toLocaleString()}
                      </dd>}
                    </div>
                  ))}
                </dl>
              </div>
            ))}
          </div>
        </section>
      )}
    </details>
  );
}


function CuratorObservation({ feature }: { feature: ReviewedFeature }) {
  return <>{Math.round(feature.confidence * 10000) / 100}% curator confidence
    {" · Observed "}<time dateTime={feature.observedAt}>{new Date(feature.observedAt).toLocaleDateString()}</time>
    <span className="ms-2"><StyleEvidenceLink feature={feature} /></span>
  </>;
}
