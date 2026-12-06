export interface TreeNode<T> {
  readonly item: T
  readonly children: readonly TreeNode<T>[]
}

/**
 * Susun daftar datar menjadi pohon lewat id induk. Butir yang induknya tidak ada di daftar (di
 * luar jangkauan pengguna, atau sudah dihapus) menjadi akar. Lingkaran data (A induk B, B induk
 * A) diputus: setiap butir hanya muncul sekali.
 */
export function buildTree<T>(
  items: readonly T[],
  getId: (item: T) => string,
  getParentId: (item: T) => string | null,
  compare?: (a: T, b: T) => number,
): TreeNode<T>[] {
  const ids = new Set(items.map(getId))
  const byParent = new Map<string | null, T[]>()
  for (const item of items) {
    const parentId = getParentId(item)
    const key = parentId !== null && ids.has(parentId) && parentId !== getId(item) ? parentId : null
    byParent.set(key, [...(byParent.get(key) ?? []), item])
  }

  const placed = new Set<string>()
  const build = (parentId: string | null): TreeNode<T>[] => {
    const siblings = [...(byParent.get(parentId) ?? [])]
    if (compare) siblings.sort(compare)
    const nodes: TreeNode<T>[] = []
    for (const item of siblings) {
      const id = getId(item)
      if (placed.has(id)) continue
      placed.add(id)
      nodes.push({ item, children: build(id) })
    }
    return nodes
  }

  const roots = build(null)
  // Butir dalam lingkaran tidak terjangkau dari akar mana pun: tampilkan sebagai akar.
  for (const item of items) {
    const id = getId(item)
    if (!placed.has(id)) {
      placed.add(id)
      roots.push({ item, children: build(id) })
    }
  }
  return roots
}

/** Urutan tampil pohon (induk lalu anak) beserta kedalamannya, mis. untuk pilihan select. */
export function flattenTree<T>(
  nodes: readonly TreeNode<T>[],
  depth = 0,
): { readonly item: T; readonly depth: number }[] {
  return nodes.flatMap((node) => [
    { item: node.item, depth },
    ...flattenTree(node.children, depth + 1),
  ])
}

/** Jumlah semua butir dalam pohon. */
export function countTree<T>(nodes: readonly TreeNode<T>[]): number {
  return nodes.reduce((total, node) => total + 1 + countTree(node.children), 0)
}
