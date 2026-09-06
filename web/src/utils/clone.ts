/** Clone API-backed form data without passing Vue proxies to structuredClone. */
export function cloneModel<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}
