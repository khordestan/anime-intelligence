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

test("the Misfit publisher numbering hint applies only to the exact second part", () => {
  const misfit = "offline-preview-reviewed-misfit";
  const id = "d9af5ec2-6a06-8843-a656-726487347f87";
  const partTwo = {
    anime: {
      id, title: "The Misfit of Demon King Academy Season 2 Part 2", status: "FINISHED",
      mediaType: "TV", releaseYear: 2024, episodeCountKnown: true, episodeCount: 12,
    },
    provider: misfit, seasonNumber: 2, partNumber: 2, externalIds: [{ provider: misfit, externalId: "season-2-part-2" }],
  };
  assert.deepEqual(reviewedEpisodeTotalCitation(partTwo, id), {
    label: "Official Misfit Season 2 episode archive", href: "https://maohgakuin.com/",
    numberingNote: "The official Season 2 episodes 13–24 are episodes 1–12 in this part’s tracker.",
  });
  assert.equal(reviewedEpisodeTotalCitation({ ...partTwo, partNumber: 1 }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...partTwo, partNumber: undefined }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...partTwo, anime: { ...partTwo.anime, episodeCount: 24 } }, id), undefined);
  const tsukimichi = "offline-preview-reviewed-tsukimichi";
  const undated = {
    anime: {
      id: "cab4766c-cc74-810d-b104-a92107a09efe", title: "Tsukimichi: Moonlit Fantasy Season 3",
      status: "ANNOUNCED", mediaType: "TV", episodeCountKnown: false,
    },
    provider: tsukimichi, seasonNumber: 3, externalIds: [{ provider: tsukimichi, externalId: "season-3" }],
  };
  assert.equal(reviewedEpisodeTotalCitation(undated, undated.anime.id), undefined);
});

test("War of Underworld has its own 23-episode citation, not the combined Alicization count", () => {
  const provider = "offline-preview-reviewed-sword-art-online";
  const id = "5dc04d55-aacd-8b64-889c-8f9f43c443ea";
  const war = {
    anime: {
      id, title: "Sword Art Online: Alicization - War of Underworld", status: "FINISHED",
      mediaType: "TV", releaseYear: 2019, episodeCountKnown: true, episodeCount: 23,
    },
    provider, seasonNumber: 3, partNumber: 2, externalIds: [{ provider, externalId: "war-of-underworld" }],
  };
  assert.equal(reviewedEpisodeTotalCitation(war, id)?.href, "https://sao-alicization.net/bddvd/08.html");
  assert.equal(reviewedEpisodeTotalCitation({ ...war, partNumber: 1 }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...war, anime: { ...war.anime, episodeCount: 47 } }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...war, anime: { ...war.anime, mediaType: "MOVIE" } }, id), undefined);
});

test("the numbered Rozé archive is evidence for the exact online edition only", () => {
  const provider = "offline-preview-reviewed-code-geass";
  const id = "0dce9cd7-4b0d-821b-8752-fc77fd8f8dd9";
  const online = {
    anime: {
      id, title: "Code Geass: Rozé of the Recapture", status: "FINISHED",
      mediaType: "ONA", releaseYear: 2024, episodeCountKnown: true, episodeCount: 12,
    },
    provider, externalIds: [{ provider, externalId: "roze-online" }],
  };
  assert.equal(reviewedEpisodeTotalCitation(online, id)?.href, "https://geass.jp/roze/story/");
  assert.equal(reviewedEpisodeTotalCitation({ ...online, anime: { ...online.anime, mediaType: "TV" } }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...online, anime: { ...online.anime, mediaType: "MOVIE" } }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...online, externalIds: [{ provider, externalId: "roze-act-1" }] }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation({ ...online, anime: { ...online.anime, releaseYear: 2026 } }, id), undefined);
  assert.equal(reviewedEpisodeTotalCitation(online, "4b8f358c-bd4d-84af-9ff5-d0446299e1db"), undefined);
});
