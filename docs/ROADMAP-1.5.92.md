# ZeroRoute 1.5.92 — Recent errors dan kompatibilitas Linux

Awal `fed953be` (1.5.91), branch `feat/zeroroute-1.5.92`, target `main`. Acuan `decolua/9router@e6214d7` belum berubah. Lanjutan [1.5.91](ROADMAP-1.5.91.md). Jika terputus, periksa `git status -sb`, `git log fed953be..HEAD`, PR, Actions dan tag sebelum melanjutkan [prosedur rilis](RELEASE.md).

- [x] Naikkan versi. Filter 15 menit, 1 jam, 6 jam atau 24 jam (default) sebelum pengelompokan. Pertahankan grafik, penghitung harian dan batas 100 kegagalan. Panduan HTTP tidak membaca pesan mentah atau mengirim probe.
- [x] Build Linux amd64 tanpa cgo dengan GOAMD64=v1 setelah SIGILL pada paket 1.5.91.
- [x] Tes batas periode dan indeks SQLite lulus. Median 31 kueri in-memory, 100 ribu baris sintetis, 1% gagal: 15m 1,31 ms; 1h 1,87 ms; 6h 3,00 ms; 24h 2,42 ms. Batas sampel tetap. 1.206 tes frontend lulus dengan timeout 60 detik setelah satu tes format angka melewati 5 detik saat build paralel.
- [ ] Build, Chrome desktop dan seluler, startup Linux.
- [ ] PR, CI, merge, tag dan publikasi. Verifikasi aset sebelum pemasangan dan catat hasil pada PR.
- [ ] Cadangkan data dan binary. Uji aset terbit dengan data sementara dahulu. Bila gagal, pertahankan atau pulihkan instalasi 1.5.91 yang berfungsi sesuai prosedur rilis.

1.5.93: status pemulihan per koneksi dan model serta ringkasan kesehatan. Tes koneksi hanya atas permintaan.
