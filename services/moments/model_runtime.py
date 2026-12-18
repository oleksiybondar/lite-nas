"""Share lazy model ownership and idle memory reclamation across AI workers."""

import ctypes
import gc
import logging
import threading
from collections.abc import Callable
from time import monotonic
from typing import Generic, TypeVar

Model = TypeVar("Model")
Result = TypeVar("Result")
IDLE_SECONDS = 30 * 60


def release_memory() -> None:
    """Collect unreachable model objects and return free glibc pages to Linux."""
    gc.collect()
    ctypes.CDLL("libc.so.6").malloc_trim(0)


class ModelRuntime(Generic[Model]):
    """Own one lazy model cache, serializing inference, replacement, and eviction."""

    def __init__(self, name: str, loader: Callable[[], Model]):
        """Record a service loader without loading weights or starting threads."""
        self._name = name
        self._loader = loader
        self._model: Model | None = None
        self._lock = threading.RLock()
        self._timer: threading.Timer | None = None
        self._deadline = 0.0
        self._closed = False
        self._offload_enabled = True

    def set_offload(self, enabled: bool) -> None:
        """Apply policy without loading; re-enabling starts a fresh idle interval."""
        if not isinstance(enabled, bool):
            raise ValueError("offload enabled must be boolean")
        with self._lock:
            if self._closed:
                raise RuntimeError("model runtime is closed")
            if self._offload_enabled == enabled:
                return
            self._offload_enabled = enabled
            self._cancel_timer()
            if enabled:
                self._schedule_expiry()

    def run(self, action: Callable[[Model], Result]) -> Result:
        """Run validated work off the event loop; idle time starts after completion."""
        with self._lock:
            if self._closed:
                raise RuntimeError("model runtime is closed")
            self._cancel_timer()
            try:
                if self._model is None:
                    self._model = self._loader()
                    logging.info("%s model loaded", self._name)
                return action(self._model)
            finally:
                self._schedule_expiry()

    def reload(self) -> None:
        """Explicitly discard and reload weights after any active inference."""
        with self._lock:
            self._discard()
            self.run(lambda _model: None)

    def unload(self) -> None:
        """Release cached resources after active work, preserving policy and lazy reuse."""
        with self._lock:
            if self._closed:
                raise RuntimeError("model runtime is closed")
            self._cancel_timer()
            self._discard()

    def replace(self, model: Model, activate: Callable[[], None]) -> None:
        """Activate a verified upgrade under the inference lock, then own its cache."""
        with self._lock:
            if self._closed:
                raise RuntimeError("model runtime is closed")
            activate()
            self._cancel_timer()
            self._discard()
            self._model = model
            self._schedule_expiry()

    def close(self) -> None:
        """Stop eviction and release weights after transport work has drained."""
        with self._lock:
            self._closed = True
            self._cancel_timer()
            self._discard()

    def _cancel_timer(self) -> None:
        """Cancel the owned timer; an already-running callback rechecks the deadline."""
        if self._timer is not None:
            self._timer.cancel()
            self._timer = None

    def _schedule_expiry(self) -> None:
        """Arm one daemon timer only when this runtime owns model resources."""
        if self._model is None or not self._offload_enabled:
            return
        self._deadline = monotonic() + IDLE_SECONDS
        self._timer = threading.Timer(IDLE_SECONDS, self._expire)
        self._timer.daemon = True
        self._timer.start()

    def _expire(self) -> None:
        """Release idle resources without interrupting inference or renewed activity."""
        with self._lock:
            if self._closed or not self._offload_enabled or monotonic() < self._deadline:
                return
            self._timer = None
            try:
                self._discard()
            except Exception:
                logging.exception("%s model memory reclamation failed", self._name)

    def _discard(self) -> None:
        """Drop all owned sessions/tokenizers and reclaim their unused native pages."""
        if self._model is not None:
            self._model = None
            release_memory()
            logging.info("%s model unloaded", self._name)
