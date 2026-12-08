"use client";

import { useEffect, useState } from "react";
import { ApiClient } from "../lib/api";
import CatalogLabels from "./catalog-labels";

export type CatalogFilterValues = {
  confirmedRelease: string;
  confirmedTrack: string;
  seasonNumber: string;
  partNumber: string;
  metadataProvider: string;
  minYear: string; maxYear: string;
  sort: string;
  minEpisodes: string; maxEpisodes: string;
  mediaType: string; status: string; releaseYear: string; season: string;
  genre: string; theme: string; demographic: string; studio: string; staff: string; character: string; style: string;
};
export const emptyCatalogFilters: CatalogFilterValues = {
  confirmedRelease:"", confirmedTrack:"", seasonNumber:"", partNumber:"", metadataProvider:"", minYear:"", maxYear:"", sort:"", minEpisodes:"", maxEpisodes:"", mediaType: "", status: "", releaseYear: "", season: "", genre: "", theme: "", demographic: "", studio: "", staff: "", character: "", style: "",
};
export default function CatalogFilters({ client, values, onApply }: {
  client: ApiClient; values: CatalogFilterValues; onApply: (values: CatalogFilterValues) => void;
}) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(values);
  const [error, setError] = useState("");
  const [labelGeneration,setLabelGeneration]=useState(0);
  useEffect(() => { setDraft(values); setError(""); setLabelGeneration(current=>current+1); }, [values]);
  const applied = Object.values(values).filter(Boolean).length;
  function clear() { setLabelGeneration(current=>current+1); setDraft(emptyCatalogFilters); setError(""); onApply(emptyCatalogFilters); }
  return <div className="mt-3">
    <button aria-expanded={open} onClick={() => setOpen(!open)} className="text-sm text-violet-200 underline">{open ? "Hide catalog filters" : "Catalog filters"}{applied ? ` (${applied} applied)` : ""}</button>
    {open && <form aria-label="Catalog metadata filters" className="mt-3 space-y-3 rounded-xl border border-white/10 p-3" onSubmit={event => {
      event.preventDefault();
      const next = { ...draft, metadataProvider: draft.metadataProvider.trim(), genre: draft.genre.trim(), theme: draft.theme.trim(), demographic: draft.demographic.trim(), studio: draft.studio.trim(), staff: draft.staff.trim(), character: draft.character.trim(), style: draft.style.trim() };
      if (next.metadataProvider && !/^[a-zA-Z0-9_.-]{1,128}$/.test(next.metadataProvider)) {
        setError("Use an exact metadata provider key."); return;
      }
      if ([next.genre, next.theme, next.demographic, next.studio, next.staff, next.character, next.style].some(value => new TextEncoder().encode(value).length > 256)) { setError("Each label must be at most 256 UTF-8 bytes."); return; }
      if(next.minEpisodes!==""&&next.maxEpisodes!==""&&Number(next.minEpisodes)>Number(next.maxEpisodes)){setError("Minimum episodes must not exceed maximum episodes.");return;}
      if(next.minYear!==""&&next.maxYear!==""&&Number(next.minYear)>Number(next.maxYear)){setError("Earliest year must not exceed latest year.");return;}
      for (const key of ["seasonNumber", "partNumber"] as const) {
        if (next[key]) next[key] = String(Number(next[key]));
      }
      setError(""); onApply(next);
    }}>
      <p className="text-xs text-slate-400">Filters combine. Labels match whole values. Missing metadata or unreviewed styles do not match. A release quarter does not confirm episode availability.</p>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="flex items-center gap-2 text-xs text-slate-300">
          <input type="checkbox" checked={draft.confirmedRelease === "true"}
            onChange={event => setDraft(current => ({ ...current, confirmedRelease: event.target.checked ? "true" : "" }))} />
          Has a confirmed release
        </label>
        <div>
          <label className="text-xs text-slate-300">Metadata provider
            <input maxLength={128} value={draft.metadataProvider}
              onChange={event => setDraft(current => ({ ...current, metadataProvider: event.target.value }))}
              className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" />
          </label>
          <CatalogLabels key={"providers:" + labelGeneration} client={client} field="providers" value={draft.metadataProvider}
            onSelect={value => setDraft(current => ({ ...current, metadataProvider: value }))} />
        </div>
        {([["minYear","Earliest release year"],["maxYear","Latest release year"]] as const).map(([key,label])=><label key={key} className="text-xs text-slate-300">{label}<input aria-label={label} type="number" min={1900} max={9999} step={1} value={draft[key]} onChange={event=>setDraft(current=>({...current,[key]:event.target.value}))} className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" /></label>)}
        {([["minEpisodes","Minimum episodes"],["maxEpisodes","Maximum episodes"]] as const).map(([key,label])=><label key={key} className="text-xs text-slate-300">{label}<input aria-label={label} type="number" min={0} max={100000} step={1} value={draft[key]} onChange={event=>setDraft(current=>({...current,[key]:event.target.value}))} className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" /></label>)}
        {([
          ["confirmedTrack", "Confirmed release track", ["SUB", "DUB", "RAW", "UNKNOWN"]],
          ["sort", "Catalog sort order", ["TITLE", "NEWEST", "OLDEST"]],
          ["mediaType", "Catalog format", ["TV", "MOVIE", "OVA", "ONA", "SPECIAL", "MUSIC", "UNKNOWN"]],
          ["status", "Catalog release status", ["UNKNOWN", "ANNOUNCED", "RELEASING", "FINISHED", "CANCELLED", "HIATUS"]],
          ["season", "Catalog release quarter", ["WINTER", "SPRING", "SUMMER", "FALL"]],
        ] as const).map(([key, label, options]) => <label key={key} className="text-xs text-slate-300">{label}<select aria-label={label} value={draft[key]} onChange={event => setDraft(current => ({ ...current, [key]: event.target.value }))} className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-900 p-2"><option value="">Any</option>{options.map(value => <option key={value} value={value}>{value}</option>)}</select></label>)}
        {([["seasonNumber", "Sourced season number"], ["partNumber", "Sourced split-part number"]] as const).map(([key, label]) => (
          <label key={key} className="text-xs text-slate-300">{label}
            <input type="number" min={1} max={2147483647} step={1} value={draft[key]}
              onChange={event => setDraft(current => ({ ...current, [key]: event.target.value }))}
              className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" />
          </label>
        ))}
        <label className="text-xs text-slate-300">Catalog release year<input aria-label="Catalog release year" type="number" min={1900} max={9999} step={1} value={draft.releaseYear} onChange={event => setDraft(current => ({ ...current, releaseYear: event.target.value }))} className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" /></label>
        {([["style", "Reviewed style"], ["genre", "Source genre"], ["theme", "Source theme (may contain spoilers)"], ["demographic", "Source demographic"], ["studio", "Source studio"], ["staff", "Source staff name"], ["character", "Source character name (may contain spoilers)"]] as const).map(([key, label]) => <div key={key}><label className="text-xs text-slate-300">{label}<input aria-label={label} maxLength={256} value={draft[key]} onChange={event => setDraft(current => ({ ...current, [key]: event.target.value }))} className="mt-1 block w-full rounded-lg border border-white/10 bg-slate-950 p-2" /></label><CatalogLabels key={key+":"+labelGeneration} client={client} field={{style:"styles",genre:"genres",theme:"themes",demographic:"demographics",studio:"studios",staff:"staff",character:"characters"}[key]} value={draft[key]} onSelect={value=>setDraft(current=>({...current,[key]:value}))} /></div>)}
      </div>
      {error && <p role="alert" className="text-xs text-rose-200">{error}</p>}
      <div className="flex gap-4">
        <button type="submit" className="text-xs text-violet-200 underline">Apply catalog filters</button>
        <button type="button" onClick={clear} className="text-xs underline">Clear catalog filters</button>
      </div>
    </form>}
  </div>;
}
