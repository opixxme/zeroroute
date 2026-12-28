# ZeroRoute 1.5.91 — Recent errors

Lanjutan [sinkronisasi 1.5.90](ROADMAP-1.5.90.md), [PR #1](https://github.com/opixxme/zeroroute/pull/1) ke `main`. Branch tetap `sync/zeroroute-1.5.90`, awal tahap ini `7a282911`. Acuan nama provider: `decolua/9router@e6214d7`, `src/app/api/usage/providers/route.js` (node kustom lebih dahulu, lalu katalog dan alias).

Jika sesi atau provider terputus: cek `git status -sb`, `git log --oneline 7a282911..HEAD`, `git diff` dan [CI](https://github.com/opixxme/zeroroute/pull/1/checks). Lanjut dari kotak kosong pertama. Jangan mengulang cherry-pick 1.5.90.

- [x] Versi 1.5.91 di VERSION, updater dan version.json.
- [x] Ambil 100 kegagalan terakhir dalam 24 jam memakai indeks parsial. Tampilkan lima grup terbaru berdasarkan ID provider, koneksi, model dan status HTTP. Jumlah berlaku untuk sampel ini. Pencocokan nama mengabaikan kapitalisasi hanya jika hasil tunggal. Provider yang tidak dikenal tetap menampilkan ID tanpa tautan.
- [x] Tautan ke provider dan log terbaru, label koneksi, waktu relatif, ringkasan HTTP baku. Pesan mentah hanya di detail log. Metadata JSON rusak atau di atas 256 KiB dilewati; jika data status tidak tersedia tampilkan `Request failed`.
- [ ] Verifikasi tes, ukuran build dan navigasi desktop/seluler dengan data sementara.
- [ ] Periksa CI pada commit terbaru, termasuk race detector dan `TestApiKeysEndpoints` (cleanup direktori sementara gagal pada `7a282911`). Tunggu review sebelum merge. Tag dan deploy terpisah.

## Berikutnya

- 1.5.92: filter periode dan panduan tindakan per jenis error. Ukur biaya kueri sebelum memperluas sampel.
- 1.5.93: status pemulihan per koneksi dan model, ringkasan kesehatan dan tes koneksi manual. Jangan mengirim probe otomatis dari dashboard.
