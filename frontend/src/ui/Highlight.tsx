// Renders search snippets whose matches are wrapped in \x02…\x03 by SQLite.
export function Highlight({ text }: { text: string }) {
  const parts = text.split(/[\x02\x03]/);
  return (
    <>
      {parts.map((p, i) => (i % 2 === 1 ? <mark key={i}>{p}</mark> : p))}
    </>
  );
}
