/** API request actions consumed by both Automation workflows. */
export type ApiContextValue = {
  get: (path: string) => { execute: () => Promise<Response> };
  post: (path: string, payload?: Record<string, unknown>) => { execute: () => Promise<Response> };
  put: (path: string, payload?: Record<string, unknown>) => { execute: () => Promise<Response> };
};
