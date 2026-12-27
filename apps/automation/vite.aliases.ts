import path from "node:path";

/** Maps migrated domain imports to the standalone app source tree. */
export const createViteAliases = (rootDir: string): Record<string, string> =>
  Object.fromEntries(
    ["components", "contexts", "dto", "helpers", "hooks", "pages", "providers", "schemas"]
      .map((name) => [`@${name}`, path.resolve(rootDir, "src", name)])
      .concat([["@tests", path.resolve(rootDir, "tests")]]),
  );
