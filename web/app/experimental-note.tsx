// Gate 3 of the private beta: these rankings have not been scored against
// blind, independent relevance judgments, so the dashboard says so wherever
// they appear. Remove a note only after its evaluation passes.
export default function ExperimentalNote({ feature }: { feature: string }) {
  return (
    <p className="mt-1 text-xs text-amber-200">
      <span className="mr-1 rounded border border-amber-300/40 px-1.5 py-0.5 font-medium">Experimental</span>
      {feature} hasn’t been checked against independent judgments yet. Its order is a starting point, not a measure of quality.
    </p>
  );
}
