/** API methods used by the Backup and Restore workflow. */
export type ApiContextValue = {
  get: (path: string) => { execute: () => Promise<Response> };
  post: (path: string, payload?: Record<string, unknown>) => { execute: () => Promise<Response> };
  put: (path: string, payload?: Record<string, unknown>) => { execute: () => Promise<Response> };
  delete: (path: string) => { execute: () => Promise<Response> };
};
