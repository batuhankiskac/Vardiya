// App shell (App.tsx): rail, screen names, command palette actions.
export default {
  nav: {
    today: "Bugün",
    inbox: "Gelen Kutusu",
    applications: "Başvurular",
    tracker: "Takip",
    programs: "Programlar",
    insights: "İçgörüler",
    profile: "Profil",
    sources: "Kaynaklar",
    settings: "Ayarlar",
  },
  navLabel: "Ekranlar",
  themeToast: "Tema: {theme}",
  fetchStarted: "İlanlar çekiliyor…",
  palette: {
    goToScreen: "Ekrana git",
    viewCount: { one: "{count} ilan", other: "{count} ilan" },
    viewCountNew: { one: "{count} ilan, {new} yeni", other: "{count} ilan, {new} yeni" },
  },
  // Extra search words for the palette (not shown). Keep the other language's common words too.
  keywords: {
    today: "bugün özet pano otomatik pilot haftalık today",
    inbox: "ilanlar inbox",
    settings: "ayarlar sağlayıcı veri yedek dil language settings",
  },
  actions: {
    fetch: { label: "Tümünü çek", hint: "Tüm kaynaklardan ilan çek", keywords: "fetch yenile güncelle" },
    match: { label: "Eşleştir", hint: "Listedeki ilanları profile göre puanla", keywords: "puan uygunluk match" },
    extract: { label: "Ayrıştır", hint: "Listedeki ilanların alanlarını çıkar", keywords: "extract çıkar" },
    url: { label: "URL ile ekle", hint: "Bir ilan adresini elle ekle", keywords: "link adres ekle" },
    email: { label: "E-posta ile ekle", hint: "İş alarmı e-postalarından (.eml/.mbox, IMAP) ilan ekle", keywords: "eposta mail alarm linkedin kariyer indeed glassdoor youthall eml mbox imap" },
    save: { label: "Filtreyi görünüm olarak kaydet", hint: "Sol menüye ekler", keywords: "kayıtlı arama smart view" },
    search: { label: "İlanlarda ara", hint: "Arama kutusuna git" },
    theme: { label: "Tema değiştir", hint: "Sistem / açık / koyu", keywords: "karanlık aydınlık dark light" },
    backup: { label: "Yedek al ve veri ayarları", hint: "Ayarlar, Veri bölümü", keywords: "export dışa aktar yedekle sıfırla" },
    wizard: { label: "Kurulum sihirbazını aç", keywords: "onboarding başlangıç" },
    help: { label: "Klavye kısayollarını göster", keywords: "yardım shortcuts" },
  },
  rail: {
    fetching: "Çekiliyor {done}/{total}",
    version: "Sürüm",
    versionN: "Sürüm {version}",
    localData: "Yerel veri",
    expand: "Menüyü genişlet",
    collapse: "Menüyü daralt",
  },
};
