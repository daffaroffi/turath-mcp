# Berkontribusi di turath-mcp

## Persiapan

```bash
uv sync
uv run python benchmarks/bench.py   # verifikasi ke API live
```

Butuh Python ≥ 3.10 dan akses jaringan ke `api.turath.io`.

## Laporan bug

Sertakan: tool + argumen yang dipakai, teks error `{"ok": false, ...}`,
dan output `turath_status` (statistik cache + keterjangkauan API).

## Pull request

- Satu PR satu keperluan; jaga payload search tetap ramping
  (teks penuh tidak boleh masuk ke `turath_search`).
- Knob env baru wajib masuk tabel konfigurasi di README.
- Perubahan perilaku endpoint wajib melampirkan hasil `benchmarks/bench.py`.
- Update `CHANGELOG.md` di bawah seksi `Unreleased`.
