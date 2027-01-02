# Meta Muse media — staged internal transport

Muse Image 2 (`muse-image-2.0`) and Muse Video 2 (`muse-video-2.0`) are official Standard Models. This change adds a tested transport in `internal/provider/meta_media.go` for:

- text-to-image and image edits with image references, returning PNG base64;
- text-to-video and image-guided video, 4–30 whole seconds, 720p, native audio;
- asynchronous job create, status, and authenticated MP4 download. Never expose the Meta bearer key or raw upstream content endpoint in a client's URL.

List-price estimates (USD, checked 2027-01-01): $0.01/returned image, $0.08/output video second ($0.40/5 seconds, $0.80/10 seconds). Input video, if implemented later, is another $0.08/input second. Reference images and generated audio are included. No retries on job creation. This change does not expose the provider through /v1/models or any API route, change tariffs or activate external inference.

## Activation gate

Meta's official terms restrict standalone third-party access/resale through model aggregators and API gateways without written authorization. They also require eligible adult users and permitted jurisdictions; their published restricted territories include Iran and Iraq. Muse Video 2 is also restricted in Illinois and Texas. Video jobs and inputs are retained for download for 30 days; not covered by zero data retention. Do not add this to the shipped public catalogue or public fallback, or select it for a child app. Confirm actual eligibility, authorization for the intended architecture, and product-level adult/geography access controls before enabling. Oman is not listed as a restricted territory, which alone does not establish account access.

For an approved first-party product, create a private internal credential/tenant scope (or direct product-server integration if required). Keep the Meta key in the secret manager; a stable opaque per-user safety identifier, not email/name, should be supplied by the caller. No consumer browser automation or unofficial endpoints. Persist only the initiating owner's job IDs and authorized local MP4; downloads must be owned, size-limited and authenticated with the provider key on the server, never in the frontend. Avoid double billing or reissuing creates after timeouts. Clearly advertise the 720p and duration limits and don't remove provenance marks. NabuGen must not send a private provider URL to its existing unauthenticated _finish downloader. Gate model discovery, explicit requests, polling and downloading by actual eligibility; never silently fallback for a refused Meta selection. Native video edit and continuation (with input-video billing) are outside this initial staged transport.

Official documentation:
- https://dev.meta.ai/docs/muse-image
- https://dev.meta.ai/docs/muse-video
- https://dev.meta.ai/docs/pricing-rate-limits
- https://dev.meta.ai/legal/terms-of-service
- https://dev.meta.ai/legal/geographic-use-policy

Test without credentials or spend:
`go test ./internal/provider -run '^TestMeta' -count=1`

Live verification still requires authorized account/configuration and an explicitly budgeted synthetic image and 5s clip. Test that the content is saved locally, cross-user polls/downloads fail and no public or disallowed user has access. This branch is deliberately not ready for production activation.

An internal CLI is staged for authorized operator testing after account and
region clearance. It is not a public API or product feature. It requires an
explicit eligibility/spend flag and a server-only environment key, and never
overwrites an existing output:
```sh
go run ./cmd/meta-media -kind image -size 720x1280 -prompt "An original ceramic pot with a green leaf in a sunny courtyard" -out pot.png -confirm-eligible-and-cost
go run ./cmd/meta-media -kind video -seconds 5 -ratio 9:16 -reference-file pot.png -prompt "Locked camera; the leaf moves in a breeze, casting a moving shadow. Quiet courtyard ambience, no music or speech." -out pot.mp4 -confirm-eligible-and-cost
```

The paired test costs an estimated $0.41 in Standard mode at the stated list
prices. Reference images are included. Confirm actual account pricing and
authorization before executing the commands. The clip is native 720×1280
(9:16), not 1080×1920. Check that objects retain their appearance and that
the motion is not just a camera pan or zoom.

If polling or downloading fails after submission, recover the exact printed
job ID (Meta retains finished video for 30 days). This path performs GET
requests only and never submits another video. Use only a job belonging to
the authorized operator/account; pick a new output path if needed:
```sh
go run ./cmd/meta-media -kind video -resume-job video_REPLACE_WITH_SAVED_ID -out pot.mp4 -confirm-eligible-and-cost
```
If the initial create request fails before a job ID is known, inspect account
job history rather than retrying blindly. No automatic create retry.
Offline tests for the CLI recovery path and reference file:
`go test ./cmd/meta-media ./internal/provider -run '^TestMeta' -count=1`.
