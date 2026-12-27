package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"lite-nas/shared/browserauth"
	contract "lite-nas/shared/contracts/moments"
)

// mustModelQueueFixture creates queue state without starting asynchronous production workers.
func mustModelQueueFixture(t *testing.T, enabled bool) (*scanManager, *modelTestClient) {
	t.Helper()
	_, settings, _, _ := mustSettingsRouter(t, []string{"admin"})
	value := "false"
	if enabled {
		value = "true"
	}
	settings.modes.Store(contract.SingleBackgroundModelSetting, value)
	for _, service := range auxiliarySettings[:3] {
		settings.modes.Store(service.name, "local")
	}
	client := &modelTestClient{}
	manager := newScanManager(nil, authStub{}, fileServiceClient{}, &cityIndex{settings: settings, messaging: client})
	manager.allowParallel = true
	return manager, client
}

// mustPrepareModelSwitch runs an expected-successful queue model handoff.
func mustPrepareModelSwitch(t *testing.T, manager *scanManager, kind string) {
	t.Helper()
	if err := manager.prepareBackgroundModel(t.Context(), kind); err != nil {
		t.Fatal(err)
	}
}

func TestSingleBackgroundModelWorkerSwitch(t *testing.T) {
	// moments-backend/IR-005: switches release the old worker before accepting the next one.
	manager, client := mustModelQueueFixture(t, true)
	manager.recordBackgroundModel("CAPTION")
	mustPrepareModelSwitch(t, manager, "VECTOR")
	if strings.Join(client.subjects, ",") != "moments.captions.rpc.unload" {
		t.Fatalf("handoff RPCs = %v", client.subjects)
	}
}

func TestSingleBackgroundModelReusesSameWorker(t *testing.T) {
	manager, client := mustModelQueueFixture(t, true)
	manager.recordBackgroundModel("CAPTION")
	mustPrepareModelSwitch(t, manager, "CAPTION")
	if len(client.subjects) != 0 {
		t.Fatalf("same-worker handoff unloaded model: %v", client.subjects)
	}
}

func TestSingleBackgroundModelIgnoresMedia(t *testing.T) {
	manager, client := mustModelQueueFixture(t, true)
	manager.recordBackgroundModel("CAPTION")
	mustPrepareModelSwitch(t, manager, "MEDIA")
	manager.recordBackgroundModel("MEDIA")
	mustPrepareModelSwitch(t, manager, "VECTOR")
	if strings.Join(client.subjects, ",") != "moments.captions.rpc.unload" {
		t.Fatalf("media interrupted model tracking: %v", client.subjects)
	}
}

func TestSingleBackgroundModelDisabledDoesNotUnload(t *testing.T) {
	manager, client := mustModelQueueFixture(t, false)
	manager.recordBackgroundModel("CAPTION")
	mustPrepareModelSwitch(t, manager, "VECTOR")
	if len(client.subjects) != 0 {
		t.Fatalf("disabled policy unloaded model: %v", client.subjects)
	}
}

func TestSingleBackgroundModelReenabledReleasesPriorWorkers(t *testing.T) {
	manager, client := mustModelQueueFixture(t, false)
	manager.recordBackgroundModel("CAPTION")
	manager.recordBackgroundModel("TRANSLATION")
	manager.places.settings.modes.Store(contract.SingleBackgroundModelSetting, "true")
	mustPrepareModelSwitch(t, manager, "VECTOR")
	if strings.Join(client.subjects, ",") != "moments.captions.rpc.unload,moments.translate.rpc.unload" {
		t.Fatalf("reenabled policy handoff RPCs = %v", client.subjects)
	}
}

func TestSingleBackgroundModelFailureRetainsOwnership(t *testing.T) {
	manager, client := mustModelQueueFixture(t, true)
	manager.recordBackgroundModel("CAPTION")
	client.unloadError = errors.New("worker unavailable")
	if err := manager.prepareBackgroundModel(t.Context(), "VECTOR"); err == nil {
		t.Fatal("accepted failed model handoff")
	}
	client.unloadError = nil
	mustPrepareModelSwitch(t, manager, "VECTOR")
	if len(client.subjects) != 2 {
		t.Fatalf("failed handoff was not retried: %v", client.subjects)
	}
}

func TestSingleBackgroundModelSerializesModelTasks(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{true: "enabled", false: "disabled"}[enabled], func(t *testing.T) {
			manager, _ := mustModelQueueFixture(t, enabled)
			manager.active["first-gallery"] = &activeScan{kind: "CAPTION"}
			manager.queue = []queuedTask{{job: scanJob{ID: "next", GalleryID: "second-gallery", Kind: "VECTOR"}}}
			_, ok := manager.peekQueuedTask(nil)
			if ok == enabled {
				t.Fatalf("model task available = %v, single background model = %v", ok, enabled)
			}
		})
	}
}

func TestSingleBackgroundModelAllowsMediaAlongsideModel(t *testing.T) {
	for _, test := range []struct{ active, queued string }{
		{"CAPTION", "MEDIA"}, {"MEDIA", "CAPTION"},
	} {
		t.Run(test.active+"-"+test.queued, func(t *testing.T) {
			manager, _ := mustModelQueueFixture(t, true)
			manager.active["first-gallery"] = &activeScan{kind: test.active}
			manager.queue = []queuedTask{{job: scanJob{GalleryID: "second-gallery", Kind: test.queued}}}
			if _, ok := manager.peekQueuedTask(nil); !ok {
				t.Fatal("media processing was included in model serialization")
			}
		})
	}
}

func TestSingleBackgroundModelHandoffWaitsForActiveTasks(t *testing.T) {
	manager, client := mustModelQueueFixture(t, true)
	manager.recordBackgroundModel("CAPTION")
	manager.active["active"] = &activeScan{kind: "CAPTION"}
	if err := manager.prepareBackgroundModel(t.Context(), "VECTOR"); err == nil {
		t.Fatal("accepted handoff with an active model task")
	}
	if len(client.subjects) != 0 {
		t.Fatalf("unloaded an active model task: %v", client.subjects)
	}
}

func TestTaskWorkerMapping(t *testing.T) {
	for kind, want := range map[string]string{
		"CAPTION": "captions", "VECTOR": "vectors", "TRANSLATION": "translate", "MEDIA": "media",
	} {
		t.Run(kind, func(t *testing.T) {
			if actual := taskWorker(kind); actual != want {
				t.Fatalf("worker = %q, want %q", actual, want)
			}
		})
	}
}

// TestModelQueueRestoresUnfinishedJobs verifies persisted model work returns after an API restart.
func TestModelQueueRestoresUnfinishedJobs(t *testing.T) {
	for _, test := range []struct{ table, kind string }{
		{"vector_scan_jobs", "VECTOR"},
		{"translation_scan_jobs", "TRANSLATION"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "moments.db")
			store, err := openGalleryStore(path)
			if err != nil {
				t.Fatal(err)
			}
			router := newRouterWithStore(authStub{session: browserauth.Session{UserID: "alice"}}, "", store)
			galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
			_, err = store.db.Exec(`INSERT INTO `+test.table+`(id,gallery_id,requested_by,triggered_by,kind,status,created_at) VALUES(?,?,?,?,?,?,?)`, "job", galleryID, "alice", "alice", test.kind, "RUNNING", timestamp())
			if err != nil {
				t.Fatal(err)
			}
			if err := store.close(); err != nil {
				t.Fatal(err)
			}
			store, err = openGalleryStore(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.close() })
			manager := newScanManager(store, authStub{}, fileServiceClient{})
			if err := manager.resumeModelJobs(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(manager.queue) != 1 || manager.queue[0].job.ID != "job" {
				t.Fatalf("restored queue = %+v", manager.queue)
			}
		})
	}
}

// TestEmptyCaptionQueueSurvivesRestart keeps a grant-free job visible after recovery.
func TestEmptyCaptionQueueSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "moments.db")
	store, err := openGalleryStore(path)
	if err != nil {
		t.Fatal(err)
	}
	router := newRouterWithStore(authStub{session: browserauth.Session{UserID: "alice"}}, "", store)
	galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	job := scanJob{ID: "job", GalleryID: galleryID, Kind: "CAPTION", CreatedAt: timestamp()}
	if _, err := store.db.Exec(`INSERT INTO media_scan_jobs(id,gallery_id,requested_by,kind,status,created_at) VALUES(?,?,?,?,?,?)`, job.ID, galleryID, "alice", job.Kind, "PENDING", job.CreatedAt); err != nil {
		t.Fatal(err)
	}
	manager := newScanManager(store, authStub{}, fileServiceClient{})
	if err := manager.saveCaptionGrant(t.Context(), job, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := store.close(); err != nil {
		t.Fatal(err)
	}
	store, err = openGalleryStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.close() })
	manager = newScanManager(store, authStub{}, fileServiceClient{})
	if err := manager.resumeGrantJobs(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(manager.queue) != 1 || manager.queue[0].job.ID != job.ID {
		t.Fatalf("restored queue = %+v", manager.queue)
	}
}
