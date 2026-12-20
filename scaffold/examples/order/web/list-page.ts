type Page<T> = { items: T[]; nextPageToken?: string };

export async function readPage<T>(
  list: (token?: string) => Promise<Page<T> | T[]>,
  token?: string,
): Promise<Page<T>> {
  const result = await list(token);
  // Adding a frontend preserves adapters from older generated projects.
  return Array.isArray(result) ? { items: result } : result;
}
