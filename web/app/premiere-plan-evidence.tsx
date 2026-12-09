export type PremierePlan = { period: string; reference: string };

export default function PremierePlanEvidence({ plan }: { plan: PremierePlan }) {
  return <p className="text-xs text-slate-400">
    <strong>Announced premiere plan</strong>{" · "}
    <time dateTime={plan.period}>{plan.period}</time>
    {plan.period.length === 7 ? " · Month only" : ""}
    {" · Unconfirmed, not an episode schedule"}
    {plan.reference.startsWith("https://") && <>{" · "}<a className="underline" href={plan.reference}
      target="_blank" rel="noreferrer">Premiere announcement source</a></>}
  </p>;
}
