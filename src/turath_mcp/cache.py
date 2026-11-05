"""Lightweight in-memory TTL cache with no extra dependencies."""

import time


class TTLCache:
    def __init__(self, default_ttl: int = 300, maxsize: int = 4096):
        self._ttl = default_ttl
        self._max = maxsize
        self._store: dict[str, tuple[float, object]] = {}
        self.hits = 0
        self.misses = 0

    def get(self, key: str):
        item = self._store.get(key)
        if item is None:
            self.misses += 1
            return None
        exp, val = item
        if exp < time.monotonic():
            self._store.pop(key, None)
            self.misses += 1
            return None
        self.hits += 1
        return val

    def set(self, key: str, value: object, ttl: int | None = None):
        if len(self._store) >= self._max:
            # drop the oldest 10% of entries to keep memory bounded
            for k in list(self._store)[: max(1, self._max // 10)]:
                del self._store[k]
        self._store[key] = (time.monotonic() + (ttl if ttl is not None else self._ttl), value)

    def stats(self) -> dict:
        return {"entries": len(self._store), "hits": self.hits, "misses": self.misses}
