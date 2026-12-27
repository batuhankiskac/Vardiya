# Vardiya tarayıcı eklentisi / browser extension

**Türkçe.** Tarayıcıda açık olan ilanı bu bilgisayardaki Vardiya'ya gönderir.

1. Bu klasörü indir (ya da sürüm sayfasındaki `browser-extension.zip` dosyasını aç).
2. Chrome, Edge, Brave: `chrome://extensions` sayfasında **Geliştirici modu**'nu aç, **Paketlenmemiş öğe yükle** ile klasörü seç.
   Firefox: `about:debugging#/runtime/this-firefox` > **Geçici Eklenti Yükle** > `manifest.json` (Firefox kapanınca kalkar).
3. Vardiya'da **Ayarlar > Tarayıcı eklentisi**'ni aç, anahtarı kopyala.
4. Bir ilan sayfasında eklenti simgesine tıkla, anahtarı bir kez yapıştır, **Vardiya'ya gönder**'e bas.

Eklenti yalnızca sen düğmeye basınca ve yalnızca açık sekmeyi okur. Sayfa internete değil, bu bilgisayardaki uygulamaya gider.
Kodlar, stiller, görseller ve formlara yazdıkların gönderilmez.

**English.** Sends the job open in your browser to Vardiya on this computer.

1. Download this folder (or unpack `browser-extension.zip` from the release page).
2. Chrome, Edge, Brave: on `chrome://extensions` switch on **Developer mode**, then **Load unpacked** and pick the folder.
   Firefox: `about:debugging#/runtime/this-firefox` > **Load Temporary Add-on** > `manifest.json` (gone when Firefox closes).
3. In Vardiya open **Settings > Browser extension** and copy the token.
4. On a job page click the extension, paste the token once and press **Send to Vardiya**.

It reads only the open tab and only when you press the button. The page goes to the app on this computer, not to the
internet. Scripts, styles, images and what you typed into forms are left out.

The extension is not in the browser stores yet. Tests: `frontend/e2e/extension.spec.ts`, `internal/clip`.
