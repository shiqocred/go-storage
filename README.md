# React Storage Service

Storage service internal berbasis Go Fiber untuk menerima **upload stream**, menyimpan file ke filesystem, dan menyimpan metadata file ke PostgreSQL.

Auth token/JWT tidak dipakai. Akses browser dikontrol dengan **CORS** lewat `CORS_ORIGINS`.

```mermaid
sequenceDiagram
  participant FE as Frontend
  participant Next as Backend Next.js
  participant Storage as Go Fiber Storage
  participant PG as PostgreSQL
  participant FS as Filesystem

  FE->>Next: Upload file product
  Next->>Next: Generate cuid2 + tentukan folder
  Next->>Storage: Forward binary stream + headers metadata
  Storage->>Storage: CORS check
  Storage->>FS: Simpan file stream
  Storage->>PG: Simpan metadata file
  Storage-->>Next: Metadata JSON
  Next-->>FE: Response
```

## Fitur

- Satu metode upload: **raw upload stream** via `POST /v1/files`.
- Tidak menggunakan multipart dan tidak menggunakan chunk agar API tetap simpel.
- Tidak ada token/JWT untuk storage API.
- CORS configurable via `CORS_ORIGINS`.
- Auto-create folder jika belum ada.
- Metadata file di PostgreSQL: `id`, `folder`, nama asli, path storage, MIME type, size, `productId`, metadata JSONB tambahan.
- View file tetap bisa diproxy lewat backend Next.js dengan `GET /v1/files/:id`.

## Menyiapkan PostgreSQL

Contoh cepat via Docker:

```bash
docker run --name react-storage-postgres \
  -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=react_storage \
  -p 5432:5432 \
  -d postgres:16
```

Service akan membuat table `files` otomatis saat start.

## Menjalankan service

```bash
go mod tidy
DATABASE_URL='postgres://postgres:postgres@localhost:5432/react_storage?sslmode=disable' \
CORS_ORIGINS='http://localhost:3000' \
go run ./cmd/server
```

Environment yang tersedia:

| Env              | Default                                                                     | Keterangan                                                                                      |
| ---------------- | --------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `ADDRESS`        | `:8080`                                                                     | alamat Fiber listen                                                                             |
| `STORAGE_ROOT`   | `./data/files`                                                              | lokasi file                                                                                     |
| `DATABASE_URL`   | `postgres://postgres:postgres@localhost:5432/react_storage?sslmode=disable` | PostgreSQL DSN                                                                                  |
| `CORS_ORIGINS`   | `*`                                                                         | comma-separated allowed origins, contoh `http://localhost:3000,https://app.example.com`         |
| `MAX_BODY_BYTES` | `0`                                                                         | limit body Fiber; rekomendasi product image: `10485760` untuk 10 MB atau `52428800` untuk 50 MB |

## Endpoint

### Health

```http
GET /healthz
```

### Upload stream

```http
POST /v1/files
X-File-Id: <cuid2 dari Next.js backend>
X-Folder: products/<productId>
X-Filename: image.png
X-Product-Id: <productId>
X-Metadata: {"alt":"..."}
Content-Type: image/png

<binary stream>
```

### View file

```http
GET /v1/files/:id
```

### Metadata

```http
GET /v1/files/:id/meta
```

### Delete

```http
DELETE /v1/files/:id
```

## Cara upload stream

1. FE upload file ke backend Next.js.
2. Backend Next.js validasi ukuran dan MIME type.
3. Backend Next.js generate `id` pakai cuid2.
4. Backend Next.js menentukan folder, misalnya `products/<productId>`.
5. Backend Next.js forward `req.body` langsung ke Go storage.
6. Go storage simpan file, lalu simpan metadata.

Karena pakai stream, file tidak dibaca full ke memory oleh Go storage.

## Contoh Frontend

```ts
async function uploadProductImage(productId: string, file: File) {
  const maxSize = 10 * 1024 * 1024;

  if (file.size > maxSize) {
    throw new Error("File terlalu besar. Maksimal 10MB.");
  }

  const res = await fetch(`/api/products/${productId}/image`, {
    method: "POST",
    headers: {
      "content-type": file.type || "application/octet-stream",
      "x-filename": file.name,
      "content-length": String(file.size),
    },
    body: file,
  });

  if (!res.ok) throw new Error("Upload failed");
  return res.json();
}
```

## Contoh Backend Next.js App Router

```ts
// app/api/products/[productId]/image/route.ts
import { createId } from "@paralleldrive/cuid2";

export const runtime = "nodejs";

const STORAGE_URL = process.env.STORAGE_URL!;
const MAX_UPLOAD_SIZE = 10 * 1024 * 1024;
const ALLOWED_CONTENT_TYPES = new Set([
  "image/jpeg",
  "image/png",
  "image/webp",
]);

export async function POST(
  req: Request,
  ctx: { params: Promise<{ productId: string }> },
) {
  const { productId } = await ctx.params;

  const contentType =
    req.headers.get("content-type") ?? "application/octet-stream";
  const contentLength = Number(req.headers.get("content-length") ?? 0);
  const filename = req.headers.get("x-filename") ?? "product-image";

  if (!ALLOWED_CONTENT_TYPES.has(contentType)) {
    return Response.json(
      { message: "Tipe file tidak didukung" },
      { status: 415 },
    );
  }

  if (!contentLength || contentLength > MAX_UPLOAD_SIZE) {
    return Response.json(
      { message: "File terlalu besar. Maksimal 10MB." },
      { status: 413 },
    );
  }

  const id = createId();

  const storageRes = await fetch(`${STORAGE_URL}/v1/files`, {
    method: "POST",
    headers: {
      "X-File-Id": id,
      "X-Folder": `products/${productId}`,
      "X-Filename": filename,
      "X-Product-Id": productId,
      "X-Metadata": JSON.stringify({ source: "nextjs" }),
      "Content-Type": contentType,
      "Content-Length": String(contentLength),
    },
    body: req.body,
    duplex: "half",
  } as RequestInit & { duplex: "half" });

  return new Response(storageRes.body, {
    status: storageRes.status,
    headers: {
      "content-type":
        storageRes.headers.get("content-type") ?? "application/json",
    },
  });
}
```

## Contoh proxy view file dari Next.js

```ts
// app/api/files/[id]/route.ts
export const runtime = "nodejs";

const STORAGE_URL = process.env.STORAGE_URL!;

export async function GET(
  _req: Request,
  ctx: { params: Promise<{ id: string }> },
) {
  const { id } = await ctx.params;
  const storageRes = await fetch(`${STORAGE_URL}/v1/files/${id}`);

  return new Response(storageRes.body, {
    status: storageRes.status,
    headers: {
      "content-type":
        storageRes.headers.get("content-type") ?? "application/octet-stream",
      "content-disposition":
        storageRes.headers.get("content-disposition") ?? "inline",
      "cache-control": "private, max-age=60",
    },
  });
}
```
