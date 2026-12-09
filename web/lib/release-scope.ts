function normalizedQuestion(question: string): string {
  return question.toLowerCase()
    .replace(/[٠-٩۰-۹]/g, digit => String(digit.charCodeAt(0) & 0x0f))
    .replace(/[يى]/g, "ی")
    .replace(/ك/g, "ک")
    .replace(/[\u200c\u200d]/g, " ")
    .replace(/\p{M}/gu, "");
}

const releaseCue = /(?<![\p{L}\p{N}])(?:air(?:ed|s|ing|date)?|releas(?:e|ed|es|ing)|premier(?:e|ed|es)|schedul(?:e|ed)|come out|پخش|انتشار|منتشر)(?![\p{L}\p{N}])/u;

// Suggestions only: the structured controls remain the source of scope.
export function suggestReleaseTrack(question: string): "SUB" | "DUB" | undefined {
  const text = normalizedQuestion(question);
  if (!releaseCue.test(text) || /(?<![\p{L}\p{N}])(?:no|not|without|بدون|نه)(?![\p{L}\p{N}])/u.test(text)) return undefined;
  const sub = /(?<![\p{L}\p{N}])(?:sub|subbed|subtitled|subtitles?|زیر\s*نویس)(?![\p{L}\p{N}])/u.test(text);
  const dub = /(?<![\p{L}\p{N}])(?:dub|dubbed|دوبله)(?![\p{L}\p{N}])/u.test(text);
  if (sub === dub) return undefined;
  return sub ? "SUB" : "DUB";
}

export function suggestReleaseEpisode(question: string): number | undefined {
  const text = normalizedQuestion(question);
  if (!releaseCue.test(text)) return undefined;
  const mentions = [...text.matchAll(/(?<![\p{L}\p{N}])(?:episode|قسمت|اپیزود)(?!\p{L})/gu)];
  if (mentions.length !== 1) return undefined;

  const start = mentions[0].index + mentions[0][0].length;
  const after = text.slice(start);
  const number = /^\s*#?\s*(\d+)(?![\p{L}\p{N}])/u.exec(after);
  if (!number) return undefined;
  const tail = after.slice(number[0].length);
  // Don't turn ranges, fractional numbers or unlabeled lists into a
  // suggestion for only their first episode.
  if (/^\s*(?:[-‐‑–—−/,.،٬٫&+]|\b(?:and|or|to|through)\b|و|یا|تا)\s*#?\s*\d/u.test(tail)) return undefined;
  const episode = Number(number[1]);
  return episode >= 1 && episode <= 100000 ? episode : undefined;
}
