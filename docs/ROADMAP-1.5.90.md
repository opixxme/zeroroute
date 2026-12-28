# ZeroRoute 1.5.90 — catatan lanjut kerja (28 Desember 2026)

Branch `sync/zeroroute-1.5.90`, worktree `~/zeroroute-sync-1590`, baseline `origin/main` di `f11a58ab` (1.5.83). Dokumen lokal di `~/zeroroute/ROADMAP.md` dan dua audit belum dilacak Git; biarkan utuh. Gunakan dokumen ini untuk batch sekarang.

Jika provider terputus: baca `git status -sb`, `git log --oneline f11a58ab..HEAD` dan `git diff` di worktree tersebut. Cocokkan trailer cherry-pick dengan daftar di bawah; lanjut dari perubahan pertama yang belum ada. Jika konflik, periksa `git status` dan selesaikan sebelum `git cherry-pick --continue`. Jangan mengulang patch atau mereset pekerjaan. Simpan checkpoint setelah setiap tahap.

- [x] M0: pin ZRouterX `bcb68baa` (tag 1.5.89), 9RouterX `69cb36b8`, acuan perilaku 9router `e6214d7`. Common ancestor `a6b4cc30`. Gunakan data sementara, tanpa kredensial produksi.
- [x] M1: 40 cherry-pick ZRouterX dari `b2e90d3a` sampai `1f6daaae` dan port pencarian model combo dari `bcb68baa`. Daftar tepat: `git log --reverse --format='%h %s %b' cc451677..519d988e`. Termasuk batas per key, kuota bergulir, monitoring, IP guard, stabilitas probe, rotasi, combo, OAuth dan updater. Admin menautkan Key Management yang sudah ada. Dashboard tetap halaman awal.
- [x] M2: 9RouterX #529 `69dbb1a8`/`b3ceceb8` untuk locking SQLite dan #524 `3cb976e1`/`e06d7caf` untuk timeout dan pembatalan NVIDIA TTS. Override detik: `ZROUTERX_NVIDIA_TTS_TIMEOUT`, default 120. Jangan menerapkan `4c1f0679` langsung: `pool_failover.go` belum ada di fork ini.
- [ ] M3: naikkan versi ZeroRoute ke 1.5.90, catat perubahan di `.changes/`, uji Go, integrasi, web, build dan cek diff. Simpan kegagalan dan perintah ulang.
- [ ] M4: review ke `main`. Publikasi tag, aset dan penggantian layanan memerlukan keputusan terpisah. Backup data serta binary sebelum cutover; bila smoke gagal, pulihkan pasangan data dan binary sebelumnya.

Setiap batch update berikutnya harus memakai versi lebih tinggi dari `origin/main`. Gunakan `bash scripts/bump-version.sh <versi>` dan periksa VERSION, fallback updater serta manifest stabil. Jangan menyalin URL, checksum atau catatan rilis upstream.

## Antrean setelah 1.5.90

1. Bandingkan reset 2FA CLI `831981a4`/`3ef83e03` dengan skema autentikasi lokal. Uji kegagalan password dan perubahan enrollment dengan fixture. Evaluasi propagasi context untuk pool lokal sebelum membawa implementasi failover lain.
2. Evaluasi sisa `bcb68baa`: audio memerlukan dukungan vision pin; pembersihan referensi combo butuh fixture migrasi dan rollback; pencatatan IP persisten butuh keputusan retensi. Jangan aktifkan otomatis. Tinjau `9cf00b9e` dan `e26a0db1` per provider dengan uji alias dan endpoint, tanpa menggabungkan identitas provider.
3. Tinjau fitur opt-in dan pengubahan prompt secara terpisah. Uji kontrak payload dan isolasi. Tinjau ulang delta upstream setiap batch. Sinkronisasi ini selektif; nomor versi ZeroRoute tidak menyatakan seluruh perubahan upstream sudah masuk.
