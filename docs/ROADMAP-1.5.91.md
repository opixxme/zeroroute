# ZeroRoute 1.5.91 — Recent errors

Lanjutan [sinkronisasi 1.5.90](ROADMAP-1.5.90.md), [PR #1](https://github.com/opixxme/zeroroute/pull/1) ke `main`. Branch tetap `sync/zeroroute-1.5.90`, awal tahap ini `7a282911`. Acuan nama provider: `decolua/9router@e6214d7`, `src/app/api/usage/providers/route.js` (node kustom lebih dahulu, lalu katalog dan alias).

Jika sesi atau provider terputus: cek `git status -sb`, `git log --oneline 7a282911..HEAD`, `git diff` dan [CI](https://github.com/opixxme/zeroroute/pull/1/checks). Lanjut dari kotak kosong pertama. Jangan mengulang cherry-pick 1.5.90.

- [x] Versi 1.5.91 di VERSION, updater dan version.json.
- [x] Ambil 100 kegagalan terakhir dalam 24 jam memakai indeks parsial. Tampilkan lima grup terbaru berdasarkan ID provider, koneksi, model dan status HTTP. Jumlah berlaku untuk sampel ini. Pencocokan nama mengabaikan kapitalisasi hanya jika hasil tunggal. Provider yang tidak dikenal tetap menampilkan ID tanpa tautan.
- [x] Tautan ke provider dan log terbaru, label koneksi, waktu relatif, ringkasan HTTP baku. Pesan mentah hanya di detail log. Metadata JSON rusak atau di atas 256 KiB dilewati; jika data status tidak tersedia tampilkan `Request failed`.
- [x] 1.205 tes frontend dan tiga tes SQLite Recent errors lulus. Build web 11 MiB; aset yang dikompresi 3.245 KB menjadi 801 KB Brotli / 958 KB gzip. JS terbesar: AnalyticsView 436 KB dan ConnectionsView 347 KB.
- [x] Ukur kueri SQLite in-memory (100 ribu baris sintetis, 1% gagal): median lama 0,021 ms, baru 2,134 ms. Pertahankan batas 100 kegagalan; angka ini belum mengukur latensi gateway produksi.
- [x] `go test ./web/...` lulus. Tes API keys, provider thinking mode dan `TestRecordAudit*` lulus 10 putaran dengan `ZROUTERX_BLOCK_NET=1` setelah perubahan router tes.
- [x] Chrome lokal, SQLite sementara, lebar 1440 dan 390 px: Wildy.ai dan DeepSeek tampil, dua error 429 dikelompokkan, tautan Wildy.ai mempertahankan kapitalisasi ID, dan View log membuka detail `recent/log-1` (HTTP 200). Katalog model yang belum disinkronkan mengembalikan 404 sesuai kontrak. Login tanpa cache: 690.777 byte, 15 permintaan per ukuran, waktu muat 2.059 ms dan 437 ms. Tidak memakai kredensial provider nyata.
- [x] [CI 4f98157b](https://github.com/opixxme/zeroroute/actions/runs/52288342195): 8/8 lulus, termasuk race detector. `make build` dan `make vet-svelte` lokal lulus (56 diagnostik lama, nol pengenal tidak terdefinisi). Pembersihan direktori sementara sebelumnya gagal di `TestApiKeysEndpoints` pada `7a282911` dan `TestHandleUpdateSettings_ProviderThinkingMode` pada `e01c2914`. Router tes kini menjalankan audit secara sinkron agar penulisan selesai sebelum SQLite ditutup. Produksi tetap asinkron.
- [x] [CI akhir PR](https://github.com/opixxme/zeroroute/actions/runs/52294241744) lulus 8/8 pada `4cab0e4a`; merge ke `main` pada `db72867b`.
- Ikuti [standar rilis](RELEASE.md). Lanjutkan dari tag `v1.5.91`, periksa [publikasi](https://github.com/opixxme/zeroroute/releases/tag/v1.5.91) dan lihat catatan deployment di [PR #1](https://github.com/opixxme/zeroroute/pull/1) sebelum mengulang pemasangan.

## Berikutnya

- 1.5.92: filter periode dan panduan tindakan per jenis error. Ukur biaya kueri sebelum memperluas sampel.
- 1.5.93: status pemulihan per koneksi dan model, ringkasan kesehatan dan tes koneksi manual. Jangan mengirim probe otomatis dari dashboard.
