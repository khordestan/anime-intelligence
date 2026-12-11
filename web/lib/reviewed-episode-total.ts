type DetailsForEpisodeTotal = {
  anime: {
    id: string;
    title: string;
    status?: string;
    mediaType?: string;
    releaseYear?: number;
    episodeCount?: number;
    episodeCountKnown: boolean;
  };
  provider?: string;
  seasonNumber?: number;
  partNumber?: number;
  externalIds?: ReadonlyArray<{ provider: string; externalId: string }>;
  fieldSources?: ReadonlyArray<{ field: string; mode: string; provider: string }>;
};

type Citation = Readonly<{ label: string; href: string; numberingNote?: string }>;

type Review = Citation & {
  title: string;
  year: number;
  total: number;
  season?: number;
  part?: number;
  provider: string;
  key: string;
  // A starter title can have a reviewed relation mapping without primary
  // imported metadata. Do not treat the mapping as that primary source.
  starter?: true;
  mediaType?: "ONA";
};

const jujutsu = "offline-preview-reviewed-jujutsu-kaisen";
const dandadan = "offline-preview-reviewed-dandadan";
const adaptations = "offline-preview-reviewed-alternate-adaptations";
const overlord = "offline-preview-reviewed-overlord";
const eminence = "offline-preview-reviewed-eminence-in-shadow";
const misfit = "offline-preview-reviewed-misfit";
const tsukimichi = "offline-preview-reviewed-tsukimichi";

const codeGeass = "offline-preview-reviewed-code-geass";
const swordArtOnline = "offline-preview-reviewed-sword-art-online";

// Fixed links from the bounded reviews in docs/evidence. The exact stable
// preview UUID, provider mapping and visible fact must agree. These are count
// citations only, not a provider policy, streaming location or schedule.
const reviewed = new Map<string, Review>([
  ["0dce9cd7-4b0d-821b-8752-fc77fd8f8dd9", {
    title: "Code Geass: Rozé of the Recapture", year: 2024, total: 12, mediaType: "ONA",
    provider: codeGeass, key: "roze-online",
    label: "Official Rozé of the Recapture episode archive", href: "https://geass.jp/roze/story/",
  }],
  ["ccf5bfd6-708e-8527-92a2-8137c4346cc2", {
    title: "Jujutsu Kaisen", year: 2020, total: 24, season: 1, provider: jujutsu, key: "season-1",
    label: "Official Jujutsu Kaisen Season 1 archive", href: "https://jujutsukaisen.jp/episodes/index_1st.php",
  }],
  ["9fdc1a8d-bd1a-8e2e-bcad-fe6811810a27", {
    title: "Jujutsu Kaisen Season 2", year: 2023, total: 23, season: 2, provider: jujutsu, key: "season-2",
    label: "Official Jujutsu Kaisen Season 2 archive", href: "https://jujutsukaisen.jp/episodes/index_2nd.php",
  }],
  ["2fdc68ab-4f6e-8c6c-9a5b-bef94aba16db", {
    title: "Jujutsu Kaisen Season 3", year: 2026, total: 12, season: 3, provider: jujutsu, key: "season-3",
    label: "Official Jujutsu Kaisen Season 3 finale notice", href: "https://jujutsukaisen.jp/news/20260319_04.php",
  }],
  ["256a4077-ba6f-8b19-a7be-919faa5ee158", {
    title: "Dandadan", year: 2024, total: 12, season: 1, provider: dandadan, key: "season-1",
    label: "Aniplex’s Dandadan Season 1 listing", href: "https://www.aniplex.co.jp/dandadan/1st.html",
  }],
  ["2d11989b-690f-8a78-bf94-aa3bec484b79", {
    title: "Dandadan Season 2", year: 2025, total: 12, season: 2, provider: dandadan, key: "season-2",
    label: "Aniplex’s Dandadan Season 2 listing", href: "https://www.aniplex.co.jp/dandadan/2nd.html",
  }],
  ["00561cb5-5698-8d91-8d73-171318dd5faf", {
    title: "Hunter × Hunter (1999)", year: 1999, total: 62, provider: adaptations, key: "hunter-1999",
    label: "Nippon Animation’s original TV record", href: "https://www.nippon-animation.co.jp/work/1803/",
  }],
  ["10000000-0000-4000-8000-000000000005", {
    title: "Hunter x Hunter (2011)", year: 2011, total: 148, provider: adaptations, key: "hunter-2011", starter: true,
    label: "Nippon TV’s 2011 program record", href: "https://www.ntv.co.jp/english/pc/2011/08/hunter-x-hunter.html",
  }],
  ["cfb83c0b-8493-87fc-8e58-5a2804c1acac", {
    title: "Fullmetal Alchemist (2003)", year: 2003, total: 51, provider: adaptations, key: "fullmetal-2003",
    label: "Aniplex’s original Fullmetal Alchemist TV listing", href: "https://online.aniplex.co.jp/itemTqLEXigu.html",
  }],
  ["10000000-0000-4000-8000-000000000004", {
    title: "Fullmetal Alchemist: Brotherhood", year: 2009, total: 64, provider: adaptations, key: "fullmetal-2009", starter: true,
    label: "Aniplex’s Fullmetal Alchemist: Brotherhood finale listing", href: "https://www.aniplex.co.jp/lineup/hagarenfa/products/detail/?id=2238",
  }],
  ["10000000-0000-4000-8000-000000000008", {
    title: "Overlord", year: 2015, total: 13, provider: overlord, key: "season-1", starter: true,
    label: "Official Overlord Season 1 archive", href: "https://overlord-anime.com/_season1/story.html",
  }],
  ["709536da-0b6e-83e0-b0b5-e53e5681fc0b", {
    title: "Overlord II", year: 2018, total: 13, season: 2, provider: overlord, key: "season-2",
    label: "Official Overlord Season 2 complete run", href: "https://overlord-anime.com/_season2/news/7.html",
  }],
  ["3c8a15b3-c13d-8498-a01b-fa733027708e", {
    title: "Overlord III", year: 2018, total: 13, season: 3, provider: overlord, key: "season-3",
    label: "Official Overlord Season 3 archive", href: "https://overlord-anime.com/_season2/story/",
  }],
  ["5bdc4173-4195-83f2-b416-c4ff0d9a802d", {
    title: "Overlord IV", year: 2022, total: 13, season: 4, provider: overlord, key: "season-4",
    label: "Official Overlord Season 4 episode listing", href: "https://overlord-anime.com/_season4/products/",
  }],
  ["e6402c93-1055-8452-95b9-d75f138365de", {
    title: "The Eminence in Shadow", year: 2022, total: 20, season: 1, provider: eminence, key: "season-1",
    label: "Official The Eminence in Shadow Season 1 archive", href: "https://shadow-garden.jp/1st/story/",
  }],
  ["8bcc05bc-6052-8b07-9fbe-35adba74de55", {
    title: "The Eminence in Shadow Season 2", year: 2023, total: 12, season: 2, provider: eminence, key: "season-2",
    label: "Official The Eminence in Shadow Season 2 archive", href: "https://shadow-garden.jp/2nd/story/",
  }],
  ["944b285f-3999-8472-9184-38c3ef82ca59", {
    title: "The Misfit of Demon King Academy", year: 2020, total: 13, season: 1, provider: misfit, key: "season-1",
    label: "Aniplex’s 13-episode Season 1 announcement", href: "https://www.aniplex.co.jp/lineup/maougakuin/news/detail/?id=54508",
  }],
  ["a351857f-3d59-8330-aac5-95cafd5786f1", {
    title: "The Misfit of Demon King Academy Season 2 Part 1", year: 2023, total: 12, season: 2, part: 1,
    provider: misfit, key: "season-2-part-1",
    label: "Official Misfit Season 2 episode archive", href: "https://maohgakuin.com/",
  }],
  ["d9af5ec2-6a06-8843-a656-726487347f87", {
    title: "The Misfit of Demon King Academy Season 2 Part 2", year: 2024, total: 12, season: 2, part: 2,
    provider: misfit, key: "season-2-part-2",
    label: "Official Misfit Season 2 episode archive", href: "https://maohgakuin.com/",
    numberingNote: "The official Season 2 episodes 13–24 are episodes 1–12 in this part’s tracker.",
  }],
  ["9ed0eb67-d4ad-81e6-9883-5c9428c4963c", {
    title: "Tsukimichi: Moonlit Fantasy", year: 2021, total: 12, season: 1, provider: tsukimichi, key: "season-1",
    label: "Official Tsukimichi Season 1 episode archive", href: "https://tsukimichi.com/1st/story/",
  }],
  ["d444cd56-314f-8f10-a39e-06e82ad946bd", {
    title: "Tsukimichi: Moonlit Fantasy Season 2", year: 2024, total: 25, season: 2, provider: tsukimichi, key: "season-2",
    label: "Official Tsukimichi Season 2 final volume", href: "https://tsukimichi.com/bd/vol4/",
  }],
  ["f5251da9-9cac-8154-8299-2236703fba82", {
    title: "Sword Art Online", year: 2012, total: 25, season: 1,
    provider: swordArtOnline, key: "original-tv",
    label: "Official Sword Art Online first-season box", href: "https://www.swordart-online.net/package/box.html",
  }],
  ["072bd6cc-1b41-823d-bbe5-72f81df41d77", {
    title: "Sword Art Online II", year: 2014, total: 24, season: 2,
    provider: swordArtOnline, key: "second-tv",
    label: "Official Sword Art Online II episode archive", href: "https://www.swordart-online.net/mothers/story/",
  }],
  ["20e6c8bb-c1e8-8d2c-92fa-20285274fb44", {
    title: "Sword Art Online: Alicization", year: 2018, total: 24, season: 3, part: 1,
    provider: swordArtOnline, key: "alicization",
    label: "Official Alicization final volume", href: "https://sao-alicization.net/1st/bddvd/08.html",
  }],
  ["5dc04d55-aacd-8b64-889c-8f9f43c443ea", {
    title: "Sword Art Online: Alicization - War of Underworld", year: 2019, total: 23, season: 3, part: 2,
    provider: swordArtOnline, key: "war-of-underworld",
    label: "Official War of Underworld final volume", href: "https://sao-alicization.net/bddvd/08.html",
  }],
]);

export function reviewedEpisodeTotalCitation(details: DetailsForEpisodeTotal, requestedId: string): Citation | undefined {
  const { anime } = details;
  const id = anime.id.toLowerCase();
  const review = reviewed.get(id);
  if (!review || id !== requestedId.toLowerCase() || anime.title !== review.title ||
    anime.mediaType !== (review.mediaType ?? "TV") || anime.status !== "FINISHED" || anime.releaseYear !== review.year ||
    !anime.episodeCountKnown || anime.episodeCount !== review.total ||
    details.seasonNumber !== review.season || details.partNumber !== review.part) return;

  const primary = review.starter ? undefined : review.provider;
  if (details.provider !== primary) return;
  const mappings = details.externalIds?.filter(identity => identity.provider === review.provider);
  if (mappings?.length !== 1 || mappings[0].externalId !== review.key) return;

  // A separately selected count (even the same number) or a changed format
  // or year has different provenance. Leave the existing field label intact.
  for (const source of details.fieldSources ?? []) {
    if ((source.field === "episodeCount" || source.field === "mediaType" || source.field === "releaseYear") &&
      (source.mode !== "BASE" || source.provider !== (primary ?? ""))) return;
  }
  return { label: review.label, href: review.href, ...(review.numberingNote ? { numberingNote: review.numberingNote } : {}) };
}
