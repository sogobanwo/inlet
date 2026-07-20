/** Error returned for non-2xx API responses. */
export class InletApiError extends Error {
  readonly status: number;
  readonly requestId?: string;
  readonly body?: unknown;

  constructor(status: number, message: string, requestId?: string, body?: unknown) {
    super(message);
    this.name = "InletApiError";
    this.status = status;
    this.requestId = requestId;
    this.body = body;
  }
}

/** Thrown when a webhook signature fails verification. Treat as a 400. */
export class WebhookVerificationError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "WebhookVerificationError";
  }
}
