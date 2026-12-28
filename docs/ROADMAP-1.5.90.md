# ZeroRoute 1.5.90 — catatan lanjut kerja (28 Desember 2026)

Branch `sync/zeroroute-1.5.90`, worktree `~/zeroroute-sync-1590`, baseline `origin/main` di `f11a58ab` (1.5.83). Dokumen lokal di `~/zeroroute/ROADMAP.md` dan dua audit belum dilacak Git; biarkan utuh. Gunakan dokumen ini untuk batch sekarang.

Jika provider terputus: baca `git status -sb`, `git log --oneline f11a58ab..HEAD` dan `git diff` di worktree tersebut. Cocokkan trailer cherry-pick dengan daftar di bawah; lanjut dari perubahan pertama yang belum ada. Jika konflik, periksa `git status` dan selesaikan sebelum `git cherry-pick --continue`. Jangan mengulang patch atau mereset pekerjaan. Simpan checkpoint setelah setiap tahap.

- [x] M0: pin ZRouterX `bcb68baa` (tag 1.5.89), 9RouterX `69cb36b8`, acuan perilaku 9router `e6214d7`. Common ancestor `a6b4cc30`. Gunakan data sementara, tanpa kredensial produksi.
- [ ] M1: cherry-pick selektif per commit dari rentang ZRouterX sampai 1.5.89. Prioritas: batas I/O, ketahanan input, routing, combo, katalog dan kontrol operator. Pertahankan pagination key, identitas, updater, CI dan isolasi provider.
- [ ] M2: bandingkan 9RouterX, port perbaikan transaksi settings dan pembatalan request yang kompatibel. Catat patch yang ditunda.
- [ ] M3: naikkan versi ZeroRoute ke 1.5.90, catat perubahan di `.changes/`, uji Go, integrasi, web, build dan cek diff. Simpan kegagalan dan perintah ulang.
- [ ] M4: review ke `main`. Publikasi tag, aset dan penggantian layanan memerlukan keputusan terpisah. Backup data serta binary sebelum cutover; bila smoke gagal, pulihkan pasangan data dan binary sebelumnya.

Setiap batch update berikutnya harus memakai versi lebih tinggi dari `origin/main`. Gunakan `bash scripts/bump-version.sh <versi>` dan periksa VERSION, fallback updater serta manifest stabil. Jangan menyalin URL, checksum atau catatan rilis upstream.
