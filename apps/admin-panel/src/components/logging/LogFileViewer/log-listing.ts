import { directoryListingSchema, fileServicePath, parentPath } from "@lite-nas/file-browser";
import { isActiveLog } from "./log-path";

const logRoot = "/var/log";

/** Receives only validated File Service directory entries. */
async function readListing(response: Response) {
  if (!response.ok) throw new Error(response.status === 403 ? "listForbidden" : "listFailed");
  return directoryListingSchema.parse(await response.json());
}

/** Lists current logs, retrying by directory if the recursive request fails. */
export async function listHostLogs(request: (path: string) => Promise<Response>) {
  const response = await request(`${fileServicePath("/ls", logRoot)}?recursive&files-only`);
  if (response.status >= 500) return listAccessibleDirectories(request);
  const entries = await readListing(response);
  return {
    paths: entries
      .filter(({ kind, path }) => kind === "file" && isActiveLog(path))
      .map(({ path }) => path)
      .sort(),
    partial: false,
  };
}

/** Keeps readable siblings when a directory cannot be listed by the service. */
async function listAccessibleDirectories(request: (path: string) => Promise<Response>) {
  const directories: string[] = [];
  const paths: string[] = [];
  let partial = false;

  /** Adds only genuine direct children to the traversal. */
  function addChildren(directory: string, listing: Awaited<ReturnType<typeof readListing>>): void {
    const children = listing.filter(({ path }) => parentPath(path) === directory);
    directories.push(
      ...children.filter(({ kind }) => kind === "directory").map(({ path }) => path),
    );
    paths.push(
      ...children
        .filter(({ kind, path }) => kind === "file" && isActiveLog(path))
        .map(({ path }) => path),
    );
  }

  /** Requests a nonrecursive listing for one directory. */
  async function readDirectory(path: string) {
    return readListing(await request(fileServicePath("/ls", path)));
  }

  addChildren(logRoot, await readDirectory(logRoot));
  for (const directory of directories) {
    const listing = await readDirectory(directory).catch(() => null);
    if (listing) addChildren(directory, listing);
    else partial = true;
  }
  return { paths: paths.sort(), partial };
}
