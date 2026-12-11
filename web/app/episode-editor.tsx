"use client";

import { useEffect, useId, useRef, useState } from "react";
import { ApiClient, ApiError } from "../lib/api";
import { parseEpisodeNumbers } from "../lib/episodes";

type Progress = { watchCycle?: number; mode: "COUNT" | "EXACT"; count: number; numbers: number[] | null; total: number | null };
export default function EpisodeEditor({ client, id, title, disabled, onSaved, onError }: {
  client: ApiClient; id: string; title: string; disabled: boolean;
  onSaved: () => Promise<void>; onError: (error: unknown) => void;
}) {
  const formatHelpId = useId();
  const [open, setOpen] = useState(false);
  const [progress, setProgress] = useState<Progress | null>(null);
  const [value, setValue] = useState("");
  const [previousDraft, setPreviousDraft] = useState<string | null>(null);
  const [editedAfterLoad, setEditedAfterLoad] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const alive = useRef(true);
  const revision = useRef(0);
  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; revision.current++; };
  }, []);
  async function load(recovering = false) {
    const current = ++revision.current;
    setOpen(true); setBusy(true); setError(""); setProgress(null); setEditedAfterLoad(false);
    if (!recovering) {
      setPreviousDraft(null);
      setValue("");
    }
    try {
      const next = await client.request<Progress>("/tracker/" + id + "/episodes");
      if (!alive.current || current !== revision.current) return;
      // A retry after a stale pass must never fall back to an unguarded write.
      if (recovering && (!next.watchCycle || !Number.isInteger(next.watchCycle) || next.watchCycle < 1))
        throw new Error("Could not verify the current viewing pass.");
      setProgress(next);
      setValue(next.numbers?.join(", ") ?? "");
    } catch (err) {
      if (alive.current && current === revision.current) { setError("Could not load episode progress. Try again."); onError(err); }
    } finally { if (alive.current && current === revision.current) setBusy(false); }
  }
  async function save() {
    if (!progress || (previousDraft !== null && !editedAfterLoad)) return;
    let numbers: number[];
    try {
      numbers = parseEpisodeNumbers(value);
      const total = progress.total;
      if (total !== null && numbers.some(n => n > total)) throw new Error("An episode exceeds the known total.");
    } catch (err) { setError(err instanceof Error ? err.message : "Check episode numbers."); return; }
    const current = ++revision.current;
    setBusy(true); setError("");
    try {
      await client.request("/tracker/" + id + "/episodes", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ numbers, ...(progress.watchCycle ? { expectedCycle: progress.watchCycle } : {}) }) });
      if (!alive.current || current !== revision.current) return;
      await onSaved();
      if (alive.current && current === revision.current) setOpen(false);
    } catch (err) {
      if (alive.current && current === revision.current) {
        if (err instanceof ApiError && err.status === 409 && err.code === "rewatch_state_changed") {
          setPreviousDraft(value);
          setValue("");
          setProgress(null);
          setError("The viewing pass changed. Your selection was not saved.");
        } else {
          setError("Could not save episode progress. Try again.");
          onError(err);
        }
      }
    } finally { if (alive.current && current === revision.current) setBusy(false); }
  }
  return <div className="mt-4 border-t border-white/10 pt-3">
    {!open ? <button disabled={disabled} aria-label={"Edit watched episodes " + title} onClick={() => void load()} className="text-xs text-violet-200 underline disabled:opacity-50">Edit watched episodes</button> :
      <div role="group" aria-label={"Episode selection " + title}>
        {!!progress?.watchCycle && <p className="text-xs text-slate-400">Editing viewing pass {progress.watchCycle}</p>}
        <p className="text-xs text-slate-400">{progress?.mode === "COUNT" ? `Count mode: ${progress.count} watched. Episode identities are unknown; saving replaces this count.` : "Save the exact episodes you have watched, including gaps."}</p>
        <label className="mt-2 block text-xs text-slate-300">Watched episode numbers
          <input aria-label={"Watched episode numbers " + title} aria-describedby={formatHelpId} value={value} disabled={busy || disabled || !progress} maxLength={70_000} onChange={e => { setValue(e.target.value); setEditedAfterLoad(true); }} placeholder="1-3, 5" className="mt-1 w-full rounded-lg border border-white/10 bg-slate-950 p-2 text-sm" />
        </label>
        <p id={formatHelpId} className="mt-1 text-xs text-slate-400">Use numbers or ranges separated by commas. Example: 1-3, 5 skips episode 4. An empty selection clears watched progress.</p>
        {previousDraft !== null && <div className="mt-1 text-xs text-slate-400">
          <p className="max-h-20 overflow-auto break-all">Previous unsaved selection: {previousDraft.trim() || "(empty selection)"}</p>
          {progress && <p>Edit the current selection to save changes to this viewing pass.</p>}
        </div>}
        {error && <p role="alert" className="mt-2 text-xs text-rose-200">{error}</p>}
        <div className="mt-2 flex gap-3">
          <button disabled={busy || disabled || !progress || (previousDraft !== null && !editedAfterLoad)} onClick={() => void save()} className="text-xs text-violet-200 underline disabled:opacity-50">{busy ? "Please wait…" : "Replace episode selection"}</button>
          <button disabled={busy} onClick={() => setOpen(false)} className="text-xs underline">Cancel episode edit</button>
          {!progress && !busy && <button type="button" onClick={() => void load(previousDraft !== null)} className="text-xs underline">
            {previousDraft === null ? "Retry episode load" : "Load current viewing progress"}
          </button>}
        </div>
      </div>}
  </div>;
}
