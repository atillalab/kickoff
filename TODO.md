# Kickoff — TODO

Amaç: Farklı kaynaklardan futbol fikstürlerini ortak bir modele dönüştürmek; CLI, AI agent ve ileride web arayüzü üzerinden sorgulanabilir hale getirmek.

İlk sürüm: Go ile yazılmış `kickoff` CLI, yalnızca Premier League, Fixture Download JSON kaynağı ve yerel JSON önbelleği. LLM, web sunucusu ve MCP ilk sürümün kapsamı dışında.

## Kurulum durumu — 2026-09-03

README, MIT LICENSE, go.mod ve .gitignore yerel hazırlık paketinde oluşturuldu. Proje `/Users/atilla/Documents/1_Projects/kickoff` konumuna yerleştirildi; GitHub reposu, açıklama/konular ve profil bağlantısı oluşturuldu. Profil README hedefi `atillalab/atillalab` reposundaki `README.md` olarak doğrulandı. CLI kodu henüz yoktur.

## Sürüm durumu — 2026-09-04

`v0.1.0` tamamlandı: §2–§7 kapatıldı. Canlı besleme (`epl-2026`, 380 maç)
ile uçtan uca doğrulandı: `sync`, `matches --today --json` (Ipswich–Liverpool),
`next --team Arsenal` (Arsenal–Chelsea, 2026-09-06). `go test ./...`,
`go vet`, CI ve `go install` doğrulandı. `v0.1.0` etiketi yayımlandı.

## Sürüm durumu — 2026-09-04 (v0.2.0)

`v0.1.0` sonrası 9 commit: UEFA Şampiyonlar/Avrupa/Konferans Ligi ve
Süper Lig destekleri, `matches --tomorrow`, Apple Calendar `.ics`
dışa aktarımı (`calendar` + `--select`/`--open`), ldflags/build-info
sürüm raporu. Homebrew formülü (`atillalab/tap/kickoff`) eklendi.

## Sürüm durumu — 2026-09-04 (v0.3.0)

Bayraksız `matches`/`next`/`sync` tüm ligleri kapsar (configsiz
default-all); eksik önbellekte stderr hint'i (`run 'kickoff sync ...'`),
çoklu tabloda `LEAGUE` kolonu, JSON'da `filters.league: "all"` +
`organizations`. AGENT.md'e maintainer/versioning kuralı eklendi.

## Sürüm durumu — 2026-09-04 (v0.4.0)

UEFA Uluslar Ligi desteği, ESPN herkese açık JSON adaptörü ve saniyesiz
ISO-8601 başlangıç zamanlarının ayrıştırılması eklendi.

## Sürüm durumu — 2026-09-16 (v0.4.1)

ESPN scoreboard endpoint'inin reddettiği çok günlük tarih aralığı yerine
sezon yılları ayrı sorgulanıyor; önceki sezondan taşan maçlar filtreleniyor.

## Sürüm durumu — 2026-12-29 (v0.5.0)

La Liga desteği eklendi. Fixture Download beslemesindeki `00:00:00Z`
yer tutucusu artık bilinmeyen başlangıç saati sayılıyor.

## 1. GitHub ve proje kurulumu

- [x] `atillalab/kickoff` reposunu oluştur; repo ve komut adı çakışmalarını kontrol et.
- [x] Repo açıklamasını ekle: “Football fixtures from multiple sources, queryable through a CLI and AI agents.”
- [x] Uygun GitHub konularını ekle: `go`, `cli`, `football`, `fixtures`, `ai-agents`.
- [x] MIT lisansını seç ve `LICENSE` dosyasını hazırlık paketine ekle; repoya aktarım bekliyor.
- [x] `README.md` içine amaç, ilk sürüm kapsamı, planlanan kurulum ve komut örneklerini yaz; repoya aktarım bekliyor.
- [x] Bu `TODO.md` dosyasını repoya ekle.
- [x] `atillalab/README.md` içine Kickoff repo bağlantısını ve kısa açıklamasını ekle; hedef README konumunu doğrula.
- [x] Go modülünü `github.com/atillalab/kickoff` olarak başlat.
- [x] `.gitignore` içine derleme çıktılarını ve yerel önbelleği ekle; repoya aktarım bekliyor.

## 2. Go uygulama yapısı

- [x] CLI giriş noktasını `cmd/kickoff` altında oluştur.
- [x] Kaynak adaptörü, ortak model, depolama ve sorgu kodunu CLI'dan ayrı paketlere ayır.
- [x] Kaynak bağımsız maç modelini tanımla: maç kimliği, kaynak kimliği, organizasyon, sezon, ev/deplasman takımları, başlangıç zamanı ve durum.
- [x] Kaynak adresi, son başarılı kontrol ve son deneme sonucunu sakla.
- [x] Belirsiz başlangıç zamanı ve bilinmeyen maç durumu için açık değerler tanımla; kaynakta olmayan bilgiyi uydurma.
- [x] Takım adlarını ve kimliklerini sorgularda tutarlı şekilde eşleştir.

## 3. Premier League veri adaptörü

- [x] Fixture Download sezon sayfasındaki doğrudan JSON bağlantısını doğrula.
- [x] Otomatik kullanım koşullarını, veri alanlarını ve saat dilimi biçimini kontrol et.
- [x] Kaynak adresini ve sezonu yapılandırılabilir tut; kodun farklı yerlerine sabitleme.
- [x] HTTP zaman aşımı, durum kodu kontrolü ve JSON doğrulaması ekle.
- [x] Kaynak kayıtlarını ortak maç modeline dönüştür.
- [x] Kaynağın maç kimliği davranışını doğrula; saat değişikliğinde aynı maçı koruyacak kimlik stratejisini belirle.
- [x] Erteleme, iptal ve saat değişikliğinin kaynakta nasıl temsil edildiğini incele; desteklenmeyen bilgileri belgeleyerek sınırları açıkla.

## 4. Yerel depolama ve güncelleme

- [x] Normalize edilmiş maçları kullanıcıya ait bir önbellek dizininde JSON olarak sakla.
- [x] Başarılı güncellemeyi atomik yaz; yarım veya bozuk dosyanın mevcut verinin üzerine geçmesini önle.
- [x] Ağ veya ayrıştırma hatasında son başarılı veriyi koru.
- [x] Geçerli boş veri, eksik veri ve başarısız güncellemeyi birbirinden ayır.
- [x] Verinin yaşını hesapla ve eski veri durumunu çıktıda belirt.
- [x] macOS `launchd` ile günde bir kez `kickoff sync` çalıştırma örneğini belgele.

## 5. CLI komutları

- [x] `kickoff sync`: kaynağı çek ve önbelleği güncelle.
- [x] `kickoff matches --today`: bugünün maçlarını listele.
- [x] `kickoff matches --days 7`: bugünden itibaren yedi yerel takvim gününü listele.
- [x] `kickoff next --team Arsenal`: takımın sıradaki maçını göster.
- [x] `kickoff leagues`: desteklenen organizasyonları göster.
- [x] `--league premier-league` seçeneğini ekle; ilk sürümde lig belirtilmezse Premier League kullan.
- [x] Desteklenmeyen lig ve bulunamayan/belirsiz takım için açık hata üret.
- [x] `--timezone Europe/Istanbul` seçeneğini ekle; ilk sürüm varsayılanını ve tarih aralığı sınırlarını README'de belirt.
- [x] İnsan için okunabilir tablo çıktısı ekle.
- [x] `--help` ve `--version` ekle.

## 6. AI agent ile kullanım

- [x] Sorgulara kararlı bir `--json` çıktı biçimi ekle; şema sürümünü belirt.
- [x] JSON yanıtına maçlar, uygulanan filtreler, saat dilimi, kaynak, son başarılı güncelleme ve veri güncelliği bilgisini ekle.
- [x] JSON modunda stdout'u yalnızca yapılandırılmış çıktı için kullan; tanılama mesajlarını stderr'e yaz.
- [x] Başarılı boş sonuç ile komut/veri hatalarını farklı çıkış kodlarıyla ayır ve belgeleyerek sabitle.
- [x] Agent için komut örnekleri ve “maç yok” / “veri yok veya eski” ayrımını anlatan kısa kullanım notu yaz.
- [x] “Bugün Premier League'de maç var mı?” ve “Arsenal'in sıradaki maçı ne zaman?” sorularını CLI çağrılarıyla uçtan uca dene.

## 7. Doğrulama ve ilk sürüm

- [x] Örnek JSON ile adaptör dönüşümünü test et.
- [x] UTC/Türkiye gün sınırlarını, boş maç listesini ve saati belirsiz maçı test et.
- [x] Saat değişikliğinin mükerrer maç üretmediğini doğrula.
- [x] Ağ hatası ve bozuk JSON durumunda son başarılı önbelleğin korunduğunu test et.
- [x] `--json` çıktısının ayrıştırılabilir olduğunu ve hata çıkış kodlarını doğrula.
- [x] GitHub Actions üzerinde `go test ./...` ve derleme kontrolü ekle.
- [x] `go install github.com/atillalab/kickoff/cmd/kickoff@latest` kurulumunu doğrula ve belgele.
- [x] İlk çalışan sürümü `v0.1.0` etiketiyle yayımla.

## 8. İkinci organizasyon — UEFA Şampiyonlar Ligi (2026-09-04)

- [x] `champions-league-2026` beslemesinin şemasını örnek veriyle doğrula (144 kayıt, lig aşaması: 8 tur x 18, 2026-09-08..2027-01-27, tüm `Group` null, skorlar boş).
- [x] Premier League okuyucusunu kopyalamadan ortak fixturedownload adaptörünü organizasyon/sezon parametreli hale getir.
- [x] Kayıt kimliğini sezon slug + kaynak maç numarasıyla üret; iki beslemenin 1'den başlayan numaralarının çakışmadığını test et.
- [x] Organizasyon/sezon adreslerini `internal/league` kaydında tut; önbelleği besleme başına ayrı dosyada sakla (`epl-2026.json`, `champions-league-2026.json`).
- [x] `leagues` / `sync --league champions-league` / `matches --league champions-league` / `next --league champions-league --team Galatasaray` kullanımlarını ve `--json` çıktılarını destekle.
- [x] Ön eleme ve eleme turlarının beslemede olmadığını doğrula; kapsamı README'ye yaz (yalnızca lig aşaması).
- [x] Mevcut Premier League davranışının korunduğunu testlerle doğrula.
- [x] UEFA Avrupa Ligi'ni aynı yapıyla ekle (`europa-league-2026`, 144 kayıt, lig aşaması, 2026-09-16..2027-01-28).
- [x] UEFA Konferans Ligi'ni aynı yapıyla ekle (`conference-league-2026`, 108 kayıt, lig aşaması, 2026-10-15..2026-12-17).
- [x] Süper Lig'i aynı yapıyla ekle (`super-lig-2026`, 306 kayıt, 34 tur x 9, 2026-08-14..2027-05-22).
- [x] UEFA Uluslar Ligi'ni ekle (`nations-league`, ESPN'in herkese açık `uefa.nations` scoreboard JSON kaynağı; 2026/27 sezonu).
- [x] La Liga'yı ekle (`la-liga-2026`, 380 kayıt, 38 tur x 10, 2026-08-15..2027-05-30); `00:00:00Z` yer tutucusunu bilinmeyen saat say.
- [ ] Saati belli olmayan maçların yaklaşık tarihini ayrı alanda tut ve göster.

## Daha sonra

- [x] İkinci organizasyonu farklı bir kaynak/formatla ekleyerek adaptör yapısını doğrula (ESPN scoreboard JSON).
- [ ] ICS ve diğer API formatları için adaptörler ekle.
- [x] Bayraksız `matches`/`next`/`sync` tüm ligleri kapsar (configsiz
  default-all, 2026-09-04 kararı); ayrı takip listesi/config ihtiyacı kalktı.
- [x] Çoklu lig birleşimi: `--league` yoksa tüm önbellekler birleşir ve
  başlama saatine göre sıralanır; eksik lig uyarı+hint ile atlanır.
  Virgüllü `--league a,b` ayrıca eklenmedi.
- [ ] Kaynaklar arasında takım kimliklerini eşleştir; aynı takımın farklı organizasyonlardaki maçlarını birleştir.
- [ ] SQLite ve maç değişiklik geçmişine geç.
- [ ] Kaynak önceliği, çakışma çözümü ve yedek kaynak davranışını belirle.
- [ ] Ortak sorgu katmanını kullanan HTTP API ve web arayüzü geliştir.
- [ ] İhtiyaç halinde MCP arayüzü ekle.
- [ ] Seçilen maçları takvime aktarmak için ICS çıktısı ekle.
