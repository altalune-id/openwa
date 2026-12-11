import { site } from "../site";
import { curlCode } from "./code";
import type { SiteCopy } from "./types";

const status = {
  queued: "Antre",
  sent: "Terkirim",
  delivered: "Diterima",
  read: "Dibaca",
};

export const id: SiteCopy = {
  meta: {
    title: "GOpenWA: API WhatsApp untuk aplikasi dan asisten AI Anda",
    description:
      "Tautkan WhatsApp dengan pindai QR, lalu balas dari satu kotak masuk, asisten AI Anda, atau REST API. Gratis saat peluncuran, open source, tidak resmi.",
    ogTitle: "Balas pelanggan WhatsApp cukup lewat asisten AI",
    ogDescription:
      "Tautkan WhatsApp dengan pindai QR, lalu balas dari satu kotak masuk, asisten AI Anda, atau REST API. Gratis saat peluncuran, open source, tidak resmi.",
  },
  nav: {
    links: [
      { label: "API", href: "#api" },
      { label: "Open source", href: "#open-source" },
      { label: "FAQ", href: "#faq" },
    ],
    cta: "Mulai",
    themeLabel: "Ganti tema",
    pauseLabel: "Jeda animasi",
    playLabel: "Putar animasi",
    languageLabel: "Bahasa",
    githubLabel: "GOpenWA di GitHub",
    localeLabel: "English",
    menuLabel: "Menu",
    skipLabel: "Langsung ke konten",
  },
  hero: {
    prefix: "Balas pelanggan WhatsApp",
    phrases: ["lewat 1 panggilan API", "dari kotak masuk", "lewat asisten\u00a0AI"],
    sub: "Pindai satu kode QR untuk menautkan nomor yang sudah dipakai pelanggan Anda. Balas dari satu kotak masuk, minta asisten AI Anda kirim atau cek balasan, atau sambungkan REST API.",
    primaryCta: "Tautkan nomor Anda",
    ctaNote: "Gratis saat peluncuran. Masuk, lalu pindai QR.",
    secondaryCta: "Tambahkan ke AI Anda",
    trust: [
      { label: "Gratis saat peluncuran" },
      { label: "Open source (MIT)" },
      { label: "Tidak resmi: lihat risiko blokir", href: "#faq-ban" },
    ],
  },
  inbox: {
    eyebrow: "01 / KOTAK MASUK",
    title: "Satu kotak masuk untuk semua nomor.",
    body: "Balas, kirim berkas, lihat centang dibaca, dan pilih chat yang diteruskan ke bot atau AI Anda.",
  },
  ai: {
    eyebrow: "02 / AI",
    title: "Kelola GOpenWA cukup dengan chat ke asisten AI Anda.",
    body: "Minta asisten AI Anda kirim pesan WhatsApp atau cek balasan terbaru.",
    trust: "Anda masuk sendiri; kata sandi tidak pernah diberikan ke AI.",
    stepsTitle: "Tiga langkah",
    linkCta: "Tautkan nomor Anda",
    ask: { prefix: "Cukup minta ke", names: ["ChatGPT", "Claude", "asisten AI Anda"] },
    steps: [
      { title: "Tambahkan ke AI Anda." },
      {
        title: "Masuk ke GOpenWA.",
        body: "Asisten AI Anda membuka halaman masuk. Kata sandi tidak pernah diberikan ke AI.",
      },
      { title: "Minta dengan bahasa sehari-hari." },
    ],
    signInButton: "Lanjutkan dengan Altalune",
    example: "Kirim ke Budi: pesanan #1042 sudah siap.",
    exampleReply: "Masuk antrean untuk Budi.",
    setup: {
      groupLabel: "Tambahkan ke AI Anda.",
      chat: {
        tab: "Aplikasi chat",
        body: "Di pengaturan asisten AI Anda, buka Konektor, tambahkan konektor kustom, lalu tempel tautannya.",
        copy: "Salin tautan",
        success: "Tautan tersalin.",
        idle: "Di beberapa aplikasi menu ini bernama Apps. Mungkin perlu paket berbayar.",
      },
      coding: {
        tab: "Coding tool",
        body: "Tempel prompt ini di coding tool Anda. Prompt ini menambahkan GOpenWA dan meminta Anda masuk.",
        copy: "Salin prompt",
        success: "Prompt tersalin.",
      },
      manual: "Gagal menyalin di sini. Pilih teks di atas lalu salin.",
      prompt: `Tambahkan GOpenWA ke tool ini sebagai konektor remote: ${site.mcpUrl}, lalu minta saya masuk.`,
    },
  },
  pacing: {
    eyebrow: "03 / JEDA",
    title: "Mengirim dengan ritme manusia.",
    body: "Satu pesan per kirim, berjeda 1 sampai 3 detik, didahului indikator mengetik.",
    warning:
      "Jeda menurunkan risiko, tetapi tidak menghilangkannya. WhatsApp tetap bisa memblokir nomor mana pun.",
  },
  api: {
    eyebrow: "04 / API",
    title: "Satu POST untuk kirim. Setiap balasan ke server Anda.",
    body: "Satu POST memasukkan pesan ke antrean dan menjawab 202. Statusnya lalu berubah menjadi terkirim, diterima, dan dibaca, dan setiap balasan sampai ke server Anda sebagai webhook bertanda tangan.",
    points: [
      "REST lewat HTTPS, kunci bearer",
      "Webhook bertanda tangan, dicoba ulang hingga sekitar 28 jam",
      "Kirim teks, berkas, reaksi, dan balasan",
    ],
    ariaLabel: "API",
    tabs: [
      {
        id: "curl",
        label: "curl",
        regionLabel: "Contoh curl",
        lang: "bash",
        code: curlCode("Halo dari GOpenWA"),
      },
      {
        id: "ai",
        label: "AI Anda",
        chat: [
          { text: "Kirim ke Budi: pesanan #1042 sudah siap.", dir: "out" },
          { text: "Masuk antrean untuk Budi.", dir: "in" },
          { text: "Ada balasan dari Budi?", dir: "out" },
          { text: "Budi membalas: “Mau, saya ambil jam 5 ya.”", dir: "in" },
        ],
      },
    ],
  },
  webhooks: {
    eyebrow: "05 / WEBHOOK",
    title: "Setiap pesan, langsung ke server Anda.",
    body: "Webhook bertanda tangan untuk pesan masuk, status, dan perangkat, dicoba ulang hingga sekitar 28 jam.",
  },
  openSource: {
    eyebrow: "06 / OPEN SOURCE",
    title: "Open source (MIT). Pakai cloud kami, atau pasang sendiri.",
    github: "Lihat di GitHub",
    cloud: {
      title: "GOpenWA Cloud",
      body: "Kami yang menjalankan. Masuk, pindai kode QR dengan WhatsApp, lalu kirim.",
      points: [
        "Server dan update kami yang urus",
        "Gratis saat peluncuran; harga berbasis pemakaian menyusul",
        "API, webhook, dan konektor AI yang sama",
      ],
      cta: "Tautkan nomor Anda",
    },
    selfHost: {
      title: "Pasang sendiri",
      options: [
        {
          id: "compose",
          label: "Docker Compose",
          detail: "Postgres, NATS, dan GOpenWA dalam satu berkas",
          link: "Panduan Compose",
        },
        {
          id: "image",
          label: "Docker image",
          detail: "ghcr.io/altalune-id/openwa",
          link: "Dokumentasi image",
        },
        {
          id: "binary",
          label: "Satu binary",
          detail: "Satu binary openwa di setiap rilis",
          link: "GitHub Releases",
        },
      ],
      needs: "Anda cukup menyiapkan Postgres, server, dan nomor WhatsApp Anda.",
    },
  },
  pricing: {
    eyebrow: "07 / HARGA",
    body: "Gratis saat peluncuran. Harga berbasis pemakaian menyusul, dan murah. Kami kabari lebih dulu.",
  },
  faq: {
    eyebrow: "08 / FAQ",
    title: "Pertanyaan",
    items: [
      {
        id: "unofficial",
        q: "Apakah ini WhatsApp resmi?",
        a: "Bukan. GOpenWA adalah klien WhatsApp tidak resmi, tidak berafiliasi dengan dan tidak didukung oleh WhatsApp atau Meta. Risiko pemakaian ada pada Anda.",
      },
      {
        id: "ban",
        q: "Bisakah nomor saya diblokir?",
        a: "Bisa. WhatsApp dapat memblokir nomor mana pun. Jeda menurunkan risiko; tidak ada yang menghilangkannya. Kirim hanya ke orang yang sudah setuju. Pakai nomor baru pelan-pelan: beberapa percakapan sehari di minggu pertama.",
      },
      {
        id: "bulk",
        q: "Bisakah untuk promosi massal?",
        a: "Tidak. GOpenWA untuk percakapan. Untuk kampanye, gunakan WhatsApp Business Platform resmi.",
      },
      {
        id: "free",
        q: "Apakah gratis?",
        a: "Ya, saat peluncuran. Harga berbasis pemakaian menyusul; kami kabari sebelum berlaku.",
      },
      {
        id: "code",
        q: "Apakah harus bisa coding?",
        a: "Tidak. Pindai QR, lalu pakai dasbor atau AI Anda.",
      },
      {
        id: "ai",
        q: "Aplikasi AI apa saja yang bisa?",
        a: "GOpenWA bisa dipakai di aplikasi atau tool coding apa pun yang mendukung MCP, dengan masuk OAuth. Beberapa aplikasi perlu paket berbayar.",
      },
      {
        id: "self-host",
        q: "Bisakah saya pasang sendiri?",
        a: "Bisa. GOpenWA open source dengan lisensi MIT:",
        link: site.githubUrl,
      },
    ],
  },
  finalCta: {
    title: "Pindai sekali. Kirim dari mana saja.",
    cta: "Tautkan nomor Anda",
    github: "Lihat di GitHub",
  },
  footer: {
    tagline:
      "GOpenWA menautkan nomor WhatsApp Anda dengan sekali pindai QR, lalu kirim dan terima lewat dasbor, API, atau asisten AI.",
    disclaimer:
      "GOpenWA adalah klien WhatsApp tidak resmi, tidak berafiliasi dengan WhatsApp atau Meta. Risiko pemakaian ada pada Anda: WhatsApp bisa memblokir nomor yang ditautkan.",
    trademarks: "ChatGPT dan Claude adalah merek dagang milik pemiliknya masing-masing.",
    columnTitles: { apps: "Aplikasi", legal: "Legal", resources: "Sumber daya" },
    terms: "Ketentuan",
    privacy: "Privasi",
    github: "GitHub",
    copyright: `© ${__BUILD_YEAR__} altalune.id`,
  },
  mocks: {
    story: {
      alt: {
        api: "Aplikasi Anda mengirim pesan WhatsApp lewat GOpenWA, pelanggan membalas, dan balasannya sampai ke webhook Anda",
        inbox:
          "Anda membalas dari kotak masuk GOpenWA, pelanggan menerimanya di WhatsApp, dan balasannya masuk lagi ke kotak masuk",
        ai: "Anda meminta asisten AI membalas di WhatsApp lewat GOpenWA, lalu asisten AI melaporkan jawaban pelanggan",
      },
      tabs: {
        label: "Cara membalas",
        names: { api: "API", inbox: "Kotak masuk", ai: "AI" },
      },
      source: { api: "aplikasi Anda", inbox: "kotak masuk · Anda membalas", ai: "asisten AI Anda" },
      dest: { api: "webhook Anda", inbox: "kotak masuk · balasan masuk", ai: "asisten AI Anda" },
      badge: { api: "202 Accepted", inbox: "queued", ai: "queued" },
      delivered: "delivered",
      contact: "+62 812-3456-7890",
      online: "online",
      inputPlaceholder: "Ketik pesan",
      history: [
        { text: "Halo! Ada kabar soal pesanan saya?", dir: "in", time: "09:12" },
        { text: "Sedang saya cek ya", dir: "out", time: "09:13" },
        { text: "Pesanan #4821 sudah dikirim", dir: "out", time: "09:15" },
        { text: "Makasih! Kapan sampainya?", dir: "in", time: "09:16" },
      ],
      sent: { text: "Sampai besok sebelum jam 12:00", time: "09:17" },
      reply: { text: "Oke, saya ada di rumah", time: "09:18" },
      ai: {
        newMessage: "Pesan baru: “Makasih! Kapan sampainya?”",
        prompt: "Balas: “Sampai besok sebelum jam 12:00”",
        ack: "Masuk antrean.",
        status: "Terkirim · dibaca",
        ask: "Ada balasan?",
        report: "Balasan: “Oke, saya ada di rumah”",
      },
    },
    status,
    demo: {
      alt: "Demo: minta AI membalas Budi di WhatsApp, lalu cek balasannya.",
      label: "asisten AI Anda",
      contact: "Budi",
      phone: "+62 811-1222-333",
      prompt: "Balas ke Budi: ada, sisa 3. Mau satu?",
      ack: "Masuk antrean untuk Budi.",
      ask: "Ada balasan dari Budi?",
      report: "Budi membalas: “Mau, saya ambil jam 5 ya.”",
      question: "halo, stok masih ada?",
      answer: "Ada, sisa 3. Mau satu?",
      reply: "Mau, saya ambil jam 5 ya.",
    },
    inbox: {
      alt: "Kotak masuk GOpenWA: chat dengan Budi, dibalas oleh AI Anda, dengan daftar harga dikirim sebagai berkas",
      title: "Kotak masuk",
      contact: "Budi",
      phone: "+62 811-1222-333",
      chats: [
        { name: "Budi", last: "Ada, sisa 3. Mau satu?", status: "read", time: "10:03" },
        { name: "Sari", last: "Paket Anda sedang dikirim.", status: "delivered", time: "09:41" },
        { name: "Andi", last: "Pesanan #1042 sudah siap.", status: "sent", time: "09:12" },
      ],
      question: "halo, stok masih ada?",
      answer: "Ada, sisa 3. Mau satu?",
      file: "daftar-harga.pdf",
      fileMeta: "240 KB · 10:03",
      handledBy: "Ditangani",
      routes: { you: "Anda", bot: "Bot", ai: "AI" },
      tags: { you: "", bot: "Bot", ai: "AI" },
      composer: {
        you: "Ketik pesan",
        bot: "Bot Anda menangani chat ini",
        ai: "AI Anda menangani chat ini",
      },
    },
    queue: {
      alt: "Antrean kirim: setiap pesan menunggu giliran, menampilkan indikator mengetik, lalu terkirim 1 sampai 3 detik setelah pesan sebelumnya",
      title: "Antrean kirim",
      live: "Langsung",
      typing: "mengetik",
      chips: ["Satu per satu", "Jeda 1 sampai 3 dtk", "Indikator mengetik dulu"],
      rows: [
        { name: "Budi", msg: "Ada, sisa 3. Mau satu?", gap: "" },
        { name: "Sari", msg: "Paket Anda sedang dikirim.", gap: "1.4s" },
        { name: "Andi", msg: "Pesanan #1042 sudah siap.", gap: "2.7s" },
        { name: "Budi", msg: "Sampai jumpa jam 5.", gap: "1.1s" },
      ],
    },
    webhook: {
      alt: "Pengiriman webhook: 502 dicoba ulang menjadi 200, dan isi message.received bertanda tangan",
      retryLabel: "Dicoba ulang",
      attempts: "8 percobaan selama sekitar 28 jam",
      body: "Mau, saya ambil jam 5 ya.",
      rows: [
        { event: "message.received", code: 502, ms: 3012 },
        { event: "message.received", code: 200, ms: 84, retried: true },
        { event: "message.status", code: 200, ms: 61 },
      ],
    },
  },
};
