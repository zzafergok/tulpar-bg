# TULPAR-BG (Backend + Go)

**TULPAR-BG**, Go ekosisteminin kendi idiomlarıyla (**package-by-feature + `internal/` + spec-first OpenAPI + `sqlc` + `River`**) kurgulanmış, üretime hazır backend şablonudur. Elle yazılan DTO/sorgu tekrarı yerine HTTP sözleşmesi [api/openapi.yaml](api/openapi.yaml)'dan (`oapi-codegen` strict server), veritabanı erişimi ise `db/queries/*.sql` dosyalarından (`sqlc`) otomatik üretilir.

---

## İçindekiler

- [TULPAR-BG (Backend + Go)](#tulpar-bg-backend--go)
  - [İçindekiler](#i̇çindekiler)
  - [Teknoloji Yığını](#teknoloji-yığını)
  - [Mimari ve Katman Kuralları](#mimari-ve-katman-kuralları)
  - [Klasör Yapısı](#klasör-yapısı)
  - [Önkoşullar ve Hızlı Başlangıç](#önkoşullar-ve-hızlı-başlangıç)
    - [Gereksinimler](#gereksinimler)
    - [Kurulum](#kurulum)
  - [Ortam Değişkenleri (`.env`)](#ortam-değişkenleri-env)
  - [Komutlar (`Taskfile.yml`)](#komutlar-taskfileyml)
  - [Kod Üretimi ve Yeni Modül Ekleme](#kod-üretimi-ve-yeni-modül-ekleme)
  - [CLI Operasyonları](#cli-operasyonları)
  - [📄 Lisans](#-lisans)

---

## Teknoloji Yığını

| Katman                       | Teknoloji                                                                                                                                                 |
| :--------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Dil & Runtime**            | Go 1.27+ (`go.mod` toolchain sabitli), `Taskfile`, `air` (live reload)                                                                                    |
| **HTTP & Sözleşme**          | `net/http` + `chi` v5 + `oapi-codegen` (`StrictServerInterface`) + `nethttp-middleware`                                                                   |
| **Veritabanı & Migration**   | PostgreSQL + `pgx/v5` + `sqlc` + binary içine gömülü `goose` (`db/migrations/embed.go`)                                                                   |
| **Arka Plan İşleri**         | PostgreSQL tabanlı `River` (`riverpgxv5` ile transaction içi job ekleme)                                                                                  |
| **Önbellek & Rate Limit**    | Redis (`go-redis/v9`) + `httprate` (`httprate-redis`)                                                                                                     |
| **Güvenlik & Auth**          | `golang-jwt/jwt/v5`, Argon2id (`DummyVerify` + `NeedsRehash`), SHA-256 Refresh Token Rotation + Reuse Detection, RBAC, Idempotency-Key                    |
| **Log & Gözlemlenebilirlik** | `log/slog` (context'ten `request_id`/`user_id`), OpenTelemetry (`otelhttp`, `otelpgx`), dahili `:9090` portunda Prometheus `/metrics` & opsiyonel `pprof` |
| **E-posta & Depolama**       | `go-mail` (yerelde log fallback) + `aws-sdk-go-v2` S3 presigned URL                                                                                       |
| **Test & Kalite**            | `testing`, `testify`, `goleak`, `-race -shuffle=on`, `golangci-lint` v2 (`depguard`, `gosec`, `wrapcheck`), `gofumpt`, `govulncheck`                      |

---

## Mimari ve Katman Kuralları

1. **Tek Yönlü Bağımlılık (`depguard`):** `internal/platform/**` paketleri `internal/modules` ve `internal/http` import edemez.
2. **SQL İzolasyonu:** `internal/gen/db` yalnızca `repository.go`, `platform/database`, `platform/queue` ve `internal/app` içinden kullanılabilir.
3. **Modül İzolasyonu:** `auth`, `user`, `audit` modülleri birbirinin iç paketlerini doğrudan import etmez; gerekli bağlantılar [internal/app/app.go](internal/app/app.go) içinde interface ile kurulur.
4. **Transaction Tutarlılığı:** `database.TxRunner.WithinTx` ve `queue.InsertTx` sayesinde DB kayıtları ile River işleri aynı transaction içinde commit edilir.

---

## Klasör Yapısı

```text
tulpar-bg/
├── api/                         # Tek kaynak OpenAPI 3.0.3 sözleşmesi & oapi-codegen.yaml
├── cmd/
│   ├── api/                     # HTTP API (:8080) + Admin metrics/pprof (:9090) giriş noktası
│   ├── worker/                  # River arka plan işçi süreci
│   └── cli/                     # migrate, seed, create-admin, healthcheck CLI
├── db/
│   ├── migrations/              # Binary içine gömülü goose SQL migration'ları
│   ├── queries/                 # sqlc sorgu tanımları
│   └── sqlc.yaml
├── deploy/                      # Multi-stage Dockerfile & docker-compose.yml
├── docs/                        # ADR kararları ve deploy/incident runbook'ları
├── internal/
│   ├── app/                     # Dependency wiring, HTTP/admin ve worker yaşam döngüsü
│   ├── config/                  # env v11 ile tip güvenli konfigürasyon ve Validate()
│   ├── gen/                     # Üretilen OpenAPI & sqlc kodu (elle düzenlemeyin)
│   ├── http/                    # Chi router, middleware'ler, error envelope, health uçları
│   ├── modules/                 # auth, user, audit feature modülleri
│   ├── platform/                # postgres, redis, river, jwt/argon2, s3, smtp, otel, slog
│   └── shared/                  # errs, cursor pagination, clock
├── tests/                       # Test yardımcıları ve uçtan uca E2E akış testleri
├── tools/modulegen/             # `task module:create` modül iskeleti üreticisi
├── .golangci.yml                # golangci-lint v2 + depguard kuralları
└── Taskfile.yml                 # Geliştirme, kod üretimi ve CI görevleri
```

---

## Önkoşullar ve Hızlı Başlangıç

### Gereksinimler

- Go `1.27+`
- Araçlar: `task` (`go-task`), `sqlc`, `oapi-codegen`, `goose`, `golangci-lint`, `gofumpt`, `govulncheck`, `air`
- Altyapı: PostgreSQL 14+ ve Redis 7+ (Docker Compose veya yerel kurulum)

### Kurulum

```bash
cp .env.example .env

# 1. Postgres, Redis, Mailpit ve MinIO servislerini başlatın (Docker kuruluysa)
task up

# 2. Ortam değişkenlerini yükleyin, migration ve seed çalıştırın
set -a; source .env; set +a
task migrate:up
task seed

# 3. API sunucusunu (:8080 API, :9090 metrics) başlatın
go run ./cmd/api    # veya live reload için: task dev

# 4. Ayrı terminalde River worker'ını başlatın
go run ./cmd/worker
```

Seed ile oluşturulan örnek kullanıcılar:

- Admin: `admin@tulpar.dev` / `Password123!`
- Kullanıcı: `user@tulpar.dev` / `Password123!`

Canlı uç noktalar:

- `GET http://127.0.0.1:8080/health/live`
- `GET http://127.0.0.1:8080/health/ready`
- `GET http://127.0.0.1:8080/openapi.json`
- `GET http://127.0.0.1:9090/metrics`

---

## Ortam Değişkenleri (`.env`)

Tüm alanlar [internal/config/config.go](internal/config/config.go) içinde yüklenir ve `Validate()` ile doğrulanır:

| Değişken                                          | Açıklama                                         | Varsayılan                     |
| :------------------------------------------------ | :----------------------------------------------- | :----------------------------- |
| `APP_ENV` / `LOG_LEVEL`                           | Çalışma ortamı ve log seviyesi                   | `local` / `info`               |
| `HTTP_ADDR` / `ADMIN_ADDR`                        | Genel API ve dahili admin portları               | `:8080` / `:9090`              |
| `PPROF_ENABLED`                                   | `:9090` altında `/debug/pprof/*` açar            | `false`                        |
| `CORS_ORIGINS`                                    | Virgülle ayrılmış izinli origin listesi          | `*`                            |
| `DB_URL` / `AUTO_MIGRATE`                         | PostgreSQL DSN ve başlangıç migration bayrağı    | zorunlu / `false`              |
| `DB_MAX_CONNS` / `DB_STATEMENT_TIMEOUT`           | Havuz boyutu ve sorgu zaman aşımı                | `20` / `10s`                   |
| `REDIS_URL`                                       | Redis bağlantı adresi                            | `redis://127.0.0.1:6379/0`     |
| `JWT_ACCESS_SECRET` / `JWT_REFRESH_SECRET`        | En az 32 karakter JWT & token secret'ları        | zorunlu                        |
| `JWT_ACCESS_TTL` / `JWT_REFRESH_TTL`              | Access ve refresh oturum ömrü                    | `15m` / `720h`                 |
| `ARGON2_MEMORY_KB` / `ITERATIONS` / `PARALLELISM` | Argon2id maliyet parametreleri                   | `65536` / `2` / `1`            |
| `SMTP_ENABLED` / `SMTP_HOST` / `SMTP_PORT`        | SMTP e-posta gönderimi (`false` ise log'a yazar) | `false` / `127.0.0.1` / `1025` |
| `S3_ENDPOINT` / `S3_BUCKET` / `S3_REGION`         | S3/MinIO presigned URL yapılandırması            | MinIO lokal ayarları           |
| `OTEL_ENDPOINT` / `OTEL_SERVICE_NAME`             | OpenTelemetry gRPC exporter adresi               | `""` / `tulpar-bg`             |

---

## Komutlar (`Taskfile.yml`)

```bash
task dev             # air ile live reload
task generate        # sqlc + oapi-codegen kod üretimi
task fmt             # gofumpt -w .
task lint            # golangci-lint run
task test            # go test -race -shuffle=on ./...
task test:unit       # yalnızca ./internal/... testleri
task test:int        # yalnızca ./tests/... E2E testleri
task cover           # ./internal/modules/... kapsama raporu
task vuln            # govulncheck ./...
task build           # bin/{api,worker,cli} derler
task up / task down  # Docker Compose servislerini yönetir
task ci              # generate, lint, test, vuln ve build kapısını çalıştırır
```

---

## Kod Üretimi ve Yeni Modül Ekleme

1. [api/openapi.yaml](api/openapi.yaml) veya `db/` altında değişiklik yaptığınızda `task generate` çalıştırın.
2. Yeni iş modülü oluşturmak için:
   ```bash
   task module:create -- products
   ```
   Bu komut `internal/modules/products/` şablonunu, migration dosyasını ve `db/queries/products.sql` dosyasını üretir; ardından `api/openapi.yaml` rotalarını ekleyip `task generate` çalıştırın ve [internal/app/app.go](internal/app/app.go) ile [internal/http/server_impl.go](internal/http/server_impl.go) içinde bağlayın.

---

## CLI Operasyonları

```bash
go run ./cmd/cli migrate up          # goose + River migration'larını uygular
go run ./cmd/cli migrate down        # son goose migration'ını geri alır
go run ./cmd/cli migrate status      # migration durumunu gösterir
go run ./cmd/cli migrate create foo  # yeni zaman damgalı SQL migration oluşturur
go run ./cmd/cli seed                # admin ve demo kullanıcı ekler (idempotent)
go run ./cmd/cli create-admin --email ops@acme.dev --password 'ChangeMe123!'
go run ./cmd/cli healthcheck         # Postgres & Redis erişimini doğrular
```

---

## 🚀 CLI Kullanımı ve Sürümleme (Roadmap)

Bu şablon doğrudan klonlanabileceği gibi **`create-tulpar` CLI** üzerinden tekli proje veya full-stack kombinasyon (Backend + Web + Mobil) olarak da başlatılabilir:

```bash
npx create-tulpar my-app --template tulpar-bg
```

- **Mevcut Durum:** CLI şu aşamada doğrudan `main` dalının en güncel halini çeker.
- **Planlanan Geliştirme (Tag Bazlı Sürümleme):** İleriki geliştirme aşamasında tüm `tulpar-*` repolarında Git tag/release bazlı sürümleme (`v1.0.0` vb.) devreye alınacak; CLI üzerinden belirli bir sürüm etiketine sabitleme desteği eklenecektir.

---

## 📄 Lisans

Bu proje [MIT Lisansı](LICENSE) altında lisanslanmıştır.
