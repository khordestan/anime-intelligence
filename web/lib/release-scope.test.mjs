import { test } from "node:test";
import assert from "node:assert/strict";
import { suggestReleaseEpisode, suggestReleaseTrack } from "./release-scope.ts";

test("exact English and Persian release questions can suggest a single episode", () => {
  for (const [q, n] of [
    ["When did episode 7 air?", 7],
    ["Did episode #171 release?", 171],
    ["When did episode 1 of season 2 premiere?", 1],
    ["قسمت ۲ فصل اول کی پخش شد؟", 2],
    ["اپیزود ١۱ کِی منتشر شد؟", 11],
    ["تاریخ انتشار قسمت ۳ چیه؟", 3],
    ["صفحه ۱۷۱، قسمت ۱ فصل دوم چه زمانی پخش شد؟", 1],
  ]) assert.equal(suggestReleaseEpisode(q), n, q);
});

test("questions that aren't clearly one numeric release episode don't suggest scope", () => {
  for (const q of [
    "What happened in episode 7?", "When did season 2 premiere?", "How many episodes aired?",
    "When did episodes 3 and 4 air?", "When did episode 3 and 4 air?", "When did episode 2 or episode 3 air?",
    "Was episode 2/3 released?", "When did episode 2.5 release?", "When did episode 0 air?",
    "Did episode 100001 release?", "When did episode ٢،٣ air?", "When did episode 2nd air?",
    "قسمت ۲ تا ۴ کی پخش شد؟", "قسمت ۳ یا قسمت ۴ کی پخش شد؟", "قسمت ۳و۴ کی پخش شد؟",
    "دربارهٔ قسمت ۷ توضیح بده", "برنامهٔ فصل ۲ چیه؟",
  ]) assert.equal(suggestReleaseEpisode(q), undefined, q);
});

test("explicit English and Persian release track words can suggest a filter", () => {
  for (const [q, track] of [
    ["When did the dub for episode 10 come out?", "DUB"],
    ["Has the English-dubbed episode aired?", "DUB"],
    ["قسمت ۱۰ دوبله کی منتشر شد؟", "DUB"],
    ["وقتی با زیرنویس انگلیسی پخش شد، چه روزی بود؟", "SUB"],
    ["Did the subbed episode release?", "SUB"],
  ]) assert.equal(suggestReleaseTrack(q), track, q);
  for (const q of [
    "When did episode 10 come out?", "Where can I watch the dub?",
    "Did the sub or dub come out first?", "When did it air without subtitles?",
    "Was it not dubbed when it aired?", "قسمت ۳ با زیرنویس یا دوبله کی منتشر شد؟",
    "بدون دوبله چه زمانی پخش شد؟", "When did the Japanese audio come out?",
  ]) assert.equal(suggestReleaseTrack(q), undefined, q);
});
