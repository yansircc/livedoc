// dagre copies its plain layout records with structuredClone, which the
// render-time JavaScript engine lacks. Remove once goja provides it.
globalThis.structuredClone ??= function clone(value) {
  if (Array.isArray(value)) return value.map(clone)
  if (value === null || typeof value !== 'object') return value
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, clone(item)]))
}
