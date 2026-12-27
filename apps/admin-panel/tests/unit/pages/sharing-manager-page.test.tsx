import { useApi } from "@hooks/useApi";
import { useRbac } from "@hooks/useRbac";
import { QueryProvider } from "@providers/QueryProvider";
import { sharingRoutes } from "@routes/sharing/routes";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { renderWithLanguage } from "@tests/unit/test-utils/language";
import { MemoryRouter, useRoutes } from "react-router-dom";

vi.mock("@hooks/useApi");
vi.mock("@hooks/useRbac");

const cifsHostRoot = "/srv/lite-nas/shares/samba";
const nfsHostRoot = "/srv/lite-nas/shares/nfs";

const photoExport = {
  path: "/shares/photos",
  pseudo: "/photos",
  read_only: false,
  clients: [],
};

const get = vi.fn((path: string) => ({
  execute: async () =>
    Response.json({
      success: true,
      data:
        path === "/api/sharing/cifs"
          ? {
              shares: [
                {
                  name: "Documents",
                  path: "/shares/documents",
                  read_only: true,
                  users: ["alice"],
                },
              ],
              users: ["alice", "bob"],
              roots: ["/shares"],
              host_root: cifsHostRoot,
            }
          : {
              exports: [photoExport],
              roots: ["/shares"],
              host_root: nfsHostRoot,
            },
    }),
}));

const put = vi.fn(() => ({
  execute: async () => Response.json({ success: true }),
}));

const post = vi.fn(() => ({
  execute: async () => Response.json({ success: true }),
}));

/** Mounts the real sharing routes in the test router. */
const SharingRoutes = () => useRoutes(sharingRoutes);

/** Opens a sharing route as an administrator with fixture inventory. */
const renderPage = (path = "/sharing/nfs", admin = true): void => {
  post.mockClear();
  put.mockClear();
  vi.mocked(useApi).mockReturnValue({ get, post, put } as unknown as ReturnType<typeof useApi>);
  vi.mocked(useRbac).mockReturnValue({
    requireAdmin: () => admin,
  } as ReturnType<typeof useRbac>);
  renderWithLanguage(
    <QueryProvider>
      <MemoryRouter
        initialEntries={[path]}
        future={{ v7_startTransition: true, v7_relativeSplatPath: true }}
      >
        <SharingRoutes />
      </MemoryRouter>
    </QueryProvider>,
  );
};

/** Opens the add dialog and fills only the required fields. */
const openCreate = async (directory = `${nfsHostRoot}/media`) => {
  renderPage();
  await screen.findByText("/photos");
  fireEvent.click(screen.getByTestId("sharing-add-button"));
  const dialog = within(screen.getByRole("dialog", { name: "Add share" }));
  fireEvent.change(dialog.getByRole("textbox", { name: "Share name" }), {
    target: { value: "media" },
  });
  const directoryField = dialog.getByRole("textbox", {
    name: "Host directory",
  });
  expect(directoryField).toHaveValue(nfsHostRoot);
  fireEvent.change(directoryField, {
    target: { value: directory },
  });
  return dialog;
};

test("creates a read-write export for all clients when the client field is blank", async () => {
  const dialog = await openCreate();
  fireEvent.click(dialog.getByTestId("sharing-submit-button"));
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/api/sharing/nfs/exports", {
      pseudo: "/media",
      path: `${nfsHostRoot}/media`,
      read_only: false,
      clients: [],
    });
  });
});

test("resolves a relative directory under the configured host root", async () => {
  const dialog = await openCreate("media/");
  fireEvent.click(dialog.getByTestId("sharing-submit-button"));
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/api/sharing/nfs/exports", {
      pseudo: "/media",
      path: `${nfsHostRoot}/media`,
      read_only: false,
      clients: [],
    });
  });
});

test("shows the configured host root when the directory is on an unmounted path", async () => {
  const dialog = await openCreate("/mnt/another-drive/media");
  fireEvent.click(dialog.getByTestId("sharing-submit-button"));
  expect(dialog.getByRole("alert")).toHaveTextContent(
    `This share must use a directory under ${nfsHostRoot}.`,
  );
  expect(post).not.toHaveBeenCalled();
});

test("shows a directory-specific error when the manager rejects the NFS export path", async () => {
  const dialog = await openCreate();
  post.mockImplementationOnce(() => ({
    execute: async () =>
      Response.json(
        {
          errors: [{ location: "body.path" }],
        },
        { status: 422 },
      ),
  }));
  fireEvent.click(dialog.getByTestId("sharing-submit-button"));
  expect(await dialog.findByRole("alert")).toHaveTextContent(
    `The sharing service could not open this directory under ${nfsHostRoot}.`,
  );
});

test("rejects a separator-only client field instead of granting all clients", async () => {
  const dialog = await openCreate();
  fireEvent.change(dialog.getByRole("textbox", { name: /Client addresses/ }), {
    target: { value: " , " },
  });
  fireEvent.click(dialog.getByTestId("sharing-submit-button"));
  expect(dialog.getByRole("alert")).toHaveTextContent("Check the entered values.");
});

test("opens export details from the inventory card", async () => {
  renderPage();
  fireEvent.click(await screen.findByRole("button", { name: /\/photos/ }));
  expect(screen.getByRole("dialog", { name: "/photos" })).toHaveTextContent("All clients");
});

test("offers the same details action in table view", async () => {
  renderPage();
  fireEvent.click(await screen.findByRole("button", { name: "Table" }));
  fireEvent.click(
    within(screen.getByTestId("sharing-table")).getByRole("button", {
      name: "Details",
    }),
  );
  expect(screen.getByRole("dialog", { name: "/photos" })).toHaveTextContent(
    `${nfsHostRoot}/photos`,
  );
});

test("lists the managed shares assigned to an enrolled account on the Users page", async () => {
  renderPage("/sharing/cifs");
  fireEvent.click(await screen.findByRole("link", { name: /Users/ }));
  const account = await screen.findByRole("row", { name: /alice/ });
  expect(account).toHaveTextContent("Documents");
});

test("enrolls accounts from a directly linked CIFS Users page", async () => {
  renderPage("/sharing/cifs/users");
  await screen.findByRole("rowheader", { name: "alice" });
  fireEvent.click(screen.getByTestId("sharing-enroll-button"));
  const dialog = within(screen.getByRole("dialog", { name: "Enroll SMB user" }));
  fireEvent.change(dialog.getByRole("textbox", { name: "Existing Unix username" }), {
    target: { value: "charlie" },
  });
  fireEvent.change(dialog.getByLabelText(/^SMB password/), {
    target: { value: "fixture-password" },
  });
  fireEvent.click(dialog.getByTestId("sharing-submit-button"));
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/api/sharing/cifs/users", {
      name: "charlie",
      password: "fixture-password",
    });
  });
});

test("adds a CIFS share using an enrolled user selected in the dialog", async () => {
  renderPage("/sharing/cifs/shares");
  await screen.findByText("Documents");
  fireEvent.click(screen.getByTestId("sharing-add-button"));
  const dialog = within(screen.getByRole("dialog", { name: "Add share" }));
  fireEvent.change(dialog.getByRole("textbox", { name: "Share name" }), {
    target: { value: "Media" },
  });
  const directoryField = dialog.getByRole("textbox", {
    name: "Host directory",
  });
  expect(directoryField).toHaveValue(cifsHostRoot);
  fireEvent.change(directoryField, {
    target: { value: `${cifsHostRoot}/media` },
  });
  fireEvent.mouseDown(dialog.getByRole("combobox", { name: "Allowed SMB users" }));
  fireEvent.click(await screen.findByRole("option", { name: "alice" }));
  fireEvent.click(dialog.getByTestId("sharing-submit-button"));
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/api/sharing/cifs/shares", {
      name: "Media",
      path: `${cifsHostRoot}/media`,
      read_only: false,
      guest: false,
      users: ["alice"],
    });
  });
});

test("adds a public CIFS share when no SMB users are enrolled", async () => {
  get.mockImplementationOnce(() => ({
    execute: async () =>
      Response.json({
        success: true,
        data: { shares: [], users: [], roots: ["/shares"] },
      }),
  }));
  renderPage("/sharing/cifs/shares");
  const addButton = screen.getByTestId("sharing-add-button");
  await waitFor(() => expect(addButton).toBeEnabled());
  fireEvent.click(addButton);
  const dialog = within(screen.getByRole("dialog", { name: "Add share" }));
  fireEvent.change(dialog.getByRole("textbox", { name: "Share name" }), {
    target: { value: "Public" },
  });
  fireEvent.change(dialog.getByRole("textbox", { name: "Host directory" }), {
    target: { value: "/shares/public" },
  });
  const submit = dialog.getByTestId("sharing-submit-button");
  expect(submit).toBeDisabled();
  fireEvent.click(dialog.getByLabelText("Public guest access"));
  fireEvent.click(submit);
  await waitFor(() => {
    expect(post).toHaveBeenCalledWith("/api/sharing/cifs/shares", {
      name: "Public",
      path: "/shares/public",
      read_only: false,
      guest: true,
      users: [],
    });
  });
});

/** Exposes the host directory outside the former mount in a protocol inventory. */
function stubHostDirectoryBrowsing(cifs: boolean) {
  const inventory = cifs ? { shares: [], users: [] } : { exports: [] };
  const host_root = cifs ? cifsHostRoot : nfsHostRoot;
  get.mockImplementationOnce(() => ({
    execute: async () =>
      Response.json({
        success: true,
        data: { ...inventory, roots: ["/shares"], host_root, source_browser: true },
      }),
  }));
  const files = vi.fn(async () =>
    Response.json([
      {
        path: "/testpool",
        name: "testpool",
        kind: "directory",
        size: null,
        owner: null,
        group: null,
        permissions: null,
        last_modified: null,
      },
    ]),
  );
  vi.stubGlobal("fetch", files);
  return files;
}

test.each([
  { protocol: "CIFS", route: "/sharing/cifs/shares", root: cifsHostRoot },
  { protocol: "NFS", route: "/sharing/nfs", root: nfsHostRoot },
])(
  "$protocol selects a folder using File Explorer inside the share root",
  async ({ route, root }) => {
    const request = vi.fn(async () =>
      Response.json([
        {
          path: `${root}/media`,
          name: "media",
          kind: "directory",
          size: null,
          owner: null,
          group: null,
          permissions: null,
          last_modified: null,
        },
      ]),
    );
    vi.stubGlobal("fetch", request);
    try {
      renderPage(route);
      const addButton = screen.getByTestId("sharing-add-button");
      await waitFor(() => expect(addButton).toBeEnabled());
      fireEvent.click(addButton);
      const editor = within(screen.getByRole("dialog", { name: "Add share" }));
      fireEvent.click(editor.getByRole("button", { name: "Browse folders" }));
      const picker = within(await screen.findByRole("dialog", { name: "Select folder" }));
      const folder = await picker.findByText("media");
      expect(request).toHaveBeenCalledWith(`/ls${root}`, expect.anything());
      expect(picker.queryByText("..")).not.toBeInTheDocument();
      fireEvent.click(folder, { detail: 1 });
      fireEvent.click(picker.getByRole("button", { name: "Select folder" }));
      expect(editor.getByRole("textbox", { name: "Host directory" })).toHaveValue(`${root}/media`);
      expect(post).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
    }
  },
);

test.each([
  { protocol: "CIFS", route: "/sharing/cifs/shares", directory: "media//2026" },
  { protocol: "NFS", route: "/sharing/nfs", directory: "../media" },
])("$protocol rejects invalid path syntax before submitting", async ({ route, directory }) => {
  renderPage(route);
  const addButton = screen.getByTestId("sharing-add-button");
  await waitFor(() => expect(addButton).toBeEnabled());
  fireEvent.click(addButton);
  const editor = within(screen.getByRole("dialog", { name: "Add share" }));
  const directoryField = editor.getByRole("textbox", {
    name: "Host directory",
  });
  fireEvent.change(directoryField, { target: { value: directory } });
  fireEvent.blur(directoryField);
  expect(directoryField).toHaveAttribute("aria-invalid", "true");
  expect(editor.getByRole("alert")).toHaveTextContent(
    "Use an absolute Unix path with single slashes",
  );
  expect(post).not.toHaveBeenCalled();
});

test("an ordinary CIFS user can change their SMB password from their own account row", async () => {
  get.mockImplementationOnce(() => ({
    execute: async () =>
      Response.json({
        success: true,
        data: { shares: [], users: ["alice"], roots: [] },
      }),
  }));
  renderPage("/sharing/cifs/users", false);
  const account = await screen.findByRole("row", { name: /alice/ });
  expect(screen.queryByTestId("sharing-enroll-button")).not.toBeInTheDocument();
  fireEvent.click(within(account).getByRole("button", { name: "Change password" }));
  const dialog = within(screen.getByRole("dialog", { name: "Change SMB password for alice" }));
  fireEvent.change(dialog.getByLabelText(/^New SMB password/), {
    target: { value: "fixture-password" },
  });
  fireEvent.change(dialog.getByLabelText(/^Confirm SMB password/), {
    target: { value: "different" },
  });
  fireEvent.click(dialog.getByTestId("sharing-password-submit"));
  expect(dialog.getByRole("alert")).toHaveTextContent("Passwords must match.");
  expect(put).not.toHaveBeenCalled();
  fireEvent.change(dialog.getByLabelText(/^Confirm SMB password/), {
    target: { value: "fixture-password" },
  });
  fireEvent.click(dialog.getByTestId("sharing-password-submit"));
  await waitFor(() => {
    expect(put).toHaveBeenCalledWith("/api/sharing/cifs/users/alice/password", {
      password: "fixture-password",
    });
  });
});

test("imports legacy NFS files and previews the candidate before download", async () => {
  renderPage();
  fireEvent.click(screen.getByRole("button", { name: "Import legacy configuration" }));
  const dialog = within(screen.getByRole("dialog", { name: "Import legacy configuration" }));
  const legacyExports = "/LiteNAS 192.168.0.0/16(rw,fsid=0)\n";
  const legacySettings = "[nfsd]\nhost=192.168.1.10\n";
  const exportFile = Object.assign(new File([legacyExports], "exports"), {
    text: async () => legacyExports,
  });
  const settingsFile = Object.assign(new File([legacySettings], "nfs.conf"), {
    text: async () => legacySettings,
  });
  fireEvent.change(dialog.getByLabelText(/^Exports file/), {
    target: { files: [exportFile] },
  });
  fireEvent.change(dialog.getByLabelText(/^NFS settings file/), {
    target: { files: [settingsFile] },
  });
  post.mockImplementationOnce(() => ({
    execute: async () =>
      Response.json({
        success: true,
        data: {
          config: 'EXPORT { Pseudo = "/"; }',
          notes: ["Review before cutover."],
        },
      }),
  }));
  fireEvent.submit(dialog.getByTestId("nfs-import-form"));
  expect(await dialog.findByRole("textbox", { name: "Ganesha configuration" })).toHaveValue(
    'EXPORT { Pseudo = "/"; }',
  );
  expect(dialog.getByRole("button", { name: "Download configuration" })).toBeVisible();
  expect(post).toHaveBeenCalledWith("/api/sharing/nfs/import", {
    bind_address: "",
    exports_format: "file",
    exports: legacyExports,
    nfs_conf: legacySettings,
  });
});

test.each([
  { protocol: "CIFS", route: "/sharing/cifs/shares", suffix: "cifs/shares" },
  { protocol: "NFS", route: "/sharing/nfs", suffix: "nfs/exports" },
])(
  "$protocol can browse and share /testpool outside the old mount",
  async ({ protocol, route, suffix }) => {
    const files = stubHostDirectoryBrowsing(protocol === "CIFS");
    try {
      renderPage(route);
      const addButton = screen.getByTestId("sharing-add-button");
      await waitFor(() => expect(addButton).toBeEnabled());
      fireEvent.click(addButton);
      const editor = within(screen.getByRole("dialog", { name: "Add share" }));
      fireEvent.change(editor.getByRole("textbox", { name: "Share name" }), {
        target: { value: "pool" },
      });
      fireEvent.click(editor.getByRole("button", { name: "Browse folders" }));
      const selector = within(await screen.findByRole("dialog", { name: "Select folder" }));
      fireEvent.click(await selector.findByText("testpool"), { detail: 1 });
      fireEvent.click(selector.getByRole("button", { name: "Select folder" }));
      expect(files).toHaveBeenCalledWith("/ls/", expect.anything());
      expect(editor.getByRole("textbox", { name: "Host directory" })).toHaveValue("/testpool");
      if (protocol === "CIFS") {
        fireEvent.click(editor.getByRole("checkbox", { name: "Public guest access" }));
      }
      fireEvent.click(editor.getByTestId("sharing-submit-button"));
      await waitFor(() =>
        expect(post).toHaveBeenCalledWith(
          `/api/sharing/${suffix}`,
          expect.objectContaining({ path: "/testpool" }),
        ),
      );
    } finally {
      vi.unstubAllGlobals();
    }
  },
);
