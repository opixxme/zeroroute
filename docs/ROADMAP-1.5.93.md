# ZeroRoute 1.5.93 — Pemulihan dan tes koneksi

Awal `cbd68247` (1.5.92), `feat/zeroroute-1.5.93` → `main`. Upstream `decolua/9router@e6214d7` tetap. Jika terputus, cek `git status -sb`, `git log cbd68247..HEAD`, PR dan Actions lalu ikuti [standar rilis](RELEASE.md).

- [x] Naikkan versi. Pertahankan filter dan batas 100 kegagalan dari 1.5.92.
- [x] Periksa hasil terakhir untuk provider, koneksi dan model sama. Jika waktunya sama, kegagalan didahulukan. ID yang tidak lengkap berarti pemulihan tidak diketahui. Tes SQLite dan rencana kueri lulus. Indeks tambahan memakai 4.596 KiB untuk 100 ribu baris sintetis (1% gagal); median 31 kueri in-memory dari 2,52 ke 3,07 ms. Biaya penulisan produksi belum diukur.
- [x] Bedakan ringkasan inventaris, status riwayat dan hasil tes manual. Konfirmasi sebelum tes, tanpa probe otomatis. 1.206 tes frontend dan pemeriksaan Svelte lulus (56 diagnostik lama). Build web 3.249 KB → 802 KB Brotli / 959 KB gzip.
- [ ] Uji Go, frontend, Chrome desktop dan seluler, CI, merge, tag dan verifikasi publikasi.
- [ ] Uji aset terbit terisolasi, cadangkan, pasang dan catat hasil di PR. Jika gagal, kembalikan binary 1.5.92; indeks tambahan kompatibel. Lindungi penulisan baru sebelum pemulihan data.
