# Kickoff — TODO

Amaç: Farklı kaynaklardan futbol fikstürlerini ortak bir modele dönüştürmek; CLI, AI agent ve ileride web arayüzü üzerinden sorgulanabilir hale getirmek.

İlk sürüm: Go ile yazılmış `kickoff` CLI, yalnızca Premier League, Fixture Download JSON kaynağı ve yerel JSON önbelleği. LLM, web sunucusu ve MCP ilk sürümün kapsamı dışında.

## Kurulum durumu — 2026-09-03

README, MIT LICENSE, go.mod ve .gitignore yerel hazırlık paketinde oluşturuldu. Go çalıştırıcısı bu oturumda bulunmadığı için modül araçla doğrulanmadı. GitHub reposu, açıklama/konular ve profil bağlantısı henüz oluşturulmadı. Mac üzerindeki `/Users/atilla/Documents/1_Projects/kickoff` klasörüne erişim olmadığından dosyalar bu konuma yerleştirilmedi. Profil README hedefi `atillalab/atillalab` reposundaki `README.md` olarak doğrulandı.

## 1. GitHub ve proje kurulumu

- [ ] `atillalab/kickoff` reposunu oluştur; repo ve komut adı çakışmalarını kontrol et.
- [ ] Repo açıklamasını ekle: “Football fixtures from multiple sources, queryable through a CLI and AI agents.”
- [ ] Uygun GitHub konularını ekle: `go`, `cli`, `football`, `fixtures`, `ai-agents`.
- [x] MIT lisansını seç ve `LICENSE` dosyasını hazırlık paketine ekle; repoya aktarım bekliyor.
- [x] `README.md` içine amaç, ilk sürüm kapsamı, planlanan kurulum ve komut örneklerini yaz; repoya aktarım bekliyor.
- [ ] Bu `TODO.md` dosyasını repoya ekle.
- [ ] `atillalab/README.md` içine Kickoff repo bağlantısını ve kısa açıklamasını ekle; hedef README konumunu doğrula.
- [ ] Go modülünü `github.com/atillalab/kickoff` olarak başlat.
- [x] `.gitignore` içine derleme çıktılarını ve yerel önbelleği ekle; repoya aktarım bekliyor.

## 2. Go uygulama yapısı

- [ ] CLI giriş noktasını `cmd/kickoff` altında oluştur.
- [ ] Kaynak adaptörü, ortak model, depolama ve sorgu kodunu CLI'dan ayrı paketlere ayır.
- [ ] Kaynak bağımsız maç modelini tanımla: maç kimliği, kaynak kimliği, organizasyon, sezon, ev/deplasman takımları, başlangıç zamanı ve durum.
- [ ] Kaynak adresi, son başarılı kontrol ve son deneme sonucunu sakla.
- [ ] Belirsiz başlangıç zamanı ve bilinmeyen maç durumu için açık değerler tanımla; kaynakta olmayan bilgiyi uydurma.
- [ ] Takım adlarını ve kimliklerini sorgularda tutarlı şekilde eşleştir.

## 3. Premier League veri adaptörü

- [ ] Fixture Download sezon sayfasındaki doğrudan JSON bağlantısını doğrula.
- [ ] Otomatik kullanım koşullarını, veri alanlarını ve saat dilimi biçimini kontrol et.
- [ ] Kaynak adresini ve sezonu yapılandırılabilir tut; kodun farklı yerlerine sabitleme.
- [ ] HTTP zaman aşımı, durum kodu kontrolü ve JSON doğrulaması ekle.
- [ ] Kaynak kayıtlarını ortak maç modeline dönüştür.
- [ ] Kaynağın maç kimliği davranışını doğrula; saat değişikliğinde aynı maçı koruyacak kimlik stratejisini belirle.
- [ ] Erteleme, iptal ve saat değişikliğinin kaynakta nasıl temsil edildiğini incele; desteklenmeyen bilgileri belgeleyerek sınırları açıkla.

## 4. Yerel depolama ve güncelleme

- [ ] Normalize edilmiş maçları kullanıcıya ait bir önbellek dizininde JSON olarak sakla.
- [ ] Başarılı güncellemeyi atomik yaz; yarım veya bozuk dosyanın mevcut verinin üzerine geçmesini önle.
- [ ] Ağ veya ayrıştırma hatasında son başarılı veriyi koru.
- [ ] Geçerli boş veri, eksik veri ve başarısız güncellemeyi birbirinden ayır.
- [ ] Verinin yaşını hesapla ve eski veri durumunu çıktıda belirt.
- [ ] macOS `launchd` ile günde bir kez `kickoff sync` çalıştırma örneğini belgele.

## 5. CLI komutları

- [ ] `kickoff sync`: kaynağı çek ve önbelleği güncelle.
- [ ] `kickoff matches --today`: bugünün maçlarını listele.
- [ ] `kickoff matches --days 7`: bugünden itibaren yedi yerel takvim gününü listele.
- [ ] `kickoff next --team Arsenal`: takımın sıradaki maçını göster.
- [ ] `kickoff leagues`: desteklenen organizasyonları göster.
- [ ] `--league premier-league` seçeneğini ekle; ilk sürümde lig belirtilmezse Premier League kullan.
- [ ] Desteklenmeyen lig ve bulunamayan/belirsiz takım için açık hata üret.
- [ ] `--timezone Europe/Istanbul` seçeneğini ekle; ilk sürüm varsayılanını ve tarih aralığı sınırlarını README'de belirt.
- [ ] İnsan için okunabilir tablo çıktısı ekle.
- [ ] `--help` ve `--version` ekle.

## 6. AI agent ile kullanım

- [ ] Sorgulara kararlı bir `--json` çıktı biçimi ekle; şema sürümünü belirt.
- [ ] JSON yanıtına maçlar, uygulanan filtreler, saat dilimi, kaynak, son başarılı güncelleme ve veri güncelliği bilgisini ekle.
- [ ] JSON modunda stdout'u yalnızca yapılandırılmış çıktı için kullan; tanılama mesajlarını stderr'e yaz.
- [ ] Başarılı boş sonuç ile komut/veri hatalarını farklı çıkış kodlarıyla ayır ve belgeleyerek sabitle.
- [ ] Agent için komut örnekleri ve “maç yok” / “veri yok veya eski” ayrımını anlatan kısa kullanım notu yaz.
- [ ] “Bugün Premier League'de maç var mı?” ve “Arsenal'in sıradaki maçı ne zaman?” sorularını CLI çağrılarıyla uçtan uca dene.

## 7. Doğrulama ve ilk sürüm

- [ ] Örnek JSON ile adaptör dönüşümünü test et.
- [ ] UTC/Türkiye gün sınırlarını, boş maç listesini ve saati belirsiz maçı test et.
- [ ] Saat değişikliğinin mükerrer maç üretmediğini doğrula.
- [ ] Ağ hatası ve bozuk JSON durumunda son başarılı önbelleğin korunduğunu test et.
- [ ] `--json` çıktısının ayrıştırılabilir olduğunu ve hata çıkış kodlarını doğrula.
- [ ] GitHub Actions üzerinde `go test ./...` ve derleme kontrolü ekle.
- [ ] `go install github.com/atillalab/kickoff/cmd/kickoff@latest` kurulumunu doğrula ve belgele.
- [ ] İlk çalışan sürümü `v0.1.0` etiketiyle yayımla.

## Daha sonra

- [ ] İkinci organizasyonu farklı bir kaynak/formatla ekleyerek adaptör yapısını doğrula.
- [ ] ICS ve diğer API formatları için adaptörler ekle.
- [ ] Takip edilen organizasyonları ayarlarda sakla; `kickoff leagues add/remove` komutlarını ekle.
- [ ] Çoklu lig filtresi ekle: `--league super-lig,champions-league`; lig belirtilmezse takip edilen organizasyonları sorgula.
- [ ] Kaynaklar arasında takım kimliklerini eşleştir; aynı takımın farklı organizasyonlardaki maçlarını birleştir.
- [ ] SQLite ve maç değişiklik geçmişine geç.
- [ ] Kaynak önceliği, çakışma çözümü ve yedek kaynak davranışını belirle.
- [ ] Ortak sorgu katmanını kullanan HTTP API ve web arayüzü geliştir.
- [ ] İhtiyaç halinde MCP arayüzü ekle.
- [ ] Seçilen maçları takvime aktarmak için ICS çıktısı ekle.
