# AGENTS.md

`tulpar-bg` (Go backend şablonu) üzerinde çalışan otonom kodlama ajanları ve geliştiriciler için mimari, güvenlik ve kalite rehberi.

---

## 1. Mimari Felsefe ve Paket Sınırları

`tulpar-bg`, idiomatik Go yapısında **package-by-feature (`internal/modules/<feature>`)**, **spec-first OpenAPI (`api/openapi.yaml` → `oapi-codegen`)** ve **derleme zamanı tipli SQL (`sqlc` + `pgx/v5` + `goose` + `River`)** üzerine kuruludur. Sınırlar [.golangci.yml](.golangci.yml) içindeki `depguard` kurallarıyla zorlanır:

- **`cmd/{api,worker,cli}/`:** İnce giriş noktalarıdır. Config yükler, `internal/app` başlatır, `SIGINT`/`SIGTERM` yönetir; iş mantığı içermez.
- **`internal/app/`:** Composition root (PostgreSQL, Redis, River, mail, storage, modüller, HTTP router ve `:9090` admin/metrics sunucusu burada bağlanır).
- **`internal/config/`:** `caarlos0/env/v11` ile parse edilir ve `Config.Validate()` başlangıç kontrollerini uygular.
- **`internal/shared/`:** Bağımlılıksız ortak paketler (`errs`, `pagination`, `clock`).
- **`internal/platform/`:** Teknik adaptörler (`database`, `cache`, `queue`, `auth`, `mail`, `storage`, `httpclient`, `logger`, `telemetry`). **`internal/modules` veya `internal/http` paketlerini ASLA import etmez.**
- **`internal/http/`:** HTTP katmanı (`respond`, `middleware`, `health`, `router`, `server_impl`).
- **`internal/modules/<feature>/`:** Özellik dilimleri (`auth`, `user`, `audit`):
  - Tipik dosyalar: `model.go`, `errors.go`, `repository.go`, `service.go`, `handler.go`, `mapper.go`, `jobs.go` (yalnızca modülün ihtiyaç duydukları bulunur).
  - `internal/gen/db` paketi yalnızca `repository.go`, `platform/database`, `platform/queue` ve `internal/app` içinde import edilebilir.
  - Modüller birbirinin iç paketlerini import etmez; modüller arası iletişim `internal/app` üzerinden bağlanan tüketici arayüzleriyle (interface) yapılır.

---

## 2. Değişmez Kurallar

1. **Hata Yönetimi:** Hata asla yutulmaz (`_ = ...` yalnızca `defer close` gibi best-effort temizlikte kullanılır). Dış/infra hataları `%w` ile sarmalanır (`wrapcheck` zorunlu). `errors.Is` / `errors.As` kullanılır. `internal/` içinde `panic`, `log.Fatal`, `os.Exit` ve `fmt.Print*` yasaktır (`forbidigo`).
2. **Context İletimi:** Her I/O fonksiyonu ilk parametre olarak `ctx context.Context` alır.
3. **Transaction & Outbox/River Tutarlılığı:** Çok adımlı servis işlemleri `database.TxRunner.WithinTx(ctx, ...)` içinde çalışır. Arka plan işleri `txCtx` içinde `queue.InsertTx(ctx, ...)` ile eklenir; böylece DB yazımı ile River job kaydı tek transaction'da commit edilir.
4. **İç Detay Sızdırmama:** Handler'lar `*errs.Error` döndürür; [internal/http/respond](internal/http/respond) bunu `api.ErrorEnvelope` formatına dönüştürür. Beklenmeyen 5xx hatalar sunucuda loglanır, istemciye yalnızca `INTERNAL_ERROR` döner.
5. **Güvenlik Standartları:**
   - Kısa ömürlü access JWT + 32 byte rastgele refresh token; DB'de keyed SHA-256 hash saklanır, `subtle.ConstantTimeCompare` ile karşılaştırılır, her yenilemede rotate edilir ve reuse tespitinde tüm session ailesi (`family_id`) iptal edilir.
   - Login sırasında bilinmeyen e-posta adreslerinde timing farkını önlemek için `PasswordHasher.DummyVerify` çalıştırılır; maliyet parametreleri yükseldiğinde `NeedsRehash` ile login sırasında şeffaf güncelleme yapılır.
   - `PPROF_ENABLED=true` yalnızca dahili admin portunda (`ADMIN_ADDR=:9090`) açılır, asla genel API portunda (`HTTP_ADDR=:8080`) yayınlanmaz.

---

## 3. Kod Üretimi (`task generate`) ve Yeni Modül

`internal/gen/api/*` ve `internal/gen/db/*` dosyalarını **asla elle düzenlemeyin**:

1. HTTP sözleşmesi için [api/openapi.yaml](api/openapi.yaml) dosyasını güncelleyin.
2. Veritabanı şeması için `db/migrations/` altında yeni `.sql` dosyası oluşturun (`task migrate:create <isim>` ile `YYYYMMDDHHMMSS_<isim>.sql` üretilir).
3. Sorgular için `db/queries/*.sql` dosyalarını düzenleyin.
4. `task generate` çalıştırın (`sqlc generate` + `oapi-codegen`).

Yeni modül eklemek için kopyalama yapmak yerine scaffold aracını kullanın:

```bash
task module:create -- orders
```

Bu komut `internal/modules/orders/{model,errors,repository,service,service_test}.go`, sıralı migration (`000XX_create_orders.sql`) ve `db/queries/orders.sql` üretir. Ardından gerekiyorsa `api/openapi.yaml`'a endpoint ekleyip `task generate` çalıştırın ve `internal/app/app.go` içinde bağlayın.

---

## 4. Zorunlu Doğrulama Kapısı

Her değişiklikten sonra aşağıdaki adımların tümü hatasız geçmelidir:

```bash
task generate   # OpenAPI & sqlc kod üretimi güncel mi
task fmt        # gofumpt -w .
task lint       # golangci-lint v2 (depguard, wrapcheck, gosec, revive, contextcheck)
task test       # go test -race -shuffle=on ./... (unit + Postgres/Redis E2E + goleak)
task vuln       # govulncheck ./...
task build      # bin/api, bin/worker, bin/cli statik binary derlemesi
```
