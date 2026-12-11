const maximumSelections = 10_000;
const maximumEpisodeNumber = 100_000;
const selectionLimit = "Use at most 10,000 episode numbers.";
const uniquePositive = "Use unique episode numbers between 1 and 100,000.";

export function parseEpisodeNumbers(value: string): number[] {
  if (value.length > 70_000) throw new Error(selectionLimit);
  if (!value.trim()) return [];
  const tokens = value.split(/[,،]/);
  if (tokens.length > maximumSelections) throw new Error(selectionLimit);

  const seen = new Set<number>();
  for (const token of tokens) {
    const normalized = token.trim().replace(/[٠-٩۰-۹]/g, digit => {
      const code = digit.charCodeAt(0);
      return String(code - (code >= 0x06f0 ? 0x06f0 : 0x0660));
    });
    const match = /^(\d+)(?:\s*[-–—−]\s*(\d+))?$/.exec(normalized);
    if (!match) throw new Error("Enter numbers or ranges separated by commas, such as 1-3, 5.");
    const first = Number(match[1]);
    const last = match[2] === undefined ? first : Number(match[2]);
    if (first < 1 || last < 1 || first > maximumEpisodeNumber || last > maximumEpisodeNumber) {
      throw new Error(uniquePositive);
    }
    if (last < first) throw new Error("Enter each range from lowest to highest, such as 1-3.");
    // Reject oversized input before expanding it. The Set still rejects
    // a repeated number, including overlap between ranges and single entries.
    if (seen.size + last - first + 1 > maximumSelections) throw new Error(selectionLimit);
    for (let number = first; number <= last; number++) {
      if (seen.has(number)) throw new Error(uniquePositive);
      seen.add(number);
    }
  }
  return [...seen].sort((a, b) => a - b);
}
