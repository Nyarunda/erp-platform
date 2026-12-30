interface Row {
  id: number
  parentId: number | null
}

/** Each row directly after the one above it in the tree, with how deep it is. Keeps the order of rows side by side. */
export function inOrder<T extends Row>(rows: T[]): { row: T; depth: number }[] {
  const inside = new Map<number | null, T[]>()
  for (const row of rows) inside.set(row.parentId, [...(inside.get(row.parentId) ?? []), row])
  const from = (parent: number | null, depth: number): { row: T; depth: number }[] =>
    (inside.get(parent) ?? []).flatMap((row) => [{ row, depth }, ...from(row.id, depth + 1)])
  return from(null, 0)
}

/** The rows that a row can be moved into: not itself, and nothing inside it. */
export function outside<T extends Row>(rows: T[], id: number): T[] {
  const inside = new Set([id])
  for (const { row } of inOrder(rows)) if (row.parentId !== null && inside.has(row.parentId)) inside.add(row.id)
  return rows.filter((row) => !inside.has(row.id))
}

/** Space in front of an option, because browsers ignore styles there. */
export const indent = (depth: number) => '\u00a0'.repeat(4 * depth)
