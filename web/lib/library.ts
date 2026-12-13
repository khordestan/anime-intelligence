// Shared library entry types and labels for the dashboard.
export type Anime = {
  id: string;
  title: string;
  releaseYear?: number;
  mediaType: string;
};
export type Entry = {
  id: string;
  mediaType?: string;
  animeId: string;
  title: string;
  watchStatus: string;
  episodesWatched: number;
  exactProgress?: boolean;
  storedEpisodeTotal?: number;
  watchCycle?: number;
  totalEpisodes?: number;
  rating?: number;
  seasonRating?: number;
  seasonRatingAvailable?: boolean;
  updatedAt?: string;
};
// Empty episodic data is normal for a film. Keep any existing episodic
// data editable, and do not infer a film from a title or a missing count.
export function isStatusOnlyFilm(entry: Entry): boolean {
  return entry.mediaType === "MOVIE" && entry.episodesWatched === 0 && !entry.exactProgress &&
    !(entry.totalEpisodes && entry.totalEpisodes > 0) && entry.storedEpisodeTotal == null;
}
export type BulkStatusTarget = { id: string; title: string; expectedUpdatedAt?: string; expectedCycle: number; expectedEpisodesWatched: number; canAdvance: boolean; expectedTotalEpisodes?: number };
export const maxBulkStatusEntries = 25;

export const statuses = [
  "ALL",
  "PLANNING",
  "WATCHING",
  "COMPLETED",
  "ON_HOLD",
  "DROPPED",
];
export const labels: Record<string, string> = {
  ALL: "All",
  PLANNING: "Planning",
  WATCHING: "Watching",
  COMPLETED: "Completed",
  ON_HOLD: "On hold",
  DROPPED: "Dropped",
};
