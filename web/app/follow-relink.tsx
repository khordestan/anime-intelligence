import { useEffect, useRef, useState, type FormEvent } from "react";
import type { ApiClient } from "../lib/api";

type Candidate = { id: string; title: string; releaseYear?: number; mediaType?: string };

export default function FollowRelink({ client, animeId, title, track, scope, scheduleNotices, disabled, onSave, onError }: {
  client: ApiClient;
  animeId: string;
  title: string;
  track: string;
  scope: "ANIME" | "FRANCHISE";
  scheduleNotices: boolean;
  disabled: boolean;
  onSave: (targetAnimeId: string) => Promise<void>;
  onError: (error: unknown) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<Candidate[] | null>(null);
  const [selected, setSelected] = useState<Candidate | null>(null);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState(false);
  const searchRequest = useRef<AbortController | null>(null);
  useEffect(() => () => searchRequest.current?.abort(), []);

  function close() {
    setOpen(false);
    setQuery("");
    setResults(null);
    setSelected(null);
    setSearchError(false);
  }

  async function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disabled || searchRequest.current || !query.trim()) return;
    const request = new AbortController();
    searchRequest.current = request;
    setSearching(true);
    setSearchError(false);
    setResults(null);
    setSelected(null);
    try {
      const params = new URLSearchParams({ q: query.trim(), limit: "8" });
      const response = await client.request<{ items: Candidate[] }>("/anime?" + params, { signal: request.signal });
      if (!request.signal.aborted) setResults(response.items.filter(item => item.id !== animeId));
    } catch (error) {
      if (!request.signal.aborted) {
        setSearchError(true);
        onError(error);
      }
    } finally {
      if (!request.signal.aborted) {
        searchRequest.current = null;
        setSearching(false);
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
          }} disabled={disabled || searching} maxLength={120} className="rounded-lg border border-white/10 bg-slate-900 p-2" />
        </label>
        <button type="submit" disabled={disabled || searching || !query.trim()} className="p-2 text-violet-200 underline disabled:opacity-50">
          {searching ? "Searching…" : "Search catalog"}
        </button>
      </form>
      {searchError && <p role="alert">Could not search the catalog. Try again.</p>}
      {results?.length === 0 && <p role="status">No other matching titles.</p>}
      {results && results.length > 0 && (
        <ul aria-label="Matching titles" className="space-y-2">
          {results.map(item => (
            <li key={item.id}>
              <button type="button" aria-pressed={selected?.id === item.id} disabled={disabled} onClick={() => setSelected(item)}
                className="rounded-lg border border-white/10 p-2 text-left aria-pressed:border-violet-300 disabled:opacity-50">
                {item.title}{item.releaseYear ? ` (${item.releaseYear})` : ""}{item.mediaType ? ` · ${item.mediaType}` : ""}
              </button>
            </li>
          ))}
        </ul>
      )}
      {selected && (
        <div className="space-y-2">
          <p>Move the follow from <strong>{title}</strong> to <strong>{selected.title}</strong>.</p>
          <p>Keep {scope === "FRANCHISE" ? "all linked seasons" : "this season"}, {track === "ALL" ? "all tracks" : track}, and schedule notices {scheduleNotices ? "on" : "off"}. New alert eligibility starts when you move the follow.</p>
          <button type="button" disabled={disabled} onClick={() => void onSave(selected.id)}
            className="text-violet-200 underline disabled:opacity-50">Move follow</button>
        </div>
      )}
      <button type="button" disabled={disabled || searching} onClick={close} className="text-slate-300 underline disabled:opacity-50">Cancel correction</button>
    </section>
  );
}
