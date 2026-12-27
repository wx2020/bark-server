# Firebase Cloud Messaging

Bark Server can send a push request to Android through the FCM HTTP v1 API. FCM is
optional: iOS APNs push continues to work when FCM is not configured.

## Prerequisites

1. Add the Android application to a Firebase project and integrate the Firebase
   Messaging SDK.
2. Enable the Firebase Cloud Messaging API (HTTP v1) for the project.
3. Create or select a service account that can send FCM messages, then download its
   JSON credentials file. Follow Firebase's
   [HTTP v1 authorization guide](https://firebase.google.com/docs/cloud-messaging/auth-server).

Treat the credentials file as a secret. Do not commit it to source control or include
it in a container image.

## Configure Bark Server

Pass both the credentials path and Firebase project ID when starting the server:

```sh
./bark-server \
  --fcm-credentials /run/secrets/firebase-service-account.json \
  --fcm-project-id my-firebase-project
```

The equivalent environment variables are:

| Command-line option | Environment variable | Description |
| ------------------- | -------------------- | ----------- |
| `--fcm-credentials` | `BARK_SERVER_FCM_CREDENTIALS` | Path to the service account JSON file |
| `--fcm-project-id` | `BARK_SERVER_FCM_PROJECT_ID` | Firebase project ID, not the Android application ID |

Both values are required. If either is absent, Bark Server logs that FCM is disabled
and continues serving non-FCM requests. If the credentials file cannot be read or
parsed, server startup fails.

### Docker example

Mount the credentials as a read-only file and pass its in-container path:

```sh
docker run -dt --name bark \
  -p 8080:8080 \
  -v "$(pwd)/bark-data:/data" \
  -v "$(pwd)/firebase-service-account.json:/run/secrets/firebase-service-account.json:ro" \
  -e BARK_SERVER_FCM_CREDENTIALS=/run/secrets/firebase-service-account.json \
  -e BARK_SERVER_FCM_PROJECT_ID=my-firebase-project \
  ghcr.io/wx2020/bark-server:latest
```

The FCM-enabled fork image is also available as a versioned tag matching the upstream
release plus a `-fcm` suffix, for example `ghcr.io/wx2020/bark-server:v2.4.1-fcm`.

## Register an Android device

Obtain the current FCM registration token in the Android application and send it to
the registration endpoint with `platform` set to `android`:

```sh
curl -X POST "https://example.com/register" \
  -H "Content-Type: application/json" \
  -d '{
    "device_token": "FCM_REGISTRATION_TOKEN",
    "platform": "android"
  }'
```

The server creates a `device_key` when one is not supplied. Store the returned key in
the client. To update a refreshed FCM token, register again with the same `device_key`:

```sh
curl -X POST "https://example.com/register" \
  -H "Content-Type: application/json" \
  -d '{
    "device_key": "ynJ5Ft4atkMkWeo2PAvFhF",
    "device_token": "REFRESHED_FCM_REGISTRATION_TOKEN",
    "platform": "android"
  }'
```

The same device key can contain an iOS token and an Android token. Register each token
with the same key and its corresponding `platform`. Requests without `platform` remain
compatible with older clients and are treated as `ios`. `device_type` is accepted as an
alias of `platform`; supported values are `ios` and `android` (`watchos` is not
supported and returns 400).

## Send a notification

Use the normal Bark push API; no platform field is needed:

```sh
curl -X POST "https://example.com/push" \
  -H "Content-Type: application/json" \
  -d '{
    "device_key": "ynJ5Ft4atkMkWeo2PAvFhF",
    "title": "Build complete",
    "body": "The Android artifact is ready"
  }'
```

Bark Server looks up every token stored for the key and dispatches to APNs and/or FCM.
FCM messages are high-priority data messages with a 24-hour TTL. `title`, `body`, and
other push fields are delivered in the FCM data payload as strings, so the Android app
must handle the payload and display the notification. See Firebase's
[Android receive guide](https://firebase.google.com/docs/cloud-messaging/android/receive-messages).

When FCM reports an unregistered token, Bark Server clears that Android token. The
client must register a current token before subsequent pushes can reach it.

## Troubleshooting

- `FCM is not enabled`: configure both FCM options and restart Bark Server.
- `failed to read FCM credentials`: verify the mounted path and file permissions.
- `FCM error: ...`: verify that the project ID matches the credentials' project and
  that the service account can send Firebase Cloud Messaging messages.
- The API succeeds but Android shows nothing: confirm the app handles FCM data
  messages in both foreground and background execution states.
