# Kickoff

Farklı kaynaklardan futbol fikstürlerini toplayan, CLI ve AI agent’larla sorgulanabilen Go projesi.

## Durum

`v0.1.0` çalışır durumda: Premier League, UEFA Şampiyonlar Ligi,
UEFA Avrupa Ligi, UEFA Konferans Ligi, Süper Lig, La Liga ve UEFA Uluslar Ligi
(Fixture Download ve ESPN herkese açık JSON), organizasyon/sezon bazında
yerel JSON önbelleği, `sync`/`matches`/`next`/`leagues` komutları,
tablo ve `--json` çıktıları.

## İlk sürüm

- Premier League için Fixture Download JSON adaptörü.
- Yerel JSON önbelleği ve günlük senkronizasyon (`kickoff sync`,
  macOS `launchd` örneği: `docs/launchd/com.atillalab.kickoff.sync.plist`).
- Bugünün, önümüzdeki günlerin ve bir takımın sıradaki maçları.
- İnsanlar için tablo, AI agent’lar için JSON çıktı (`AGENT.md`).
- Kaynak ve son güncelleme bilgisinin korunması; 30 saati aşan veri
  `stale` olarak işaretlenir.

CLI, adaptör (`internal/adapter`), veri modeli (`internal/model`),
depolama (`internal/storage`) ve sorgu (`internal/query`) katmanları
ayrıdır. İlk sürüm kendi içinde LLM çalıştırmaz.

## Kurulum

```bash
brew tap atillalab/tap
brew install kickoff
```

Alternatif (Go ile):

```bash
go install github.com/atillalab/kickoff/cmd/kickoff@v0.5.0
```

## Kullanım

```bash
kickoff sync
kickoff sync --league super-lig
kickoff matches --today
kickoff calendar --today --league super-lig --open
kickoff calendar --today --all-leagues --select --open
kickoff matches --tomorrow
kickoff matches --league champions-league --days 7
kickoff matches --days 7 --timezone Europe/Istanbul
kickoff next --team Arsenal
kickoff next --league champions-league --team Galatasaray
kickoff matches --today --json
kickoff leagues
```

Her ligin önbelleği ayrı dosyadadır (`epl-2026.json`,
`champions-league-2026.json`, `europa-league-2026.json`,
`conference-league-2026.json`, `super-lig-2026.json`,
`la-liga-2026.json`); bayraksız
`kickoff sync` hepsini günceller, `--league` tek lige indirir.
Uluslar Ligi önbelleği `nations-league-2026.json` olarak tutulur.
Bayraksız `matches`/`next` tüm ligleri birleştirir; önbelleği olmayan
lig stderr uyarısıyla atlanır ve hangi `sync` komutunun gerektiği yazılır.

`calendar` komutu seçilen gün aralığını Apple Takvim’in açabildiği `.ics`
dosyasına aktarır. Varsayılan dosya adı `kickoff-matches-YYYY-MM-DD.ics`
olur. `--open` dosyayı macOS’ta varsayılan takvim uygulamasında açar;
`--output FILE` ile hedef dosya seçilebilir. Başlangıç saati belirsiz
maçlar dışarıda bırakılır.

`--all-leagues` tüm desteklenen liglerin önbelleklerini birleştirir;
`--select` maçları numaralandırıp seçim ister. `1`, `1,3` veya `1-3`
gibi seçimler yapılabilir.
Bayrak verilmezse tüm ligler sorgulanır (`--league` tek lige filtreler),
varsayılan saat dilimi `Europe/Istanbul`’dur. `--days 7`, seçilen saat diliminde bugün dahil
yedi takvim gününü kapsar. Çıkış kodları: `0` başarı (boş sonuç dahil),
`1` veri/çalışma hatası (önbellek yok, eşitleme başarısız, takım
bulunamadı), `2` kullanım hatası. `--json` modunda stdout yalnızca
JSON içerir; tanılama mesajları stderr’e gider. Maç bulunamaması ile
verinin alınamaması ayrı sonuçlardır (`freshness.hasCache` / `stale`
alanlarına bakın; ayrıntılar `AGENT.md`).

## Veri kaynakları

[Fixture Download](https://fixturedownload.com/) sezon beslemeleri:

- Premier League: `https://fixturedownload.com/feed/json/epl-2026`
  (2026/27, 380 maç).
- UEFA Şampiyonlar Ligi:
  `https://fixturedownload.com/feed/json/champions-league-2026`
  (2026/27, 144 maç; yalnızca lig aşaması — 8 tur x 18.
  Ön eleme ve eleme turları bu beslemede yoktur).
- UEFA Avrupa Ligi:
  `https://fixturedownload.com/feed/json/europa-league-2026`
  (2026/27, 144 maç; yalnızca lig aşaması — 8 tur x 18.
  Ön eleme ve eleme turları bu beslemede yoktur).
- UEFA Konferans Ligi:
  `https://fixturedownload.com/feed/json/conference-league-2026`
  (2026/27, 108 maç; yalnızca lig aşaması — 6 tur x 18.
  Ön eleme ve eleme turları bu beslemede yoktur).
- Süper Lig:
  `https://fixturedownload.com/feed/json/super-lig-2026`
  (2026/27, 306 maç, 34 tur x 9).
- La Liga:
  `https://fixturedownload.com/feed/json/la-liga-2026`
  (2026/27, 380 maç, 38 tur x 10). Saati açıklanmamış maçlar beslemede
  `00:00:00Z` ile gelir; `kickoff` bunları saati bilinmeyen maç sayar ve
  saat açıklanana kadar `matches`, `next` ve `calendar` çıktılarında göstermez.
- UEFA Uluslar Ligi: [ESPN herkese açık scoreboard JSON](https://site.api.espn.com/apis/site/v2/sports/soccer/uefa.nations/scoreboard)
  (`uefa.nations`; 2026/27 sezonu için yıl bazlı `dates=2026` ve `dates=2027` sorguları).
Tarih biçimi UTC (`2006-01-02 15:04:05Z`), günlük güncellenir, şema
önceden haber verilmeden değişebilir. Kullanım: kişisel ve ticari
olmayan; yeniden dağıtım/yayım için yazılı izin gerekir
([koşullar](https://fixturedownload.com/terms)). Üçüncü taraf verileri
proje lisansının kapsamına girmez. Erteleme/iptal için açık alan yoktur;
saat değişikliği aynı maç kimliğiyle yeni `startTime` olarak görünür.

## Yol haritası

[TODO.md](TODO.md)

## Lisans

[MIT](LICENSE)
