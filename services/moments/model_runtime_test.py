"""Verify moments-backend/IR-004 lazy loading and exact idle eviction boundaries."""

import threading
import unittest
import weakref
from unittest.mock import Mock, patch

import model_runtime


class ModelResources:
    """Stand in for weak-referenceable native session and tokenizer ownership."""


class ModelRuntimeTests(unittest.TestCase):
    """Exercise lifecycle invariants without weights, network, or a real idle wait."""

    def setUp(self):
        """Create an unloaded runtime with a controlled monotonic clock and timer."""
        self.clock = self.enterContext(patch("model_runtime.monotonic", return_value=100.0))
        self.timer = self.enterContext(patch("model_runtime.threading.Timer"))
        self.release = self.enterContext(patch("model_runtime.release_memory"))
        self.loader = Mock(side_effect=ModelResources)
        self.runtime = model_runtime.ModelRuntime("test", self.loader)
        self.addCleanup(self.runtime.close)

    def must_run(self):
        """Perform a successful action without retaining its model outside the runtime."""
        return self.runtime.run(lambda model: weakref.ref(model))

    def test_idle_timeout_is_five_minutes(self):
        """IR-004: the shared production inactivity threshold is exactly 300 seconds."""
        self.assertEqual(model_runtime.IDLE_SECONDS, 300)

    def test_construction_does_not_load(self):
        """IR-004: startup does not construct any ONNX sessions."""
        self.loader.assert_not_called()

    def test_construction_does_not_start_timer(self):
        """IR-004: an unused service does not start an eviction thread."""
        self.timer.assert_not_called()

    def test_first_task_loads(self):
        """IR-004: the first successful task constructs the model once."""
        self.must_run()
        self.loader.assert_called_once_with()

    def test_first_task_arms_idle_timer(self):
        """IR-004: completed inference schedules eviction at the production threshold."""
        self.must_run()
        self.timer.assert_called_once_with(300, self.runtime._expire)

    def test_tasks_reuse_model(self):
        """IR-004: subsequent work reuses the same cache before its deadline."""
        first = self.must_run()
        second = self.must_run()
        self.assertIs(first(), second())

    def test_does_not_expire_before_deadline(self):
        """IR-004: even just before five idle minutes the cache remains owned."""
        model = self.must_run()
        self.clock.return_value = 399.999
        self.runtime._expire()
        self.assertIsNotNone(model())

    def test_expires_at_deadline(self):
        """IR-004: exactly five idle minutes release the final model reference."""
        model = self.must_run()
        self.clock.return_value = 400.0
        self.runtime._expire()
        self.assertIsNone(model())

    def test_expiry_returns_native_memory(self):
        """IR-004: idle eviction invokes native allocator reclamation."""
        self.must_run()
        self.clock.return_value = 400.0
        self.runtime._expire()
        self.release.assert_called_once_with()

    def test_next_task_reloads_after_expiry(self):
        """IR-004: new work after idle unloading creates a fresh model."""
        self.must_run()
        self.clock.return_value = 400.0
        self.runtime._expire()
        self.must_run()
        self.assertEqual(self.loader.call_count, 2)

    def test_task_renews_idle_deadline(self):
        """IR-004: an old timer cannot unload a model used since it was scheduled."""
        model = self.must_run()
        self.clock.return_value = 1000.0
        self.must_run()
        self.clock.return_value = 1299.999
        self.runtime._expire()
        self.assertIsNotNone(model())

    def test_deadline_starts_after_inference(self):
        """IR-004: inference duration is not counted as inactivity."""
        def finish(_model):
            """Advance time beyond the original deadline during protected work."""
            self.clock.return_value = 2000.0

        model = self.must_run()
        self.runtime.run(finish)
        self.runtime._expire()
        self.assertIsNotNone(model())

    def test_eviction_waits_for_active_work(self):
        """IR-004: a timer firing during inference cannot release its resources."""
        attempted = threading.Event()
        evicted = threading.Event()

        def expire():
            """Try to evict from another thread while the action holds the lock."""
            attempted.set()
            self.runtime._expire()
            evicted.set()

        def infer(_model):
            """Wait until eviction contends with inference and observe its completion."""
            self.clock.return_value = 2000.0
            thread.start()
            if not attempted.wait(2):
                raise RuntimeError("eviction thread did not start")
            return evicted.wait(0.02)

        self.must_run()
        thread = threading.Thread(target=expire)
        try:
            result = self.runtime.run(infer)
        finally:
            thread.join(2)
        self.assertFalse(result)

    def test_close_releases_model(self):
        """IR-004: orderly service shutdown releases cached sessions."""
        model = self.must_run()
        self.runtime.close()
        self.assertIsNone(model())

    def test_closed_runtime_rejects_work(self):
        """IR-004: late work cannot resurrect a drained runtime."""
        self.runtime.close()
        with self.assertRaisesRegex(RuntimeError, "closed"):
            self.must_run()

    def test_disabling_offload_does_not_load(self):
        """IR-004: disabling the timer preserves lazy loading."""
        self.runtime.set_offload(False)
        self.loader.assert_not_called()

    def test_disabled_offload_retains_model(self):
        """IR-004: a disabled timer cannot evict even after its old deadline."""
        model = self.must_run()
        self.runtime.set_offload(False)
        self.clock.return_value = 10000.0
        self.runtime._expire()
        self.assertIsNotNone(model())

    def test_disabled_offload_does_not_schedule_timer(self):
        """IR-004: retained inference resources do not arm an eviction timer."""
        self.runtime.set_offload(False)
        self.must_run()
        self.timer.assert_not_called()

    def test_reenable_starts_fresh_interval(self):
        """IR-004: re-enabling grants warm resources a complete new idle period."""
        self.must_run()
        self.runtime.set_offload(False)
        self.clock.return_value = 10000.0
        self.runtime.set_offload(True)
        self.assertEqual(self.runtime._deadline, 10300.0)

    def test_repeated_policy_does_not_reset_timer(self):
        """IR-004: idempotent reconciliation must not postpone eviction."""
        self.must_run()
        self.clock.return_value = 1000.0
        self.runtime.set_offload(True)
        self.assertEqual(self.runtime._deadline, 400.0)

    def test_policy_rejects_non_boolean(self):
        """IR-004: string-shaped boolean values cannot alter runtime policy."""
        with self.assertRaisesRegex(ValueError, "boolean"):
            self.runtime.set_offload("false")

    def test_load_failure_can_be_retried(self):
        """IR-004: an unsuccessful load does not poison the lazy cache."""
        self.loader.side_effect = [RuntimeError("missing weights"), ModelResources()]
        with self.assertRaisesRegex(RuntimeError, "missing weights"):
            self.must_run()
        self.must_run()
        self.assertEqual(self.loader.call_count, 2)

    def test_reload_discards_old_model(self):
        """IR-004: explicit administrator reload releases the previous sessions."""
        model = self.must_run()
        self.runtime.reload()
        self.assertIsNone(model())

    def test_explicit_unload_releases_retained_model(self):
        """IR-005: explicit unload overrides the disabled inactivity timer."""
        self.runtime.set_offload(False)
        model = self.must_run()
        self.runtime.unload()
        self.assertIsNone(model())

    def test_explicit_unload_does_not_change_timer_policy(self):
        """IR-005: reloading after manual release retains the administrator policy."""
        self.runtime.set_offload(False)
        self.must_run()
        self.runtime.unload()
        self.must_run()
        self.timer.assert_not_called()

    def test_explicit_unload_reloads_on_next_task(self):
        """IR-005: release leaves the process ready for lazy inference."""
        self.must_run()
        self.runtime.unload()
        self.must_run()
        self.assertEqual(self.loader.call_count, 2)

    def test_explicit_unload_waits_for_inference(self):
        """IR-005: unload from another thread cannot interrupt active inference."""
        attempted = threading.Event()
        released = threading.Event()

        def unload():
            """Release the cache after acquiring inference ownership."""
            attempted.set()
            self.runtime.unload()
            released.set()

        def infer(_model):
            """Observe that an unload cannot finish while inference owns the cache."""
            thread.start()
            if not attempted.wait(2):
                raise RuntimeError("unload thread did not start")
            return released.wait(0.02)

        thread = threading.Thread(target=unload)
        try:
            result = self.runtime.run(infer)
        finally:
            thread.join(2)
        self.assertFalse(result)

    def test_upgrade_activates_without_cold_load(self):
        """IR-004: a verified upgrade can replace an unloaded cache directly."""
        self.runtime.replace(ModelResources(), Mock())
        self.must_run()
        self.loader.assert_not_called()

    def test_failed_upgrade_preserves_model(self):
        """IR-004: an activation failure leaves the previous model available."""
        model = self.must_run()
        with self.assertRaisesRegex(RuntimeError, "activation failed"):
            self.runtime.replace(ModelResources(), Mock(side_effect=RuntimeError("activation failed")))
        self.assertIs(self.must_run()(), model())


class IdleTimerTests(unittest.TestCase):
    """Check that the actual daemon timer invokes reclamation without another task."""

    def test_timer_reclaims_without_incoming_work(self):
        """IR-004: inactivity alone unloads resources while the process stays alive."""
        released = threading.Event()
        with (
            patch("model_runtime.IDLE_SECONDS", 0.01),
            patch("model_runtime.release_memory", side_effect=released.set),
        ):
            runtime = model_runtime.ModelRuntime("timer-test", ModelResources)
            try:
                runtime.run(lambda _model: None)
                self.assertTrue(released.wait(2))
            finally:
                runtime.close()


if __name__ == "__main__":
    unittest.main()
