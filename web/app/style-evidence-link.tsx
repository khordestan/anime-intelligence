export type ReviewedFeature = {
  key: string;
  name: string;
  confidence: number;
  observedAt: string;
  publicReference?: string;
};

export default function StyleEvidenceLink({ feature }: { feature: ReviewedFeature }) {
  const reference = feature.publicReference;
  if (!reference || !reference.startsWith("https://") || reference.length > 2048 || /[?#\\]/.test(reference)) return null;
  try {
    const url = new URL(reference);
    if (!url.hostname || url.username || url.password) return null;
  } catch {
    return null;
  }
  return <a className="text-violet-200 underline" href={reference} target="_blank" rel="noopener noreferrer"
    aria-label={"Style source: " + feature.name}>Source</a>;
}
