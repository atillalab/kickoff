# Kickoff

Farklı kaynaklardan futbol fikstürlerini toplayan, CLI ve AI agent’larla sorgulanabilen Go projesi.

## Durum

Proje kurulum aşamasındadır. CLI henüz uygulanmadı; aşağıdaki komutlar planlanan arayüzü gösterir.

## İlk sürüm

- Premier League için Fixture Download JSON adaptörü.
- Yerel JSON önbelleği ve günlük senkronizasyon.
- Bugünün, önümüzdeki günlerin ve bir takımın sıradaki maçları.
- İnsanlar için tablo, AI agent’lar için JSON çıktı.
- Kaynak ve son güncelleme bilgisinin korunması.

CLI, adaptör, veri modeli, depolama ve sorgu katmanları ayrı tutulacak. Daha sonra farklı organizasyonlar, ICS/API adaptörleri ve web arayüzü eklenecek. İlk sürüm kendi içinde LLM çalıştırmayacak.

## Kurulum

Şu anda çalıştırılabilir sürüm yoktur. Go modülü `github.com/atillalab/kickoff` olarak tanımlanmıştır. CLI uygulandıktan sonra hedef kurulum komutu:

```bash
go install github.com/atillalab/kickoff/cmd/kickoff@latest
```

Bu komut ilk CLI sürümü yayımlanmadan çalışmaz.

## Planlanan kullanım

```bash
kickoff sync --league premier-league
kickoff matches --today
kickoff matches --days 7 --timezone Europe/Istanbul
kickoff next --team Arsenal
kickoff matches --today --json
kickoff leagues
```

İlk sürümde varsayılan organizasyon Premier League, varsayılan saat dilimi `Europe/Istanbul` olacak. `--days 7`, seçilen saat diliminde bugün dahil yedi takvim gününü kapsayacak. Maç bulunamaması ile verinin alınamaması ayrı sonuçlar olarak gösterilecek.

## Veri kaynağı

İlk adaptör için [Fixture Download](https://fixturedownload.com/) planlanmaktadır. Doğrudan sezon JSON adresi, kullanım koşulları ve değişikliklerin güncellenme davranışı uygulama sırasında doğrulanmalıdır. Üçüncü taraf verileri proje lisansının kapsamına girmez.

## Yol haritası

[TODO.md](TODO.md)

## Lisans

[MIT](LICENSE)
