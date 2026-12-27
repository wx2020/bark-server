# Bark

<img src="https://wx3.sinaimg.cn/mw690/0060lm7Tly1g0nfnjjxbbj30sg0sg757.jpg" width=200px height=200px />

[Bark](https://github.com/Finb/Bark) is an iOS app that lets you send custom
notifications to your devices. Bark Server delivers notifications through APNs for
iOS and can optionally use Firebase Cloud Messaging (FCM) for Android clients.

## Features

- APNs push notifications for iOS
- Optional FCM HTTP v1 push notifications for Android
- One device key can address both iOS and Android tokens
- Bbolt storage by default, with optional MySQL support
- REST and MCP endpoints
- Docker images for simple deployment

## Installation

### For Docker User

This fork automatically publishes FCM-enabled images to the GitHub Container Registry:

- `ghcr.io/wx2020/bark-server:latest`
- `ghcr.io/wx2020/bark-server:<upstream-tag>-fcm` (for example `v2.4.1-fcm`)

Every image is built from this fork's `master` branch, so the Android FCM patch is included.
The version is derived from the latest upstream tag reachable from the commit. Images are
rebuilt and pushed on every push to `master`, on `v*-fcm` tags, and by manual workflow
dispatch.

``` sh
docker run -dt --name bark -p 8080:8080 -v `pwd`/bark-data:/data ghcr.io/wx2020/bark-server:latest
```

To enable Android FCM push, mount the Firebase service account JSON and pass its path
and Firebase project ID:

``` sh
docker run -dt --name bark \
  -p 8080:8080 \
  -v "$(pwd)/bark-data:/data" \
  -v "$(pwd)/firebase-service-account.json:/run/secrets/firebase-service-account.json:ro" \
  -e BARK_SERVER_FCM_CREDENTIALS=/run/secrets/firebase-service-account.json \
  -e BARK_SERVER_FCM_PROJECT_ID=my-firebase-project \
  ghcr.io/wx2020/bark-server:latest
```

If you use the docker-compose tool, you can copy docker-copose.yaml under this project to any directory and run it:

``` sh
mkdir bark-server && cd bark-server
curl -sL https://github.com/wx2020/bark-server/raw/master/deploy/docker-compose.yaml > docker-compose.yaml
docker compose up -d
```

The upstream images (`finab/bark-server`, `ghcr.io/finb/bark-server`) do not contain
this fork's Android FCM changes.

### For General User 

- 1、Download precompiled binaries from the [releases](https://github.com/Finb/bark-server/releases) page
- 2、Add executable permissions to the bark-server binary: `chmod +x bark-server`
- 3、Start bark-server: `./bark-server --addr 0.0.0.0:8080 --data ./bark-data`
- 4、Test the server: `curl localhost:8080/ping`

**Note: Bark-server uses the `/data` directory to store data by default. Make sure that bark-server has permission to write to the `/data` directory, otherwise use the `-d` option to change the directory.**

### For Developer

Developers can compile this project by themselves, and the dependencies required for compilation:

- Golang 1.18+
- Go Mod Enabled(env `GO111MODULE=on`)
- Go Mod Proxy Enabled(env `GOPROXY=https://goproxy.cn`)
- [go-task](https://taskfile.dev/installation/) Installed

Run the following command to compile this project:

```sh
# Cross compile all platforms
task

# Compile the specified platform (please refer to Taskfile.yaml)
task linux_amd64
task linux_amd64_v3
```

**Note: The linux amd64 v3 architecture was added in go 1.18, see [https://github.com/golang/go/wiki/MinimumRequirements#amd64](https://github.com/golang/go/wiki/MinimumRequirements#amd64)**

### Use MySQL instead of Bbolt

Just run the server with `-dsn=user:pass@tcp(mysql_host)/bark`, it will use MySQL instead of file database Bbolt

## Android Push with FCM

Create a Firebase service account, download its JSON credentials, and start Bark
Server with the credentials path and Firebase project ID:

```sh
./bark-server \
  --addr 0.0.0.0:8080 \
  --data ./bark-data \
  --fcm-credentials ./firebase-service-account.json \
  --fcm-project-id my-firebase-project
```

The corresponding environment variables are `BARK_SERVER_FCM_CREDENTIALS` and
`BARK_SERVER_FCM_PROJECT_ID`.

Register an Android FCM token:

```sh
curl -X POST "http://127.0.0.1:8080/register" \
  -H "Content-Type: application/json" \
  -d '{
    "device_token": "FCM_REGISTRATION_TOKEN",
    "platform": "android"
  }'
```

Use the returned `device_key` with the normal push API:

```sh
curl -X POST "http://127.0.0.1:8080/push" \
  -H "Content-Type: application/json" \
  -d '{
    "device_key": "YOUR_DEVICE_KEY",
    "title": "Build complete",
    "body": "The Android artifact is ready"
  }'
```

To use the same key on iOS and Android, register both platform tokens with the same
`device_key`. See [the FCM guide](docs/FCM.md) for Docker configuration, client
requirements, and troubleshooting.

## Others

* [API_V2.md](docs/API_V2.md).
* [FCM.md](docs/FCM.md) - Configure Android push notifications with Firebase Cloud Messaging.
* [MCP.md](docs/MCP.md).

