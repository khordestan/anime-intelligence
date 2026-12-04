import { useEffect, useRef, useState, type FormEvent } from "react";
import type { ApiClient } from "../lib/api";

export type RecommendationTarget = { id: string; title: string; releaseYear?: number; mediaType?: string };

export default function RecommendationTitleRelink({ client, source, title, direction, savedReactions, disabled, onSave, onError }: {
  client: ApiClient;
  source: string;
  title: string;
  direction?: number;
  savedReactions?: { animeId: string; direction: number; updatedAt?: string }[];
  disabled: boolean;
  onSave: (target: RecommendationTarget, retainedReaction?: { updatedAt: string; direction: number }) => void;
  onError: (error: unknown) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<RecommendationTarget[] | null>(null);
  const [selected, setSelected] = useState<RecommendationTarget | null>(null);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState(false);
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);

  async function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disabled || request.current || !query.trim()) return;
    const controller = new AbortController();
    request.current = controller;
    setSearching(true);
    setSearchError(false);
    setResults(null);
    setSelected(null);
    try {
      const params = new URLSearchParams({ q: query.trim(), limit: "8" });
      const page = await client.request<{ items: RecommendationTarget[] }>("/anime?" + params, { signal: controller.signal });
      if (!controller.signal.aborted) setResults(page.items.filter(item => item.id !== source));
    } catch (error) {
      if (!controller.signal.aborted) {
        setSearchError(true);
        onError(error);
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setSearching(false);
      }
    }
  }

  const existingReaction = savedReactions?.find(item => item.animeId === selected?.id);
  const retainedReaction = existingReaction?.updatedAt
    ? { updatedAt: existingReaction.updatedAt, direction: existingReaction.direction } : undefined;
  const label = direction === undefined ? "Correct hidden title for " + title : "Correct feedback title for " + title;
  if (!open) return <button type="button" disabled={disabled} aria-label={label}
    className="ml-2 text-xs underline" onClick={() => setOpen(true)}>Correct title</button>;

  return <section aria-label={label} className="my-2 space-y-2 rounded-lg border border-white/10 p-3 text-xs">
    <form onSubmit={search} className="flex flex-wrap items-end gap-2">
      <label className="grid gap-1">Find the intended title
        <input maxLength={120} value={query} disabled={disabled || searching}
          onChange={event => { setQuery(event.target.value); setSelected(null); setResults(null); }}
          className="rounded-lg border border-white/10 bg-slate-900 p-2" />
      </label>
      <button type="submit" disabled={disabled || searching || !query.trim()} className="underline">Search titles</button>
    </form>
    {searchError && <p role="alert">Could not search the catalog. Try again.</p>}
    {results?.length === 0 && <p>No other matching titles.</p>}
    {results && results.length > 0 && <ul className="space-y-1">
      {results.map(item => <li key={item.id}>
        <button type="button" aria-pressed={item.id === selected?.id} disabled={disabled} className="underline"
          onClick={() => setSelected(item)}>
          {item.title}{item.releaseYear ? " · " + item.releaseYear : ""}{item.mediaType ? " · " + item.mediaType : ""}
        </button>
      </li>)}
    </ul>}
    {selected && <div className="space-y-2">
      {direction === undefined
        ? <p>Restore <strong>{title}</strong> and hide <strong>{selected.title}</strong>.</p>
        : retainedReaction
          ? retainedReaction.direction === direction
            ? <p>Remove the duplicate reaction from <strong>{title}</strong> and keep the matching reaction on <strong>{selected.title}</strong>.</p>
            : <p>Remove {direction > 0 ? "More like this" : "Less like this"} from <strong>{title}</strong> and keep {retainedReaction.direction > 0 ? "More like this" : "Less like this"} on <strong>{selected.title}</strong>.</p>
          : existingReaction
            ? <p>{selected.title} already has saved feedback. Review that reaction before correcting this title.</p>
            : <p>Move {direction > 0 ? "More like this" : "Less like this"} from <strong>{title}</strong> to <strong>{selected.title}</strong>.</p>}
      <button type="button" disabled={disabled || (!!existingReaction && !retainedReaction)} onClick={() => onSave(selected, retainedReaction)} className="text-violet-200 underline">{direction === undefined ? "Move hidden preference" : retainedReaction ? "Keep destination feedback" : "Move feedback"}</button>
    </div>}
    <button type="button" disabled={disabled || searching} className="underline" onClick={() => {
      setOpen(false); setQuery(""); setSelected(null); setResults(null); setSearchError(false);
    }}>Cancel correction</button>
  </section>;
}
