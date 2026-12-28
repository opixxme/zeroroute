# ZeroRoute 1.5.94 — Nama produk dan kompatibilitas

Awal `a115e552` (1.5.93), upstream `decolua/9router@e6214d7`. Lanjutkan dari `feat/zeroroute-1.5.94`, periksa PR, tag dan Actions sebelum mengulang [rilis](RELEASE.md).

- [x] Audit dashboard terpasang, sumber, CLI dan distribusi. Naikkan versi.
- [x] Dashboard, terjemahan, unduhan, tautan, contoh konfigurasi dan CLI.
- [x] Installer, aset, dokumentasi dan pemeriksaan regresi di CI.
- [ ] Verifikasi build, instalasi baru dan lama, browser, unit test dan CI PR.
- [ ] Merge, tag, publikasi, uji aset, backup, deployment dan catatan PR.

Pertahankan atribusi, paket Go, lokasi database, identitas service, kunci browser/OAuth, header API, kunci konfigurasi klien yang dikelola dan masukan lama. Jangan mengganti direktori data atau menginstal service kedua. Jika gagal, pulihkan executable 1.5.93 dan batalkan hanya alias yang baru dibuat. Tidak ada migrasi skema. Untuk penerima versi lama gunakan tautan HTTPS /add atau file JSON.
