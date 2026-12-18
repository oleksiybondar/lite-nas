import { afterEach, expect, test, vi } from "vitest";
import {
  addCollectionDirectory,
  cancelGalleryScan,
  changeCollectionFile,
  chooseGalleryThumbnailPath,
  createGallery,
  deleteGallery,
  galleryFiles,
  getGallery,
  getGalleryScan,
  latestGalleryScan,
  listActiveGalleryScans,
  listFriends,
  listFriendsPage,
  listGalleries,
  listGalleryMediaDetails,
  listKnownLocations,
  loadFriendAvatar,
  removeCollectionDirectory,
  removeFriend,
  saveFriend,
  saveGalleryThumbnail,
  shareGalleryByUsername,
  startGalleryScan,
  updateGallery,
} from "./moments-data";
import type { GalleryRecord } from "./schemas";

const gallery: GalleryRecord = {
  id: "00000000-0000-4000-8000-000000000001",
  type: "ALBUM",
  name: "Photos",
  description: "",
  ownerId: "alice",
  visibility: "PRIVATE",
  uploadDirectory: "/NASPool/Photos",
  wallRenderStrategy: "masonry",
  thumbnailImageUrl: null,
  thumbnailPath: null,
  createdAt: "2026-10-26T00:00:00Z",
  updatedAt: "2026-10-26T00:00:00Z",
};

const scan = {
  id: "00000000-0000-4000-8000-000000000002",
  galleryId: gallery.id,
  kind: "MEDIA",
  status: "PENDING",
  totalItems: null,
  processedItems: 0,
  successfulItems: 0,
  failedItems: 0,
  createdAt: "2026-10-26T00:00:00Z",
  startedAt: null,
  finishedAt: null,
  errorSummary: null,
  metadataStatus: { publishedItems: 0, metadataItems: 0, taggedItems: 0 },
};

afterEach(() => vi.unstubAllGlobals());

test("known locations request uses a validated prefix and page offset", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(
      new Response(JSON.stringify({ items: ["Málaga, Spain"], hasMore: true }), { status: 200 }),
    );
  vi.stubGlobal("fetch", fetchMock);
  await listKnownLocations("Mála", 25);
  expect(fetchMock.mock.calls[0][0]).toBe("/api/locations?prefix=M%C3%A1la&offset=25&limit=25");
});

test("active scan status uses the authenticated user-wide route", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ items: [] }), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await listActiveGalleryScans();
  expect(fetchMock.mock.calls[0][0]).toBe("/api/scans/active");
});

test("published gallery media details are loaded across metadata pages", async () => {
  const first = {
    items: [
      {
        path: "/NASPool/Photos/a.jpg",
        caption: "A cat",
        tags: [{ category: "OBJECT", value: "Cat" }],
      },
    ],
    total: 2,
    limit: 100,
    offset: 0,
  };
  const second = {
    items: [{ path: "/NASPool/Photos/b.jpg", caption: "A dog" }],
    total: 2,
    limit: 100,
    offset: 1,
  };
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify(first), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify(second), { status: 200 })),
  );
  expect(await listGalleryMediaDetails(gallery.id)).toEqual(
    new Map([
      ["/NASPool/Photos/a.jpg", { caption: "A cat", tags: [{ category: "OBJECT", value: "Cat" }] }],
      ["/NASPool/Photos/b.jpg", { caption: "A dog", tags: [] }],
    ]),
  );
});

test("published gallery captions request the selected language", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(
      new Response(JSON.stringify({ items: [], total: 0, limit: 100, offset: 0 }), { status: 200 }),
    );
  vi.stubGlobal("fetch", fetchMock);
  await listGalleryMediaDetails(gallery.id, "uk");
  expect(fetchMock.mock.calls[0][0]).toContain("lang=uk");
});

test("gallery delete uses the owner-only metadata route", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetchMock);
  await deleteGallery(gallery.id);
  expect({ path: fetchMock.mock.calls[0][0], method: fetchMock.mock.calls[0][1].method }).toEqual({
    path: `/api/galleries/${gallery.id}`,
    method: "DELETE",
  });
});

test("media scan start uses the owner gallery route", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify(scan), { status: 202 }));
  vi.stubGlobal("fetch", fetchMock);
  await startGalleryScan(gallery.id);
  expect({ path: fetchMock.mock.calls[0][0], method: fetchMock.mock.calls[0][1].method }).toEqual({
    path: `/api/galleries/${gallery.id}/scans`,
    method: "POST",
  });
});

// Requirements: moments-backend/FR-010. Missing avatar files do not reveal whether a login exists.
test("unknown and missing-avatar logins share the same avatar fallback", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(new Response("not found", { status: 404 }))
    .mockResolvedValueOnce(new Response("not found", { status: 404 }));
  vi.stubGlobal("fetch", fetchMock);
  const results = await Promise.all([
    loadFriendAvatar("not-a-real-account"),
    loadFriendAvatar("account-without-avatar"),
  ]);
  expect({ results, paths: fetchMock.mock.calls.map(([path]) => path) }).toEqual({
    results: [null, null],
    paths: [
      "/f/home/not-a-real-account/.lite-nas/avatar.image",
      "/f/home/account-without-avatar/.lite-nas/avatar.image",
    ],
  });
});

const friendFixture = {
  username: "not-a-real-account",
  firstName: "Not",
  lastName: "Found",
  nickname: "imaginary",
  createdAt: "2026-10-26T00:00:00Z",
  updatedAt: "2026-10-26T00:00:00Z",
};

// Requirements: moments-backend/FR-010. The list is returned from the private Moments store.
test("friend contacts list the saved usernames", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [friendFixture],
        metadata: { page: 1, size: 500, total_count: 1, total_pages: 1 },
      }),
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await expect(listFriends()).resolves.toEqual([friendFixture]);
});

test("paged friend search encodes server pagination and query parameters", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [],
        metadata: { page: 2, size: 12, total_count: 13, total_pages: 2 },
      }),
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await listFriendsPage(2, 12, "ari example");
  expect(fetchMock.mock.calls[0][0]).toBe("/api/friends?page=2&size=12&q=ari+example");
});

// Requirements: moments-backend/FR-010. Saving a friend does not perform a user lookup.
test("saving an unknown friend login sends only user-entered contact details", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetchMock);
  await saveFriend({
    username: friendFixture.username,
    firstName: friendFixture.firstName,
    lastName: friendFixture.lastName,
    nickname: friendFixture.nickname,
  });
  expect(fetchMock.mock.calls[0][1]).toMatchObject({
    method: "PUT",
    body: JSON.stringify({ firstName: "Not", lastName: "Found", nickname: "imaginary" }),
  });
});

// Requirements: moments-backend/FR-010. Saved contacts can be removed.
test("friend contact removal accepts the bodyless success response", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetchMock);
  await expect(removeFriend("bob")).resolves.toBeUndefined();
  expect({ path: fetchMock.mock.calls[0][0], method: fetchMock.mock.calls[0][1].method }).toEqual({
    path: "/api/friends/bob",
    method: "DELETE",
  });
});

test("media scan history reads the latest owner job", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ items: [scan] })));
  vi.stubGlobal("fetch", fetchMock);
  await latestGalleryScan(gallery.id);
  expect(fetchMock.mock.calls[0][0]).toBe(`/api/galleries/${gallery.id}/scans?limit=1&kind=MEDIA`);
});

test("caption scan history reads only caption jobs", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ items: [] })));
  vi.stubGlobal("fetch", fetchMock);
  await latestGalleryScan(gallery.id, "CAPTION");
  expect(fetchMock.mock.calls[0][0]).toBe(
    `/api/galleries/${gallery.id}/scans?limit=1&kind=CAPTION`,
  );
});

test("media scan polling reads a validated job", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify(scan))));
  await expect(getGalleryScan(scan.id)).resolves.toMatchObject({ id: scan.id, status: "PENDING" });
});

test("media scan cancellation uses the same-user job route", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify(scan)));
  vi.stubGlobal("fetch", fetchMock);
  await cancelGalleryScan(scan.id);
  expect({ path: fetchMock.mock.calls[0][0], method: fetchMock.mock.calls[0][1].method }).toEqual({
    path: `/api/scans/${scan.id}`,
    method: "DELETE",
  });
});

test("gallery feed requests the owner's paged backend results", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [gallery],
        metadata: { page: 2, size: 20, total_count: 21, total_pages: 2 },
      }),
      { status: 200 },
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await listGalleries(2, "alice");
  expect(fetchMock.mock.calls[0][0]).toBe("/api/galleries?page=2&size=50&lang=en&ownerId=alice");
});

test("gallery feed sends the selected Ukrainian language", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [],
        metadata: { page: 1, size: 50, total_count: 0, total_pages: 0 },
      }),
      { status: 200 },
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await listGalleries(1, undefined, {}, { lang: "uk" });
  expect(fetchMock.mock.calls[0][0]).toBe("/api/galleries?page=1&size=50&lang=uk");
});

test("gallery search sends semantic preview options including a zero threshold", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [],
        metadata: { page: 1, size: 50, total_count: 0, total_pages: 0 },
      }),
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await listGalleries(
    1,
    undefined,
    { q: "dog" },
    {
      searchMode: "semantic",
      searchThreshold: 0,
      includeLiteral: true,
    },
  );
  expect(fetchMock.mock.calls[0][0]).toBe(
    "/api/galleries?page=1&size=50&lang=en&searchMode=semantic&searchThreshold=0&includeLiteral=true&q=dog",
  );
});

test("gallery detail sends the selected Danish language", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify(gallery), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await getGallery(gallery.id, "da");
  expect(fetchMock.mock.calls[0][0]).toBe(`/api/galleries/${gallery.id}?lang=da`);
});

test("gallery search validates linked galleries on an image match", async () => {
  const link = { id: gallery.id, name: gallery.name, type: gallery.type, ownerId: gallery.ownerId };
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          items: [gallery],
          metadata: { page: 1, size: 20, total_count: 1, total_pages: 1 },
          matchingMedia: {
            items: [
              {
                galleryId: gallery.id,
                linkedGalleries: [link],
                path: "/NASPool/Photos/dog.jpg",
                mediaType: "IMAGE",
                width: 640,
                height: 480,
                livePhotoPath: null,
                caption: "A dog on a sofa",
                tags: [],
              },
            ],
            total: 1,
            limit: 50,
            offset: 0,
          },
        }),
      ),
    ),
  );
  const result = await listGalleries(1, undefined, { q: "dog" });
  expect(result.matchingMedia?.items[0]?.linkedGalleries).toEqual([link]);
});

test("image results use their own pagination offset", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [],
        metadata: { page: 1, size: 20, total_count: 0, total_pages: 0 },
      }),
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await listGalleries(1, undefined, { q: "dog" }, { mediaOffset: 50 });
  expect(fetchMock.mock.calls[0][0]).toBe(
    "/api/galleries?page=1&size=50&lang=en&mediaOffset=50&q=dog",
  );
});

test("gallery search sends supported filters to the backend", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [],
        metadata: { page: 1, size: 20, total_count: 0, total_pages: 0 },
      }),
      { status: 200 },
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await listGalleries(1, undefined, { q: "beach", type: "ALBUM", visibility: "PUBLIC" });
  expect(fetchMock.mock.calls[0][0]).toBe(
    "/api/galleries?page=1&size=50&lang=en&q=beach&type=ALBUM&visibility=PUBLIC",
  );
});

test("gallery search sends media choices as repeated query values", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        items: [],
        metadata: { page: 1, size: 20, total_count: 0, total_pages: 0 },
      }),
      { status: 200 },
    ),
  );
  vi.stubGlobal("fetch", fetchMock);
  await listGalleries(1, undefined, { mediaType: ["IMAGE", "VIDEO"] });
  expect(fetchMock.mock.calls[0][0]).toBe(
    "/api/galleries?page=1&size=50&lang=en&mediaType=IMAGE&mediaType=VIDEO",
  );
});

test("gallery search rejects duplicate media choices before transport", async () => {
  vi.stubGlobal("fetch", vi.fn());
  await expect(listGalleries(1, undefined, { mediaType: ["IMAGE", "IMAGE"] })).rejects.toThrow();
});

test("album media comes from its configured File Service directory", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify([
          {
            path: "/NASPool/Photos/a.jpg",
            name: "a.jpg",
            kind: "file",
            size: null,
            owner: null,
            group: null,
            permissions: null,
            last_modified: null,
          },
        ]),
        { status: 200 },
      ),
    ),
  );
  await expect(galleryFiles(gallery, new AbortController().signal)).resolves.toEqual([
    "/NASPool/Photos/a.jpg",
  ]);
});

test("creating an album validates its source directory before transport", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(
    createGallery({ type: "ALBUM", name: "Photos", uploadDirectory: "relative" }),
  ).rejects.toThrow();
});

test("adding media uses the collection file-reference route", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await changeCollectionFile(gallery.id, "/NASPool/Photos/a.jpg", true);
  expect({ path: fetchMock.mock.calls[0][0], method: fetchMock.mock.calls[0][1].method }).toEqual({
    path: `/api/collections/${gallery.id}/files`,
    method: "POST",
  });
});

test("editing a gallery validates metadata before the patch request", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(
    updateGallery(gallery.id, {
      name: "Photos",
      description: "x".repeat(4001),
      visibility: "PRIVATE",
    }),
  ).rejects.toThrow();
});

test("owner layout changes are sent to the gallery metadata API", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify(gallery), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await updateGallery(gallery.id, {
    name: gallery.name,
    description: gallery.description,
    visibility: gallery.visibility,
    wallRenderStrategy: "grid",
  });
  expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({
    name: gallery.name,
    description: gallery.description,
    visibility: gallery.visibility,
    wallRenderStrategy: "grid",
  });
});

test("sharing by username uses the resolver route", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ userId: "1002" }), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await shareGalleryByUsername(gallery.id, "oleksiybondar");
  expect({ path: fetchMock.mock.calls[0][0], body: fetchMock.mock.calls[0][1].body }).toEqual({
    path: `/api/galleries/${gallery.id}/shares`,
    body: JSON.stringify({ username: "oleksiybondar" }),
  });
});

test("adding a folder uses the collection directory route", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await addCollectionDirectory(gallery.id, "/NASPool/Photos");
  expect({ path: fetchMock.mock.calls[0][0], method: fetchMock.mock.calls[0][1].method }).toEqual({
    path: `/api/collections/${gallery.id}/directories`,
    method: "POST",
  });
});

test("removing an album folder uses the collection directory route", async () => {
  const fetchMock = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  await removeCollectionDirectory(gallery.id, "/NASPool/Photos");
  expect({ path: fetchMock.mock.calls[0][0], method: fetchMock.mock.calls[0][1].method }).toEqual({
    path: `/api/collections/${gallery.id}/directories`,
    method: "DELETE",
  });
});

test("removing an album folder rejects a relative path before transport", async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
  await expect(removeCollectionDirectory(gallery.id, "Photos")).rejects.toThrow();
});

test("saving a generated cover uploads the image bytes to the gallery", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify(gallery), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  const image = new Blob(["png"], { type: "image/png" });
  await saveGalleryThumbnail(gallery.id, image);
  expect({
    path: fetchMock.mock.calls[0][0],
    method: fetchMock.mock.calls[0][1].method,
    contentType: fetchMock.mock.calls[0][1].headers["Content-Type"],
    body: fetchMock.mock.calls[0][1].body,
  }).toEqual({
    path: `/api/galleries/${gallery.id}/thumbnail/image`,
    method: "PUT",
    contentType: "image/png",
    body: image,
  });
});

test("a 20 MiB cover passes browser validation", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify(gallery), { status: 200 }));
  vi.stubGlobal("fetch", fetchMock);
  const image = new Blob([new Uint8Array(20 * 1024 * 1024)], { type: "image/png" });
  await saveGalleryThumbnail(gallery.id, image);
  expect(fetchMock).toHaveBeenCalledOnce();
});

test("a cover above 20 MiB is rejected before transport", async () => {
  const image = new Blob([new Uint8Array(20 * 1024 * 1024 + 1)], { type: "image/png" });
  await expect(saveGalleryThumbnail(gallery.id, image)).rejects.toThrow("up to 20 MB");
});

test("selecting a NAS image persists its path through gallery metadata", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ ...gallery, thumbnailPath: "/home/Photos/cover.jpg" }), {
      status: 200,
    }),
  );
  vi.stubGlobal("fetch", fetchMock);
  await chooseGalleryThumbnailPath(gallery.id, "/home/Photos/cover.jpg");
  expect(fetchMock.mock.calls[0][1].body).toBe(
    JSON.stringify({ thumbnailPath: "/home/Photos/cover.jpg" }),
  );
});
