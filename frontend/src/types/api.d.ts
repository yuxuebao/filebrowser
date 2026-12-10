type ApiMethod = "GET" | "POST" | "PUT" | "DELETE" | "PATCH";

/** Upload progress consumer: XHR emits ProgressEvent, TUS emits {loaded}. */
type UploadProgress = ProgressEvent | { loaded: number };
type UploadProgressCallback = (event: UploadProgress) => void;

type ApiContent =
  | Blob
  | File
  | Pick<ReadableStreamDefaultReader<Uint8Array>, "read">
  | "";

interface ApiOpts {
  method?: ApiMethod;
  headers?: Record<string, string>;
  body?: BodyInit | null;
  signal?: AbortSignal;
}

interface TusSettings {
  retryCount: number;
  chunkSize: number;
}

type ChecksumAlg = "md5" | "sha1" | "sha256" | "sha512";

interface Share {
  hash: string;
  path: string;
  expire: number; // Unix timestamp (seconds); 0 means never expires
  userID?: number;
  hasPassword?: boolean;
  username?: string;
}

interface SearchParams {
  [key: string]: string;
}
