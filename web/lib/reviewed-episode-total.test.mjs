import test from "node:test";
import assert from "node:assert/strict";
import { reviewedEpisodeTotalCitation } from "./reviewed-episode-total.ts";

const id = "2fdc68ab-4f6e-8c6c-9a5b-bef94aba16db";
const provider = "offline-preview-reviewed-jujutsu-kaisen";
const facts = {
  anime: {
    id, title: "Jujutsu Kaisen Season 3", status: "FINISHED", mediaType: "TV", releaseYear: 2026,
    episodeCount: 12, episodeCountKnown: true,
  },
  provider, seasonNumber: 3,
  externalIds: [{ provider, externalId: "season-3" }],
};

test("a compiled citation describes just the exact selected TV edition and total", () => {
  const cited = reviewedEpisodeTotalCitation({ ...facts, policy_url: "https://example.test/unreviewed" }, id);
  assert.deepEqual(cited, {
    label: "Official Jujutsu Kaisen Season 3 finale notice",
    href: "https://jujutsukaisen.jp/news/20260319_04.php",
  });
  assert.deepEqual(reviewedEpisodeTotalCitation({
    ...facts, fieldSources: [{ provider, mode: "BASE", field: "episodeCount" }],
  }, id.toUpperCase()), cited);
  assert.equal(reviewedEpisodeTotalCitation(facts, "2fdc68ab-4f6e-8c6c-9a5b-bef94aba16dc"), undefined);
});

test("omit the citation when edition, count, scope or provenance disagrees", () => {
  const changed = patch => ({ ...facts, anime: { ...facts.anime, ...patch } });
  for (const candidate of [
    changed({ id: "2fdc68ab-4f6e-8c6c-9a5b-bef94aba16dc" }),
    changed({ title: "Jujutsu Kaisen Season 4" }),
    changed({ episodeCount: 13 }),
    changed({ episodeCountKnown: false }),
    changed({ status: "CANCELLED" }),
    changed({ mediaType: "MOVIE" }),
    changed({ releaseYear: 2025 }),
    { ...facts, seasonNumber: 4 },
    { ...facts, partNumber: 1 },
    { ...facts, provider: "unreviewed" },
    { ...facts, provider: undefined },
    { ...facts, externalIds: [] },
    { ...facts, externalIds: [{ provider, externalId: "season-2" }] },
    { ...facts, externalIds: [...facts.externalIds, { provider, externalId: "season-2" }] },
    { ...facts, fieldSources: [{ provider, mode: "SELECT", field: "episodeCount" }] },
    { ...facts, fieldSources: [{ provider, mode: "SELECT", field: "releaseYear" }] },
    { ...facts, fieldSources: [{ provider: "unreviewed", mode: "BASE", field: "mediaType" }] },
  ]) assert.equal(reviewedEpisodeTotalCitation(candidate, id), undefined);
});

test("existing starter identities need the installed mapping without a different primary source", () => {
  const anchor = "10000000-0000-4000-8000-000000000005";
  const provider = "offline-preview-reviewed-alternate-adaptations";
  const starter = {
    anime: {
      id: anchor, title: "Hunter x Hunter (2011)", mediaType: "TV", status: "FINISHED", releaseYear: 2011,
      episodeCount: 148, episodeCountKnown: true,
    },
    externalIds: [{ provider, externalId: "hunter-2011" }],
  };
  assert.equal(reviewedEpisodeTotalCitation(starter, anchor)?.href, "https://www.ntv.co.jp/english/pc/2011/08/hunter-x-hunter.html");
  assert.equal(reviewedEpisodeTotalCitation({ ...starter, externalIds: [] }, anchor), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...starter, provider }, anchor), undefined);
});
