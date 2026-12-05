# Crypto provider API v1

This internal API lets a separately deployed crypto service implement a protocol while Mythic keeps C2 transport, UUID framing, message-format processing, and callback routing. Agent wire messages do not change. Mythic passes the provider's registration, plaintext, ciphertext, and builder configuration as opaque bytes.

The Go contract is [contract.go](contract.go), the durable-storage types are [state_types.go](state_types.go), and [schema.json](schema.json) describes the JSON messages. The Go validators and this document define constraints that JSON Schema cannot express, including matching a response to its request. API v1 implements a single registration round trip. It does not implement a particular native cryptographic library.

`api_version` is matched exactly, by design. There is no version negotiation: Mythic rejects a provider that registers any other version, and a provider should reject requests for any other version. A later incompatible API takes a new version number and both sides change together.

`schema_conformance_test.go` checks that every schema definition lists the same properties as its Go wire type, and runs the schema's valid and invalid examples through Go validation. It does not evaluate JSON Schema, so the Mythic server module needs no schema-engine dependency; SDK and provider test suites can validate messages against `schema.json` directly. Request-dependent response requirements and decoded UTF-8 byte limits are Go-only checks: JSON Schema sees one message at a time and counts string characters rather than bytes.

## Registration and selection

Register the consuming container with `type: "crypto"` and `crypto_capabilities`:

```json
{
  "api_version": 1,
  "schemes": ["example"],
  "establishment": "single_round",
  "session_persistence": "durable",
  "max_message_bytes": 1048576,
  "result_retention_seconds": 3600
}
```

`establishment` must be `single_round`, the only establishment mode: one `begin_session` request carries the agent's registration and returns the reply. `session_persistence` is `durable` or `volatile`. Retention is at least 300 seconds, the lease of a callback exchange: while an exchange is live Mythic may repeat its provider requests, so their saved results must last that long. It is at most 2,147,483,647 seconds, the largest value Mythic's retention job can read. Scheme names are unique, start with an ASCII letter or digit, and contain at most 128 ASCII letters, digits, underscores, dots, or hyphens.

`max_message_bytes` is information for operators. It states the provider's own message limit, must be positive, and is at most 67,108,864 decoded bytes; Mythic does not enforce it. The provider enforces its limit itself: an oversized `open` or `seal` should fail with outcome `rejected`. Mythic bounds a request's `message` and `provider_json` to 67,108,864 bytes each, and the whole serialized request to 96 MiB so it fits RabbitMQ's default 128 MiB `max_message_size`; a request over either bound is not published and fails as unsent.

Persistence describes a provider guarantee. Mythic shows `session_persistence` and `max_message_bytes` to operators and acts on neither. Retention is enforced by Mythic: see [Retries and operation results](#retries-and-operation-results). Neither connects callback deletion to native session revocation.

The cost of retention falls on Mythic's database. For that long Mythic keeps every sealed reply of the provider's callbacks and every result the provider saves, and a saved `open` result holds the opened message. The provider must document its own admission limits and what happens when they are reached.

Select the provider explicitly with `provider:<registered-container-name>:<scheme>`, for example `provider:example-service:example`. Selections without the `provider:` prefix are handled by Mythic's built-in crypto or translation containers as usual. An invalid selection with the prefix is rejected.

Payload containers declare compatible external schemes in their payload-type sync definition with optional `supported_crypto_schemes: ["example"]`. Values are bare scheme identifiers, independent of a worker's registered name. The list contains at most 128 unique identifiers using the scheme naming rules above. An omitted or empty list means that the payload supports no external schemes; it does not affect built-in or translation-container selections. Every sync replaces the stored declaration, including resyncs that omit it. Mythic exposes this JSONB declaration read-only to operators and checks it for both build and C2 crypto parameters before asking a provider to prepare a profile. API builds, imported configurations and rebuilds use the same check. A compatible payload declaration does not replace the selected provider's own availability and capabilities checks.

## Provider RPC

Mythic publishes plain JSON requests on exchange `mythic_exchange`, routing key `<registered-container-name>_crypto_provider_rpc`, using its existing AMQP RPC reply/correlation mechanism. Responses are plain JSON objects too. The worker owns that RPC queue. Binary fields use padded RFC 4648 standard base64.

Authorization uses Mythic's existing `mythic-auth-context` AMQP header. Mythic creates a transient `mrtk_` token for each synchronous request, bound internally to its operation and the selected registered container. The token carries no operator identity or scopes, so Mythic RPCs that require a scope reject it; it authorizes storage calls for that container only. The request's `auth_context` is the same token. The provider adapter requires the header and body tokens to match, echoes the body token in its response, and propagates the incoming header on nested storage calls. This context expires when the synchronous call completes, including transport failure; it is not a deployment secret or durable business result.

Mythic validates the token only when a storage call presents it; a provider has no other way to check it. A provider that must answer only Mythic's requests returns a successful response only after Mythic has accepted one of that request's storage calls.

Mythic waits 10 seconds for a reply and publishes the same request up to three times. A provider that is slower than that receives the request again while it still works on the first copy, and only the reply to the latest copy is read. The authorization context stays valid across the attempts and is revoked when the last one ends; storage calls made after that are refused.

Mythic, the provider, the database, and the messaging infrastructure are trusted components. The API adds no application-level signature, MAC envelope, shared key, or confidentiality layer. RabbitMQ connection credentials and access controls remain deployment configuration.

Requests contain:

| Field | Meaning |
| --- | --- |
| `api_version` | `1` |
| `request_id` | Canonical lowercase UUID, retained across retries |
| `operation_scope_id` | Positive Mythic operation ID |
| `method` | One of the methods below |
| `scheme`, `profile_ref`, `session_ref` | Scheme and opaque provider references as applicable |
| `namespace`, `state_id` | Opaque durable state scope as applicable |
| `payload_uuid`, `next_uuid` | Canonical UUID routing claims for session establishment |
| `message` | Opaque bytes, base64 encoded |
| `provider_json` | Optional provider extension data |
| `auth_context` | Transient Mythic authorization context |

References have a 1,024-byte maximum at this boundary. Request/response messages, builder configuration, and provider JSON each have a 67,108,864-byte maximum, with additional JSON encoding and transport bounds. A provider may advertise a smaller message maximum.

Responses include `api_version`, the request's exact `request_id`, `operation_scope_id`, `auth_context`, and `success`. A failed response contains `error: {"code": "<provider-code>", "message": "<description>"}`. A successful response must omit `error`. Mythic rejects replies with mismatched request, operation, or authorization context. For `open` and `seal`, any returned nonempty profile/session/state references must also match the request. Providers must authorize every profile/session reference within the requested operation; the transient transport context does not establish ownership of arbitrary references.

Failure `code` is required; a human-readable `message` is optional. Mythic validates requests and correlated responses once at its provider invocation boundary. Providers and the storage RPC endpoint validate their own incoming requests independently.

Failures may include `error.outcome: "rejected"` or `"unresolved"`. `rejected` explicitly promises that continuing the session is safe and this failure leaves no unresolved cryptographic effect. `unresolved` means the caller cannot safely assume that promise. For `open` and `seal`, an omitted or empty outcome also means unresolved. Other nonempty outcomes are invalid. A failure report does not establish that native work had no effect unless it explicitly makes that promise.

A `rejected` seal is final. Mythic does not send that request again: it replaces the reply, as described under [Retries and operation results](#retries-and-operation-results), and the reply's contents are not delivered. Report a failure that may succeed later, such as a provider that is busy, as `unresolved`, even when nothing changed. Mythic then keeps the reply and repeats the same seal request when the agent retries.

| Method | Required request data | Successful response |
| --- | --- | --- |
| `prepare_profile` | `scheme` | Nonempty `profile_ref`; optional `agent_config`, `provider_json`, `namespace`, `state_id` |
| `begin_session` | `profile_ref`, nonempty `message`, `payload_uuid`, `next_uuid` | Nonempty `session_ref`, `namespace`, and reply `message`; optional `state_id`, `provider_json` |
| `open` | `session_ref`, `namespace`, opaque `message`; state/profile references from the binding | Plaintext `message` |
| `seal` | `session_ref`, `namespace`, plaintext `message`; state/profile references from the binding | Opaque encrypted `message` |

These are the only methods. Capabilities come from container sync, a retry repeats the original request, and Mythic does not revoke provider sessions. Storage `get_result` is a separate method used to reconcile durable commits.

`agent_config` contains arbitrary provider-defined bytes; its wire representation is standard base64. Mythic stores the raw bytes and projects them into builder JSON as the base64 string `provider_config`; no other message carries them. A builder decodes that string to recover the exact configuration bytes, then interprets them according to its selected provider. Builder JSON carries the usual `enc_key` and `dec_key` parameter fields; for a provider selection both are null. Mythic stores profile/session references and extension JSON without interpreting native cryptographic state.

`namespace`, `state_id` and `session_ref` together identify one session. The combination must be unique within an operation: Mythic refuses a `begin_session` result that repeats the identity of an existing session. A provider that keeps no state per session still returns a distinct `session_ref` for each one, for example one derived from `next_uuid`.

`payload_uuid` names the payload whose route received the registration. Mythic requires the check-in that follows to claim the same payload. A provider may bind the session to it or ignore it.

For `begin_session`, Mythic supplies an already allocated next routing UUID. The provider interprets the opaque initial message and produces its protocol's response, including whatever authenticated binding to that UUID the protocol requires. The agent learns `next_uuid` only from that reply: Mythic does not send it anywhere else, so a reply that omits it, or that the agent cannot authenticate, leaves the agent without its next route. Mythic preserves its existing outer UUID/base64 envelope and normal check-in/callback transitions.

## Retries and operation results

Mythic preserves a serialized request and request ID across AMQP timeout retries. Providers must detect reuse of the same request ID with different input and must return the saved outcome for an identical completed request instead of repeating cryptographic work. The storage RPC's `get_result` provides both: it returns the saved result for an identical request and `request_conflict` for a reused ID with a different digest.

Each provider defines its own request digest. It must exclude `auth_context`, and must stay stable for as long as saved results can be looked up, because changing it turns every retry of a saved request into a conflict. Storage calls carry it as 64 lowercase hexadecimal characters.

The same completed business result may be replayed with renewed transient authorization metadata. Echo the current request's `auth_context`; do not persist an expired token as an immutable part of the business outcome. Providers own recovery, expiration, and revocation semantics within their advertised retention period.

Providers own native state serialization, failure fencing, and session recovery. Mythic passes correlated `open` and `seal` requests and propagates their outcomes; an RPC acknowledgement failure does not impose a server-owned cryptographic session policy. Providers must retain completed results for exact request retries.

The exchange ledger described below assumes a single Mythic backend. Its claims and leases live in the database, but establishment also relies on in-process locks, and running several Mythic servers against one database has not been designed or tested for provider callbacks.

For callback request/reply traffic, Mythic retains the exact sealed response keyed by the session binding, routing UUID, and incoming ciphertext digest. An identical transport retry returns that response without opening or dispatching the message again. Mythic saves the logical application response, including known application errors, before translation. A translator timeout can therefore resume from the saved response without repeating application effects. Mythic then saves the exact serialized or translated bytes before sealing, so a lost provider acknowledgement can resume the same seal request after restart. Saving those bytes discards the logical response; atomically saving the final ciphertext discards the plaintext. Completed exchanges retain ciphertext and routing/deduplication metadata, not plaintext responses.

A short database transaction admits one application dispatch per route, including an authenticated initial check-in. A competing authenticated packet waits for the route (up to 10 seconds, Mythic's RPC timeout) and is then dispatched; its `open` result is kept under its original request ID, so waiting never discards an opened message. No database transaction or local exchange lock is held across application dispatch.

A claimed exchange stops blocking its route when it completes, when its owner releases it, or when its lease (5 minutes) expires. Mythic also releases every unanswered claim when it starts, because no process is dispatching them any more. The owner releases it after any failure it observes whose outcome is known: an application response that could not be saved, a failure before the seal request was sent, or a seal the provider explicitly `rejected`. A released exchange keeps its saved application response, so an identical retry of its packet can still complete it. An ambiguous seal (no trustworthy reply, or an `unresolved` outcome) keeps the route blocked; a packet that is still waiting when the admission timeout expires resumes that seal with its original request ID, exactly as an identical retry would. A reply that can never be sealed, because the provider `rejected` the seal or the request is too large to publish, is replaced by a short error response for the same action (`status: "error"`). The replacement is sealed under its own request ID, derived from the exchange's, and becomes the exchange's retained answer, so the agent's identical retry completes and the callback continues. The original reply's contents, including any tasks it carried, are not delivered, as with a lost reply under built-in crypto. Mythic marks the tasks the reply carried as failed, each with an error response saying why, and names them in an event-log warning. These include the tasks in its delegate messages, whether Mythic wrapped them for a P2P callback or they answer a P2P callback that uses built-in crypto. Tasks in a P2P callback's own provider reply stay as they are: Mythic keeps that reply for the callback's identical retry, which can still deliver them.

A claim can also end without a saved application response: Mythic restarted during dispatch, or the owner could not save the response and released the claim. That message's application effects may have happened and its reply is lost, as with a lost reply under built-in crypto. On a callback route, an identical retry of that packet is answered with the same kind of replacement error reply once the claim is released or its lease has expired. The reply has no `action`, because no response recorded one. Until then the retry gets a retryable error, because the owner may still be dispatching; an owner that finishes after a replacement was recorded keeps the replacement. On a staging route the retry dispatches the check-in again instead, once the claim is released or its lease has expired. The provider answers the same `open` request from its saved result, and the check-in finds the callback the session already has, so the agent still gets its callback UUID. If the provider no longer has that result and cannot open the message again, the check-in keeps failing and the agent registers again. This ledger does not provide exactly-once task execution across process crashes.

Mythic writes a warning to the operation event log when a provider fails an `open` or `seal` on a callback or check-in route (with the provider's failure code and outcome only, never message contents), when it replaces a reply, when a provider does not answer, and when a provider answers with a reply Mythic cannot accept because it is malformed or does not match its request. The last two are also reported during `begin_session`. Each warning's source names the route and the kind of problem, so repeats collapse into one entry with a count. Mythic resolves a "did not answer" warning when the provider next answers for that route, with a result, a failure of its own or a reply Mythic cannot accept, so a later outage opens a new entry. That bookkeeping is in memory: a warning raised before a Mythic restart stays unresolved until an operator resolves it. Failure and replaced-reply warnings report events and are left for operators to resolve.

### Obligations on agents

An agent built for a provider keeps Mythic's outer framing, base64 of the routing UUID followed by the provider's bytes, and follows these rules whatever the provider's protocol is.

- **Establish first.** The first message goes to the payload UUID and carries the provider's registration. The agent takes its next route only from the provider's authenticated reply, then sends an ordinary `checkin` on that route, claiming the same payload UUID. The check-in reply carries the callback UUID as usual. When a P2P parent forwards the registration, Mythic's reply gives the parent no UUID for the connection, because every agent built from the payload registers on the same one: the parent learns the child's callback UUID from `mythic_uuid` in the check-in reply. As for every agent, a message on a payload or staging route carries only its check-in: Mythic refuses delegates, responses, edges, alerts and proxy traffic there, so they wait for the callback UUID.
- **Resend the same bytes.** After a lost or failed reply, send the identical packet again. Mythic recognizes a packet by its route and the digest of its body and returns the reply it kept. A re-encrypted copy of the same message is a new message: Mythic dispatches it a second time, and on the route the provider's reply assigned it cannot be routed at all once the check-in has been processed. Mythic keeps the reply to the last packet of each route without a time limit, so the resend works however late it comes.
- **Register again when resending cannot succeed.** Mythic answers every message it could not process the same way, and its HTTP endpoint returns an empty 404, so an agent cannot tell a provider that refused its registration for good from one that is briefly unavailable. A refused registration fails again on every resend. An agent whose resent registration keeps failing for a few minutes, longer than Mythic's own retries, starts over with a new registration. So does an agent whose resent check-in keeps failing for longer than the 5-minute exchange lease; the callback that check-in may have created stays behind.
- **Accept a replacement reply.** In place of the expected reply Mythic may answer `{"status": "error", "error": "..."}`, with the message's `action` when it is known. That is the answer to the pending packet: the agent moves on, and whatever the original reply carried is not delivered again. That includes the `mythic_uuid` and `new_uuid` of its delegate entries, which tell a parent which callback a P2P connection belongs to. Mythic sends them again only in the reply to that child's next message, so a parent that routes by them cannot reach a newly connected child that sends nothing until it gets a task. Connecting the child again recovers it.
- **Stay within the provider's message limit.** Mythic does not split messages. An incoming message the provider rejects is never dispatched, and resending it cannot succeed. Nor does Mythic fit a reply to the limit: a reply the provider cannot seal is replaced, and the tasks and delegate messages it carried are not delivered. A P2P callback's delegate message that its provider refuses to seal, for example because each hop's encoding grew it past the limit, is dropped the same way. Mythic marks the tasks in either as failed, apart from those in a P2P callback's own provider reply, as above. An agent keeps what one request can bring back, for example with `tasking_size`, well inside the limit.

### Obligations on stateful providers

- **Undelivered seals.** A sealed reply can be lost in transport or replaced before delivery, and Mythic may seal a replacement under a new request ID. A provider must keep the session usable when a seal's output never reaches the agent.
- **DecryptBytes is an idempotent peek.** `MythicRPCCallbackDecryptBytes` on a provider callback opens the packet under the request ID that normal processing uses for the same packet: the binding, the route and the digest of the bytes after the UUID prefix. The provider returns one saved result to both, so a peek does not consume the message.
- **EncryptBytes is single-use.** `MythicRPCCallbackEncryptBytes` seals under a fresh request ID on every call. For a stateful provider each call advances the session and its output can be used once; calling it twice produces two different records.
- **Rows are bounded and permanent.** Storage rejects a state blob over 16 MiB or provider JSON over 1 MiB, and has no method that deletes a row. Keep each row bounded for its whole life, and never add to a row per request.

Mythic removes callback exchange records and storage results once they are older than the owning provider's advertised `result_retention_seconds`; exchanges that may still be in flight are kept. Within that window an identical retry is answered from the ledger without opening or dispatching the message again. After it, Mythic treats a replayed packet as new: the provider decides, as with any other incoming ciphertext, whether it can be opened again.

The newest exchange of each route is the exception: Mythic keeps it whatever its age, one record per route. An agent that never received its last reply resends that packet when it next reaches Mythic, which can be long after the retention window, and a provider with replay protection would refuse to open it again. The ledger still answers it. Providers that need replay protection beyond their retention window must provide it cryptographically, for example through ratchet or sequence state. Payload-route establishment records, one per session, are kept. Pruning storage results does not change state rows or retire native state; completing an operation does not retire its callbacks or provider state.

Delegated/P2P traffic through a polling egress uses the same provider registration, `open`, and `seal` operations as direct traffic. Each callback keeps its own opaque session binding, independently of the egress callback's encryption. Provider-managed P2P callbacks can therefore traverse an AESPSK or provider-managed polling egress, and provider-managed polling egress callbacks can relay either kind of P2P callback. TCP P2P through HTTP polling egress exercises all four combinations. Mythic retains its ordinary nested delegate framing and callback UUID transitions.

Each provider-managed callback retains its own incoming exchange results as described above. Egress callbacks on built-in crypto use Mythic's ordinary transport delivery. A lost enclosing transport reply can lose delegated task delivery; committing a child's cryptographic operation does not acknowledge delivery of its ciphertext. Providers and their agent protocols define their own message-loss limits.

Push processing, delegated task collection, and transport queues retain upstream Mythic behavior. Providers define their own tolerance for loss and reordering. Current end-to-end coverage exercises HTTP polling egress with TCP P2P; it does not establish push transport support for a particular provider.

## Generic Mythic storage RPC

Providers can persist authoritative state in Mythic's database. They do not need their own database. The live native handle belongs to the worker; Mythic stores exact opaque state bytes and JSONB extension data in rows that the provider names. Publish storage requests on exchange `mythic_exchange`, routing key `mythic_rpc_crypto_provider_storage`. The request body is:

```json
{
  "api_version": 1,
  "request_id": "0cd266dc-b8e2-453d-b8f8-bcde96d2a3df",
  "provider_name": "example-service",
  "method": "load",
  "input": {"namespace": "identity", "state_id": "server-1"}
}
```

Propagate the current provider request's `mythic-auth-context` AMQP header. Mythic validates that token and requires its internally bound container name to match `provider_name`; an ordinary operator token or a caller-supplied name alone cannot grant storage access. It resolves the registered, non-deleted `crypto` service's database ID internally and uses that ID to scope every row and result. Providers create their state lazily during a scoped request; storage is unavailable outside a live request context. The provider is responsible for keeping its state keys and profile/session ownership within the current operation.

Each storage `request_id` is a canonical UUID and is distinct from the immutable operation request ID inside `commit` and `get_result` input.

Storage responses are plain JSON with `api_version`, the exact request's `request_id` and `provider_name`, and either `success: true, result: ...` or `success: false, error: {code, message}`. Check these correlation fields. Error codes are `invalid_input`, `not_found`, `precondition_failed`, `request_conflict`, `internal_error`, and `unauthorized`; a `precondition_failed` error also carries the failing row's `state_id`. A request that is malformed, or whose authorization context is missing, invalid or bound to another provider, receives `{"success": false, "error": {"code": "unauthorized", ...}}` without correlation fields; callers must treat a response without matching correlation fields as unresolved, not as a trusted operation outcome. Native state and operation results are never ordinary operator/UI fields.

Every row is addressed by a `namespace` and a `state_id`. Namespace, state ID, and request ID use ASCII letters, digits, `.`, `_`, `:`, `/`, or `-`. Their respective byte limits are 128, 256, and 128. A state blob has a 16 MiB limit, provider JSON a 1 MiB limit, and result JSON a 64 MiB limit. The result budget includes JSON/base64 encoding overhead in addition to the provider's decoded message bytes. One `commit` names at most 64 distinct state IDs across its expectations, writes and result, and its writes carry at most 32 MiB of decoded state blob and provider JSON in total.

| Method | Input | Result |
| --- | --- | --- |
| `load` | `namespace`, `state_id` | `state_blob`, `provider_json`, `revision`, `updated_at`, and the key; `not_found` for an absent row |
| `commit` | `namespace`, `expect`, `writes`, optional `result` | `revisions` of the written rows, the saved `result`, and `cached` |
| `get_result` | `namespace`, `state_id`, `request_id`, `input_digest` | The saved result with its key, digest, the row's revision when it was saved, and creation time |

`state_blob` is standard-base64 of exact bytes. JSONB may normalize extension/result JSON formatting, but preserves byte strings carried inside that JSON. A row's `revision` is 1 after its first write and increases by 1 with every later write; it is independent of any counter inside the blob. `load` never creates a row, and no method deletes one.

### `commit`

`commit` changes any number of rows in one namespace, within the limits above, in one database transaction:

```json
{
  "namespace": "example",
  "expect": [
    {"state_id": "session/41", "revision": 7},
    {"state_id": "session/42", "absent": true},
    {"state_id": "owner", "revision": 3}
  ],
  "writes": [
    {"state_id": "session/41", "state_blob": "AAEC", "provider_json": {"v": 1}},
    {"state_id": "session/42", "state_blob": "AwQF"}
  ],
  "result": {
    "state_id": "session/41",
    "request_id": "8f0b6e8e-6c34-4f53-9d1b-1d6c6a0b5d2e",
    "input_digest": "<64 lowercase hex characters>",
    "result": {"message": "c2VhbGVk"}
  }
}
```

- `expect` lists conditions that must all hold for the commit to apply: the row is at exactly `revision`, or it is `absent`. Each entry has exactly one of the two. An expectation may name a row that the commit does not write.
- `writes` replaces each listed row's blob and provider JSON, creating the row if it is absent. An omitted `provider_json` stores `{}`. A write without a matching expectation is unconditional.
- `result` is an immutable operation result saved against `state_id`, keyed by `request_id`. That row must exist once the writes are applied; it need not be one of the written rows. A commit needs at least one write or a result.

Mythic processes a commit in this order, all inside one transaction:

1. If `result` is given and its row already has a result for `request_id`: with the same `input_digest`, Mythic returns the saved result with `cached: true`, an empty `revisions` list, and changes nothing; with a different digest it returns `request_conflict`. This check comes first, so a retry of a commit that already applied succeeds even though its expectations no longer hold.
2. If any expectation fails, Mythic changes nothing and returns `precondition_failed` naming the first failing row.
3. Otherwise it applies the writes, saves the result, and returns each written row's new revision in request order, for example `{"revisions": [{"state_id": "session/41", "revision": 8}, {"state_id": "session/42", "revision": 1}], "result": {"message": "c2VhbGVk"}, "cached": false}`. The returned `result` is the stored representation, the same one a later replay or `get_result` returns. If the result's row does not exist after the writes, nothing is applied and Mythic returns `precondition_failed` naming that row.

Commits that name a common row, in any of the three lists, run one after another, including commits that both expect the same row to be absent: of two concurrent commits that each expect a row to be absent and write it, exactly one applies. Commits on disjoint rows do not wait for each other.

`invalid_input`, `precondition_failed`, `request_conflict` and `unauthorized` are definite: nothing was applied. A missing reply or `internal_error` is uncertain: the commit may have applied. Reconcile it with `get_result`, or send the same commit again: the saved result is returned if the first attempt applied, and the expectations decide otherwise. Because the result check comes first, even a delayed duplicate of a commit that has already applied changes nothing. A commit without a result has no such record; a provider that sends one must reconcile by loading the rows.

A successful output that depends on a state change must follow the commit that records it. Mythic stores opaque bytes and extension JSON without interpreting cryptographic state.

### Using `commit`

Providers choose their own row layout. Three common ones:

- **Stateless provider.** A provider whose cryptography keeps no per-session state needs no rows of its own. To replay exact results it writes one small anchor row once, with `expect: [{anchor, absent: true}]`, and then saves each result with a commit that has no expectations and no writes, only `result` on the anchor. A failed creation of the anchor means it already exists. It runs `get_result` on the anchor before doing any work.
- **Single snapshot.** A provider that serializes its whole state as one blob keeps one row, for example per operation. Each request loads the row, runs, and commits `expect: [{row, revision}]` (or `absent` for the first write), `writes: [row]` and its result on the row. On `precondition_failed`, another writer changed the row; the request has had no effect, so it reloads and runs again. Every request rewrites the whole snapshot, so its cost grows with the state.
- **Per-session rows.** A provider that can store each session separately keeps one row per session plus whatever shared rows it needs. `begin_session` creates the session row with `absent: true` and returns its key as `state_id`, so Mythic sends it back on every `open` and `seal`. Each message loads only that row and commits `expect: [{session row, revision}]`, `writes: [session row]`, and its result on that row. Because a result needs an existing row, `begin_session` saves its result on a row that exists before the session, such as a profile or identity row, and may expect that row's revision without writing it. Per-message cost does not depend on how many sessions exist.

[The conformance fixture](testdata/fake_provider.go) implements all three.

### A "one live owner" rule

Mythic has no notion of an owner, but a provider can build one from an expectation on a marker row. A worker that takes over writes the marker, expecting the revision it last saw (or `absent`), and remembers the new revision. Every later commit by that worker also expects the marker at that revision, without writing it. When another worker takes over, the marker's revision changes and every commit by the previous worker fails with `precondition_failed` naming the marker, so a replaced worker can never apply a write. Commits by the current owner on disjoint session rows still run in parallel, since they only read the marker. The cost is one extra expectation per commit, and a provider that needs no single owner does not pay it.

### Known limits

- **One-round establishment.** `begin_session` carries the agent's single registration message and returns the reply. A protocol whose establishment needs several round trips cannot keep handshake state between them through this API.
- **No storage outside a live request.** Storage calls are authorized by the transient context of a provider request. A provider cannot initialize state at startup, run background work such as compaction, or clean up after a request returns.
- **One storage call at a time.** Mythic serves storage calls one after another, for every provider and operation. A slow call delays every other storage call, and a provider's deadline for a request includes that wait.
- **No listing of rows.** `load` needs an exact key. There is no method to enumerate or delete rows, so a provider must be able to derive every key it needs, for example from the operation ID and the references it returns to Mythic.

## Conformance fixture

`go test ./crypto/provider` exercises validation, plain JSON messages, binary round trips, and an external fixture process implemented using only the Go standard library. [The fixture](testdata/fake_provider.go) uses a reversible byte prefix and a message counter solely to test the interface; it is not encryption or a deployable provider. It communicates using newline-delimited JSON on stdin/stdout to isolate wire conformance from AMQP deployment, and sends its storage requests over the same channel. The test answers them with the real store. The fixture runs in each of the three layouts described above.

For the real PostgreSQL transaction, rollback, concurrency, and fixture tests, set `CRYPTO_PROVIDER_TEST_DSN` to an isolated database and run `go test -race ./crypto/provider`. Tests create and remove a unique schema and apply the actual crypto-provider migration; without the variable they are skipped.
