# ZeroRoute 1.5.94 — Nama produk dan kompatibilitas

Awal `a115e552` (1.5.93), upstream `decolua/9router@e6214d7`. Lanjutkan dari `feat/zeroroute-1.5.94`, periksa PR, tag dan Actions sebelum mengulang [rilis](RELEASE.md).

- [x] Audit dashboard terpasang, sumber, CLI dan distribusi. Naikkan versi.
- [x] Dashboard, terjemahan, unduhan, tautan, contoh konfigurasi dan CLI.
- [x] Installer, aset, dokumentasi dan pemeriksaan regresi di CI.
- [x] Verifikasi build, instalasi baru dan lama, browser, unit test dan CI PR.
- [x] Merge, tag, publikasi, uji aset, backup, deployment dan catatan PR.

PR [#4](https://github.com/opixxme/zeroroute/pull/4) sudah digabung pada `00aa4e0662b1b9ecb20f1124ea8a81721a6493d4`. [CI](https://github.com/opixxme/zeroroute/actions/runs/52354894386) lulus pada HEAD PR `1fb1497c2e0e256a067e61777f062979249c3300`, termasuk unit test, browser E2E, race detector, integrasi, cross-compile dan Windows service. Unit frontend 1.210 lulus; smoke desktop/seluler, installer Unix baru/ulang/upgrade/konflik dan simulasi checksum aset lulus. Installer native macOS/PowerShell belum diuji langsung. Build situs lulus; publikasi Pages dilewati karena belum diaktifkan. Hasil publikasi dan deployment dilanjutkan dalam catatan PR yang ditautkan, bukan diasumsikan selesai oleh tag.

Pertahankan atribusi, paket Go, lokasi database, identitas service, kunci browser/OAuth, header API, kunci konfigurasi klien yang dikelola dan masukan lama. Jangan mengganti direktori data atau menginstal service kedua. Jika gagal, pulihkan executable 1.5.93 dan batalkan hanya alias yang baru dibuat. Tidak ada migrasi skema. Untuk penerima versi lama gunakan tautan HTTPS /add atau file JSON.

## Penutupan

[v1.5.94](https://github.com/opixxme/zeroroute/releases/tag/v1.5.94) menandai commit rilis `fe671be5af576f6b99683e5b977d7395c508302d`. [Workflow rilis](https://github.com/opixxme/zeroroute/actions/runs/52358823403) berhasil memublikasikan binary dan GHCR; manifest diperbarui pada `3a52fd4b`. Semua 12 checksum aset unduhan, lima entri updater dan pasangan nama baru/lama cocok. Smoke desktop/seluler memakai binary rilis lulus. Seluruh suite Go lokal juga selesai lulus.

Backup privat beserta uji pemulihan SQLite valid; deployment selesai dengan health/login, versi 1.5.94, database aktif, integritas dan jumlah koneksi terverifikasi. Identitas service/data dan status autostart tidak berubah; perintah baru tersedia tanpa menghapus yang lama. [Catatan hasil lengkap dan batas verifikasi](https://github.com/opixxme/zeroroute/pull/4#issuecomment-8160582729): notifikasi Telegram gagal, Docker Hub opsional dilewati, OAuth `invalid_grant` lama tetap memerlukan perbaikan kredensial terpisah. Tidak ada perubahan fitur setelah tag.
