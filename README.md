# Vetka-app
Vetka is a proxy utility for fast, comfortable domain- and service-based smart routing on iOS and Android

## Source

`smartcore/` contains the Go wrapper around sing-box. A platform host supplies the tunnel and DNS callbacks. The module file pins the versions used by the engine.

`frontend/` contains the routing policy and a Flutter example of the three routing modes. Select a mode to see how the policy routes the selected domain `example.org` and the other domain `example.net`. The example evaluates routes locally.

## Checks

From `smartcore/`, using Go 1.26.8:

```sh
go test -tags=with_gvisor,with_utls,with_quic,with_wireguard,with_low_memory,with_xhttp -ldflags=-checklinkname=0 ./...
```

From `frontend/`, using Flutter with Dart 3.10 or later:

```sh
flutter pub get
flutter analyze
flutter test
flutter build bundle
```

The [sing-box notice](licenses/sing-box.txt) and [GPL text](licenses/GPL-3.0.txt) accompany the networking dependency.
