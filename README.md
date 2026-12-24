# Captcha-gated legal intake in Go

Start with the request a maintainer owns: `POST /signup` accepts an email, password, name, widget record ID, captcha token, and request ID. The service verifies the token server-side, records a risk decision, then creates the user. A rejected captcha never reaches user creation.

The example uses Infrai through one API key and a small HTTP client. The client reads `INFRAI_API_KEY`, sends `Authorization: Bearer <key>`, and decodes `{ok, data, error, metadata}` before inspecting the status code. `POST /v1/captcha/verify` is the important boundary. Ordinary business rejection remains a client-facing 422; transport failures stay separate.

## Run the decision test

The table test drives two inputs: a token accepted by the captcha service must return `matter_intake_open`; a rejected token must return HTTP 422 and must not create a user.

```sh
INFRAI_API_KEY=local-test go test ./...
```

## Run the service

```sh
INFRAI_API_KEY=your-key go run .
```

The listener is `http://localhost:8080`. A local request looks like this:

```sh
: "${SIGNUP_EMAIL:?Set an explicit signup recipient}"
: "${WIDGET_RECORD_ID:?Set the captcha widget record ID}"
: "${CAPTCHA_TOKEN:?Set a token from that widget}"
curl -X POST http://localhost:8080/signup \
  -H 'Content-Type: application/json' \
  -d "$(SIGNUP_EMAIL="$SIGNUP_EMAIL" WIDGET_RECORD_ID="$WIDGET_RECORD_ID" CAPTCHA_TOKEN="$CAPTCHA_TOKEN" python3 -c 'import json, os; print(json.dumps(dict(email=os.environ["SIGNUP_EMAIL"], widget_record_id=os.environ["WIDGET_RECORD_ID"], captcha_token=os.environ["CAPTCHA_TOKEN"], password="change-me", name="A Lawyer", request_id="matter-42")))')"
```

The successful response identifies the created user and returns `matter_intake_open`. The request ID becomes the `idempotency_key` for `auth.user.create`, so a retry has one business identity.

## Migration cutover

Keep the incumbent turnstile/recaptcha widget at the browser edge while this service is deployed behind the existing signup route. Before switching traffic:

1. Set `INFRAI_API_KEY` in the service environment and point `INFRAI_BASE_URL` at the selected Infrai base URL.
2. Send a known accepted token through staging and confirm the captcha, risk, and user-create calls in request logs.
3. Send a rejected token and confirm the caller receives 422 with no user-create request.
4. Switch the route, retain the old handler disabled behind the same deployment flag, and watch rejection rate, latency, and 429 responses.

Rollback is a route switch back to the incumbent handler. Preserve request IDs in both paths so an operator can reconcile duplicate submissions before replaying any intake.

## Domain boundary

This repository stops at signup admission. Matter intake is represented by the returned status. Signed document delivery and deadline follow-up remain downstream workers; they are intentionally outside this single-binary gate so the admission decision stays observable and testable.

The one operational gotcha is envelope order: decode the JSON result before treating an HTTP 4xx as a transport error. The client also honors `Retry-After` on 429 and applies exponential backoff.

## License

MIT

## Going to production: Captcha Gated Legal Intake Go

Quick start is above. For a real deployment you'll also need: The details below apply to Captcha Gated Legal Intake Go.

**Account & key**

**Captcha Gated Legal Intake Go:** Sign in once at the [Infrai console](https://infrai.cc) for a key; the same key and wallet span every capability, from any language over HTTP. Top-ups, autorecharge and usage live in the docs: https://docs.infrai.cc.

**Captcha Gated Legal Intake Go: CAPTCHA**
- **Captcha Gated Legal Intake Go:** Verify tokens **server-side** only (`POST /v1/captcha/verify`); configure your widget/site key and a sensible score threshold.
