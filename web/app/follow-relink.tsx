import { useEffect, useRef, useState, type FormEvent } from "react";
import type { ApiClient } from "../lib/api";

type Candidate = { id: string; title: string; releaseYear?: number; mediaType?: string };

export default function FollowRelink({ client, animeId, title, track, scope, scheduleNotices, disabled, lookupDestination, onSave, onError }: {
  client: ApiClient;
  animeId: string;
  title: string;
  track: string;
  scope: "ANIME" | "FRANCHISE";
  scheduleNotices: boolean;
  disabled: boolean;
  lookupDestination: (targetAnimeId: string, signal: AbortSignal) => Promise<{
    track: string; scope?: "ANIME" | "FRANCHISE"; scheduleNotices?: boolean; createdAt: string;
  } | null>;
  onSave: (targetAnimeId: string, keepDestinationCreatedAt?: string) => Promise<void>;
  onError: (error: unknown) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<Candidate[] | null>(null);
  const [selected, setSelected] = useState<{ candidate: Candidate; keepDestinationCreatedAt?: string } | null>(null);
  const [searching, setSearching] = useState(false);
  const [checking, setChecking] = useState(false);
  const [errorMessage, setErrorMessage] = useState("");
  const pendingRequest = useRef<AbortController | null>(null);
  useEffect(() => () => pendingRequest.current?.abort(), []);

  function close() {
    setOpen(false);
    setQuery("");
    setResults(null);
    setSelected(null);
    setErrorMessage("");
  }

  async function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disabled || pendingRequest.current || !query.trim()) return;
    const request = new AbortController();
    pendingRequest.current = request;
    setSearching(true);
    setErrorMessage("");
    setResults(null);
    setSelected(null);
    try {
      const params = new URLSearchParams({ q: query.trim(), limit: "8" });
      const response = await client.request<{ items: Candidate[] }>("/anime?" + params, { signal: request.signal });
      if (!request.signal.aborted) setResults(response.items.filter(item => item.id !== animeId));
    } catch (error) {
      if (!request.signal.aborted) {
        setErrorMessage("Could not search the catalog. Try again.");
        onError(error);
      }
    } finally {
      if (!request.signal.aborted) {
        pendingRequest.current = null;
        setSearching(false);
      }
    }
  }

  async function review(candidate: Candidate) {
    if (disabled || pendingRequest.current) return;
    const request = new AbortController();
    pendingRequest.current = request;
    setChecking(true);
    setSelected(null);
    setErrorMessage("");
    try {
      const destination = await lookupDestination(candidate.id, request.signal);
      if (request.signal.aborted) return;
      if (destination && (!destination.createdAt || destination.track !== track ||
        (destination.scope ?? "ANIME") !== scope || (destination.scheduleNotices ?? false) !== scheduleNotices)) {
        setErrorMessage("The destination already has a follow with different settings. Review its settings before moving this follow.");
        return;
      }
      setSelected({ candidate, keepDestinationCreatedAt: destination?.createdAt });
    } catch (error) {
      if (!request.signal.aborted) {
        setErrorMessage("Could not check the destination follow. Try again.");
        onError(error);
      }
    } finally {
      if (!request.signal.aborted) {
        pendingRequest.current = null;
        setChecking(false);
      }
    }
  }

  if (!open) return <button type="button" disabled={disabled} onClick={() => setOpen(true)}
    aria-label={"Correct release follow for " + title} className="text-xs text-violet-200 underline disabled:opacity-50">Correct follow</button>;

  return (
    <section aria-label={"Correct release follow for " + title} className="w-full space-y-3 border-t border-white/10 pt-3 text-xs">
      <form onSubmit={search} className="flex flex-wrap items-end gap-2">
        <label className="grid gap-1">
          Search for the correct title
          <input value={query} onChange={event => {
            setQuery(event.target.value);
            setSelected(null);
            setResults(null);
          }} disabled={disabled || searching || checking} maxLength={120} className="rounded-lg border border-white/10 bg-slate-900 p-2" />
        </label>
        <button type="submit" disabled={disabled || searching || checking || !query.trim()} className="p-2 text-violet-200 underline disabled:opacity-50">
          {searching ? "Searching…" : "Search catalog"}
        </button>
      </form>
      {errorMessage && <p role="alert">{errorMessage}</p>}
      {checking && <p role="status">Checking destination follow…</p>}
      {results?.length === 0 && <p role="status">No other matching titles.</p>}
      {results && results.length > 0 && (
        <ul aria-label="Matching titles" className="space-y-2">
          {results.map(item => (
            <li key={item.id}>
              <button type="button" aria-pressed={selected?.candidate.id === item.id} disabled={disabled || searching || checking} onClick={() => void review(item)}
                className="rounded-lg border border-white/10 p-2 text-left aria-pressed:border-violet-300 disabled:opacity-50">
                {item.title}{item.releaseYear ? ` (${item.releaseYear})` : ""}{item.mediaType ? ` · ${item.mediaType}` : ""}
              </button>
            </li>
          ))}
        </ul>
      )}
      {selected && (
        <div className="space-y-2">
          {selected.keepDestinationCreatedAt
            ? <p>Keep the existing follow for <strong>{selected.candidate.title}</strong> and remove the follow for <strong>{title}</strong>.</p>
            : <p>Move the follow from <strong>{title}</strong> to <strong>{selected.candidate.title}</strong>.</p>}
          <p>Keep {scope === "FRANCHISE" ? "all linked seasons" : "this season"}, {track === "ALL" ? "all tracks" : track}, and schedule notices {scheduleNotices ? "on" : "off"}.
            {selected.keepDestinationCreatedAt ? " The destination keeps its current notification eligibility." : " New alert eligibility starts when you move the follow."}</p>
          <button type="button" disabled={disabled} onClick={() => void onSave(selected.candidate.id, selected.keepDestinationCreatedAt)}
            className="text-violet-200 underline disabled:opacity-50">{selected.keepDestinationCreatedAt ? "Keep destination follow" : "Move follow"}</button>
        </div>
      )}
      <button type="button" disabled={disabled || searching || checking} onClick={close} className="text-slate-300 underline disabled:opacity-50">Cancel correction</button>
    </section>
  );
}
